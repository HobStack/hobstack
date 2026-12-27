import { api } from "./api.js";
import { el, toast } from "./ui.js";

// opencode-setup.js: Install OpenCode from the start page, Settings and the runner picker.
// The official installer runs on the machine; the page polls GET /api/opencode for live output.

export function opencodeMissing(runners) {
  const r = (runners || []).find((x) => x.id === "opencode");
  return !!r && r.installed === false;
}

// installBox: command, live log, Install / Check again. onChange(status) after a finished poll.
export function installBox(status, { busy = "", onInstall, onCheck } = {}) {
  const s = status || {};
  const inst = s.install || { running: false, done: false, log: [] };
  if (s.found) {
    return el("div", { class: "oc-install" },
      el("p", {}, "OpenCode is installed"),
      el("p", { class: "hint" }, `${s.version || "opencode"} · ${s.path}`));
  }
  const log = inst.log && inst.log.length ? el("pre", { class: "cs-log" }, inst.log.join("\n")) : null;
  if (log) queueMicrotask(() => { log.scrollTop = log.scrollHeight; });
  const cmd = s.installHint || (s.installCommand || []).join(" ");
  return el("div", { class: "oc-install" },
    el("p", {}, "HobStack can run agents with OpenCode (the opencode command). It is not on this computer yet."),
    el("p", { class: "hint" }, "The official installer runs:"),
    cmd ? el("code", { class: "cs-cmd" }, cmd) : null,
    log,
    inst.error ? el("p", { class: "upd-error" }, inst.error) : null,
    inst.done && !inst.error && !s.found
      ? el("p", { class: "upd-error" }, "The installer finished, but HobStack cannot find opencode. Check the output above.")
      : null,
    el("div", { class: "upd-actions" },
      el("button", { type: "button", class: "btn small primary", disabled: inst.running || !!busy, onclick: onInstall },
        inst.running ? "Installing…" : inst.done ? "Try again" : "Install OpenCode"),
      el("button", { type: "button", class: "btn small", disabled: inst.running || !!busy, onclick: onCheck },
        busy === "check" ? "Checking…" : "I installed it, check again")));
}

// mountInstall: draws into box, polls while the installer runs. Returns a stop function.
export function mountInstall(box, { onFound } = {}) {
  let status = null;
  let timer = 0;
  let busy = "";
  let stopped = false;

  async function load() {
    if (stopped) return;
    try { status = await api("/api/opencode"); } catch (err) {
      if (err.status === 503) { box.replaceChildren(); return; }
      status = null;
    }
    draw();
    clearTimeout(timer);
    if (status && status.install && status.install.running) timer = setTimeout(load, 1000);
    if (status && status.found && onFound) onFound(status);
  }

  async function act(kind, path) {
    busy = kind; draw();
    try {
      const res = await api(path, { method: "POST" });
      if (res) status = res;
    } catch (err) { toast(err.message); }
    busy = "";
    load();
  }

  function draw() {
    if (!status) { box.replaceChildren(el("p", { class: "hint" }, "Loading…")); return; }
    box.replaceChildren(installBox(status, {
      busy,
      onInstall: () => act("install", "/api/opencode/install"),
      onCheck: () => act("check", "/api/opencode/check"),
    }));
  }

  load();
  return () => { stopped = true; clearTimeout(timer); };
}

// runnerInstall: under a runner <select>, show Install OpenCode when that runner is chosen and missing.
export function runnerInstall(select, runners, projectRunner) {
  const wrap = el("div", { class: "oc-runner-install" });
  let stop = null;
  const chosen = () => select.value || projectRunner || "claude";
  function sync() {
    if (stop) { stop(); stop = null; }
    wrap.replaceChildren();
    if (chosen() === "opencode" && opencodeMissing(runners)) {
      stop = mountInstall(wrap, { onFound: () => {
        for (const opt of select.options) {
          if (opt.value === "opencode") opt.textContent = "OpenCode";
        }
        if (runners) {
          const r = runners.find((x) => x.id === "opencode");
          if (r) r.installed = true;
        }
      } });
    }
  }
  select.addEventListener("change", sync);
  sync();
  return wrap;
}
