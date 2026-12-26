import { el, topbar } from "./ui.js";
import { machinesData, onMachines, loadMachines, machineAction } from "./machines.js";
import { stateText, localRoute, parseRemoteRoute, remoteTabId, embedURL, embedMessage } from "./machines-logic.js";
import { openTab } from "./project-tabs.js";

// remote-view.js: a page of another machine's HobStack inside this UI (#/m/<machine>/<its own route>). This window keeps its
// top bar (project tabs, bell, ⌘K); under it, the machine's UI in a frame through its SSH tunnel, in embed mode (embed.js:
// no first row, its route and title posted here). Its route becomes this address (replaceState) and, on a project, a tab.

export function remoteView(root, mid, remoteHash) {
  const box = el("div", { class: "remote-page" });
  root.append(topbar("projects"), box);
  let frame = null;
  let shownURL = "";

  function machine() { return machinesData().machines.find((m) => m.id === mid) || null; }

  function draw() {
    const m = machine();
    if (m?.state === "connected" && m.url) {
      if (!frame || shownURL !== m.url) {
        shownURL = m.url;
        frame = el("iframe", { class: "remote-frame", src: embedURL(m.url, remoteHash), title: `${m.name} (HobStack)`,
          allow: "clipboard-read; clipboard-write" });
        box.replaceChildren(frame);
      }
      return;
    }
    frame = null;
    shownURL = "";
    box.replaceChildren(el("div", { class: "empty-state remote-off" },
      el("h2", {}, m ? m.name : "Unknown machine"),
      el("p", {}, m ? `${m.target} · ${stateText(m)}` : "This machine is not in Settings → Machines any more."),
      m?.error ? el("p", { class: "hint machine-error" }, m.error) : null,
      el("div", { class: "actions" },
        m && m.state === "off" ? el("button", { type: "button", class: "btn primary", onclick: () => machineAction(m, "connect") }, "Connect") : null,
        m && m.state === "noapp" ? el("button", { type: "button", class: "btn primary", onclick: () => machineAction(m, "start") }, "Start HobStack there") : null,
        el("a", { class: "btn", href: "#/settings/machines" }, "Settings → Machines"))));
  }

  // the frame reports its route: it becomes this address (no hashchange, so no redraw) and a project gets its tab
  function onMessage(e) {
    const m = machine();
    if (!frame || e.source !== frame.contentWindow) return;
    const msg = embedMessage(e.data, e.origin, m?.url);
    if (!msg) return;
    remoteHash = msg.hash;
    const here = localRoute(mid, msg.hash);
    if (location.hash !== here) history.replaceState(null, "", here);
    const r = parseRemoteRoute(here);
    if (r?.pid != null) openTab(remoteTabId(mid, r.pid), here);
    if (msg.title) document.title = `${msg.title.replace(/ — HobStack$/, "")} · ${m.name} — HobStack`;
  }

  window.addEventListener("message", onMessage);
  document.documentElement.setAttribute("data-remote-view", "1"); // app.css: our row 2 steps aside for the machine's
  const off = onMachines(draw);
  if (!machinesData().machines.length) loadMachines();
  draw();
  return {
    cleanup: () => {
      window.removeEventListener("message", onMessage);
      document.documentElement.removeAttribute("data-remote-view");
      off();
    },
    // another route of the same machine (a tab of it, a link): the frame moves by its hash, without reloading
    update: (hash) => {
      if (hash === remoteHash) return;
      remoteHash = hash;
      if (frame) frame.src = embedURL(shownURL, hash);
      else draw();
    },
  };
}
