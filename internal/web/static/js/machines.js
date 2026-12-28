import { api } from "./api.js";
import { el, toast, setTopbarMachines } from "./ui.js";
import { panelPlace, inSidebar } from "./popover-logic.js";
import { confirmDialog } from "./dialog.js";
import { settingRow, toggle, sectionHead } from "./app-settings.js";
import { stateText, dotClass, actions, checkInput, sshTargets, hereText } from "./machines-logic.js";

// Machines: other computers whose HobStack opens here through an SSH tunnel (internal/remote). The list lives on the
// server; this module keeps the last copy, refreshed by the app stream's "machines" event, and draws Settings > Machines
// and the top bar's Machines button (only while at least one machine exists).

let data = { machines: [], sshFound: true };
const listeners = new Set();

function changed() {
  for (const fn of listeners) fn();
  drawButtons();
}

// machinesData: the last list (for remote-view.js); onMachines(fn): called on every change, returns the unsubscribe
export function machinesData() { return data; }
export function onMachines(fn) { listeners.add(fn); return () => listeners.delete(fn); }

// act on a machine from elsewhere (remote-view.js): connect | start
export function machineAction(m, action) { return act(m, action); }

export async function loadMachines() {
  try { data = await api("/api/machines"); } catch { /* an old server: no machines */ }
  changed();
}

// machinesEvent: the app stream's "machines" event carries the whole list.
export function machinesEvent(d) {
  if (d && Array.isArray(d.machines)) { data = d; changed(); }
}

async function act(m, action) {
  try {
    if (action === "retry") {
      await api(`/api/machines/${m.id}/disconnect`, { method: "POST" });
      action = "connect";
    }
    await api(`/api/machines/${m.id}/${action === "start" ? "start-remote" : action}`, { method: "POST" });
    if (action === "start") toast(`Starting HobStack on ${m.name}…`);
  } catch (err) { toast(err.message); }
}

// openLink: the machine's HobStack inside this UI (remote-view.js), at its Projects page
function openLink(m, label = "Open") {
  return el("a", { class: "btn small primary", href: `#/m/${m.id}`, onclick: () => close() }, label);
}

const LABELS = { connect: "Connect", disconnect: "Disconnect", start: "Start HobStack there", retry: "Retry now", pair: "Set up access" };

// rowButtons: onPair opens the row's password form (Settings); elsewhere "pair" is left out
function rowButtons(m, onPair) {
  return actions(m).flatMap((a) => a === "open" ? [openLink(m)]
    : a === "pair" ? (onPair ? el("button", { type: "button", class: "btn small primary", onclick: onPair }, LABELS.pair) : [])
      : el("button", { type: "button", class: "btn small", onclick: () => act(m, a) }, LABELS[a]));
}

// pair: install HobStack's key there (the password is used once by the server, never kept here or there)
async function pair(m, password) {
  await api(`/api/machines/${m.id}/pair`, { method: "POST", body: { password } });
  toast(`Access to ${m.name} is set up`);
}

function copyButton(text) {
  return el("button", { type: "button", class: "btn small ghost", title: "Copy", onclick: async () => {
    try { await navigator.clipboard.writeText(text); toast("Copied"); } catch { toast(text); }
  } }, "Copy");
}

// passwordField: the field for the other computer's password, with what happens to it
function passwordField() {
  return el("input", { type: "password", autocomplete: "off", placeholder: "Your password on that computer", maxlength: 200 });
}

const PASSWORD_HINT = "Used once to put HobStack's own key there, which can only open HobStack (no shell, no files, "
  + "no other ports). The password is not saved. Leave it empty to use your own SSH keys.";

// hereSection: this computer as the one others connect to
function hereSection() {
  const h = data.here;
  if (!h) return null;
  const port = location.port && location.port !== "7777" ? location.port : "";
  const targets = sshTargets(h);
  const busy = h.enabling || h.disabling;
  return el("div", { class: "set-group machines-here" },
    el("strong", {}, "Let other computers connect to this one"),
    el("p", { class: "hint" }, hereText(h)),
    h.error && !busy ? el("p", { class: "hint machine-error" }, h.error) : null,
    !h.listening && !busy && h.canEnable ? el("div", { class: "machines-here-actions" },
      el("button", { type: "button", class: "btn primary", onclick: async () => {
        try { await api("/api/machines/here/ssh", { method: "POST" }); } catch (err) { toast(err.message); }
      } }, "Turn on SSH"),
      el("span", { class: "hint" }, h.os === "windows" ? "Windows asks to allow the change; installing can take a few minutes."
        : "macOS asks for an administrator password.")) : null,
    busy ? el("div", { class: "machines-here-actions" },
      el("button", { type: "button", class: "btn", onclick: async () => {
        try { await api("/api/machines/here/ssh", { method: "DELETE" }); } catch (err) { toast(err.message); }
      } }, "Stop waiting")) : null,
    !h.listening && h.command ? el("div", { class: "machines-here-cmd" },
      el("span", { class: "hint" }, "Run this in a terminal:"), el("code", {}, h.command), copyButton(h.command)) : null,
    h.listening && targets.length ? el("div", { class: "machines-here-targets" },
      port ? el("span", { class: "hint" }, `HobStack port: ${port}`) : null,
      el("div", { class: "machines-here-grid" }, ...targets.map((t) => el("div", { class: "machines-here-target" },
        el("code", {}, t.target), el("span", { class: "hint" }, t.label), copyButton(t.target))))) : null,
    h.listening && !busy && h.canEnable ? el("div", { class: "machines-here-actions" },
      el("button", { type: "button", class: "btn", onclick: async () => {
        const ok = await confirmDialog("Turn off SSH? Other computers can no longer open this HobStack, and anything else "
          + "that uses SSH to reach this computer stops too.", { ok: "Turn off SSH", danger: true });
        if (!ok) return;
        try { await api("/api/machines/here/ssh/off", { method: "POST" }); } catch (err) { toast(err.message); }
      } }, "Turn off SSH"),
      el("span", { class: "hint" }, h.os === "windows" ? "Windows asks to allow the change." : "macOS asks for an administrator password."))
      : null);
}

function dot(state) {
  return el("span", { class: "machine-dot " + dotClass(state), "aria-hidden": "true" });
}

// ---- Settings > Machines ----

export function machinesSettings() {
  const box = el("section", { class: "settings-section machines-settings" });
  let editing = null; // a machine id, "new" or null

  function form(m) {
    const name = el("input", { type: "text", maxlength: 40, value: m?.name || "", placeholder: "Home desktop" });
    const target = el("input", { type: "text", maxlength: 200, value: m?.target || "", placeholder: "me@desktop.local or a Host from ~/.ssh/config",
      spellcheck: false, autocapitalize: "off" });
    const port = el("input", { type: "number", min: 1, max: 65535, value: m && m.remotePort !== 7777 ? m.remotePort : "", placeholder: "7777" });
    let auto = m ? m.auto : true;
    const password = m ? null : passwordField();
    const err = el("p", { class: "form-error", role: "alert" });
    const submit = el("button", { type: "submit", class: "btn primary" }, m ? "Save" : "Add machine");
    async function save(e) {
      e.preventDefault();
      const body = { name: name.value, target: target.value, remotePort: port.value === "" ? 0 : Number(port.value), auto };
      const bad = checkInput({ ...body, remotePort: port.value });
      if (bad) { err.textContent = bad; return; }
      let added = null;
      try {
        if (m) await api(`/api/machines/${m.id}`, { method: "PUT", body });
        else added = await api("/api/machines", { method: "POST", body });
      } catch (ex) { err.textContent = ex.message; return; }
      if (added && password.value) {
        submit.disabled = true;
        submit.textContent = "Setting up access…";
        // the machine is saved either way; a failed set up stays on its row (Set up access)
        try { await pair(added, password.value); } catch (ex) { toast(`${added.name}: ${ex.message}`); }
      }
      editing = null;
      await loadMachines();
    }
    return el("form", { class: "machine-form", onsubmit: save },
      el("label", {}, el("span", {}, "Name"), name),
      el("label", {}, el("span", {}, "SSH target"), target),
      el("label", {}, el("span", {}, "HobStack port there"), port),
      password ? el("label", {}, el("span", {}, "Password (optional)"), password) : null,
      password ? el("p", { class: "hint" }, PASSWORD_HINT) : null,
      settingRow("Connect when HobStack starts", null, toggle(auto, "Connect when HobStack starts", (v) => { auto = v; })),
      err,
      el("div", { class: "form-actions" },
        submit,
        el("button", { type: "button", class: "btn", onclick: () => { editing = null; draw(); } }, "Cancel")));
  }

  // pairForm: the row's Set up access, a password field in place of the buttons
  function pairForm(m) {
    const password = passwordField();
    const err = el("p", { class: "form-error", role: "alert" });
    const go = el("button", { type: "submit", class: "btn small primary" }, "Set up");
    setTimeout(() => password.focus());
    return el("form", { class: "machine-pair", onsubmit: async (e) => {
      e.preventDefault();
      go.disabled = true;
      go.textContent = "Setting up…";
      try { await pair(m, password.value); editing = null; draw(); } catch (ex) {
        err.textContent = ex.message; go.disabled = false; go.textContent = "Set up";
      }
    } },
    el("p", { class: "hint" }, m.rePair ? `The key was set up for another port; set it up again for port ${m.remotePort}.` : PASSWORD_HINT),
    el("div", { class: "machine-pair-row" }, password, go,
      el("button", { type: "button", class: "btn small ghost", onclick: () => { editing = null; draw(); } }, "Cancel")),
    err);
  }

  function row(m) {
    if (editing === m.id) return el("div", { class: "machine-row editing" }, form(m));
    if (editing === "pair:" + m.id) {
      return el("div", { class: "machine-row editing" },
        el("div", { class: "machine-text" }, el("strong", {}, dot(m.state), m.name), el("span", { class: "hint" }, m.target)),
        pairForm(m));
    }
    const remove = async () => {
      if (!await confirmDialog(`Remove ${m.name}? The tunnel closes; HobStack on that machine is not touched.`, { ok: "Remove", danger: true })) return;
      try { await api(`/api/machines/${m.id}`, { method: "DELETE" }); await loadMachines(); } catch (err) { toast(err.message); }
    };
    return el("div", { class: "machine-row" },
      el("div", { class: "machine-text" },
        el("strong", {}, dot(m.state), m.name),
        el("span", { class: "hint" }, `${m.target} · ${stateText(m)}${m.host ? ` · ${m.host}` : ""}${m.paired ? " · HobStack key" : ""}`),
        m.state === "failed" && m.error ? el("span", { class: "hint machine-error" }, m.error) : null),
      el("div", { class: "machine-actions" }, ...rowButtons(m, () => { editing = "pair:" + m.id; draw(); }),
        el("button", { type: "button", class: "btn small ghost", onclick: () => { editing = m.id; draw(); } }, "Edit"),
        el("button", { type: "button", class: "btn small ghost danger", onclick: remove }, "Remove")));
  }

  function draw() {
    if (!box.isConnected && box.dataset.drawn) { listeners.delete(draw); return; } // the section was left
    box.dataset.drawn = "1";
    box.replaceChildren(...[ // replaceChildren would draw a null as the text "null"
      ...sectionHead("Machines", "Open the HobStack that runs on another computer, through SSH. HobStack's port is never opened "
        + "to the network: only SSH (port 22) has to be reachable on that computer."),
      data.sshFound ? null : el("p", { class: "notice warn" }, "No ssh client found on this computer. Install OpenSSH, then restart HobStack."),
      el("div", { class: "set-group machine-list" },
        data.machines.length ? data.machines.map(row) : el("p", { class: "hint machine-empty" }, "No machines yet.")),
      editing === "new" ? form(null)
        : el("button", { type: "button", class: "btn", disabled: !data.sshFound, onclick: () => { editing = "new"; draw(); } }, "+ Add machine"),
      el("p", { class: "hint" }, "The other computer needs HobStack and SSH turned on (its own Settings → Machines does it). "
        + "Open shows its HobStack here, under this top bar."),
      hereSection()].filter(Boolean));
  }
  listeners.add(draw);
  draw();
  loadMachines();
  return box;
}

// ---- the top bar's Machines button ----

// Every top bar has its own: a shared one would leave the page on screen for the next one, still hidden while it loads.
let menu = null, button = null; // the open menu and the button it hangs from

const newButton = () => drawButton(el("button", { type: "button", class: "machines-button", title: "Other machines", "aria-label": "Other machines",
  "aria-haspopup": "true", "aria-expanded": "false", onclick: (e) => (menu ? close() : open(e.currentTarget)) }));

function drawButtons() {
  for (const b of document.querySelectorAll(".machines-button")) drawButton(b);
  if (menu) drawMenu();
}

function drawButton(button) {
  button.hidden = data.machines.length === 0;
  const live = data.machines.filter((m) => m.state === "connected").length;
  button.replaceChildren(...[el("span", { class: "machines-icon", "aria-hidden": "true" }, "⇄"),
    live ? el("span", { class: "machines-count" }, String(live)) : null].filter(Boolean)); // a null would draw "null"
  return button;
}

function drawMenu() {
  if (!button.isConnected) { close(); return; } // its page was redrawn
  menu.replaceChildren(
    ...data.machines.map((m) => el("div", { class: "machines-item" },
      dot(m.state),
      el("div", { class: "machines-item-text" }, el("strong", {}, m.name), el("span", { class: "hint" }, stateText(m))),
      m.state === "connected" ? openLink(m)
        : m.state === "off" ? el("button", { type: "button", class: "btn small", onclick: () => act(m, "connect") }, "Connect")
          : m.state === "noapp" ? el("button", { type: "button", class: "btn small", onclick: () => act(m, "start") }, "Start")
            : null)),
    el("a", { class: "machines-manage", href: "#/settings/machines", onclick: close }, "Manage machines"));
  const at = panelPlace(button.getBoundingClientRect(), { width: menu.offsetWidth, height: menu.offsetHeight },
    { width: window.innerWidth, height: window.innerHeight }, inSidebar());
  menu.style.left = `${at.left}px`;
  menu.style.top = `${at.top}px`;
}

function open(from) {
  button = from;
  menu = el("div", { class: "machines-menu", role: "dialog", "aria-label": "Other machines" });
  document.body.append(menu);
  button.setAttribute("aria-expanded", "true");
  drawMenu();
  setTimeout(() => document.addEventListener("click", outside, true));
}

function close() {
  if (!menu) return;
  menu.remove();
  menu = null;
  button.setAttribute("aria-expanded", "false");
  document.removeEventListener("click", outside, true);
}

function outside(e) {
  if (menu && !menu.contains(e.target) && !button.contains(e.target)) close();
}

// started once from app.js
export function initMachines() {
  setTopbarMachines(newButton);
  window.addEventListener("hashchange", close);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape" && menu) close(); });
  loadMachines();
}
