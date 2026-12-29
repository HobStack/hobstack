import { maybeShowIntro } from "./onboarding.js";
import { api } from "./api.js";
import { el, toast } from "./ui.js";

// claude-setup.js: the start page. A new user first chooses the main AI provider (Claude Code, Grok or Codex); then come its
// steps: Install (the official installer, with live output), for Claude PATH (so claude also works in a terminal; HobStack
// does not need it), and the login (opens a terminal). It opens by itself while nothing is chosen or the main provider
// does not work. Settings → AI providers opens the same steps for any provider (openProviderSetup).

const SKIP_LOGIN_KEY = "hobstack-skip-claude-login"; // sessionStorage: "Continue without logging in"

const CHOICES = [
  ["claude", "Claude Code", "Your Claude subscription or API key, through the claude command."],
  ["grok", "Grok", "Your Grok account, through the grok command."],
  ["codex", "Codex", "Your ChatGPT or OpenAI account, through the codex command."],
];

let overlay = null;
let status = null;
let timer = 0;
let busy = "";      // the action in progress: "install" | "path" | "login-..." | "choose"
let pathMsg = "";
let choosing = false;
let first = false;  // the user is choosing the main provider now: the steps have a way back
let picked = "";
let target = "";    // the provider whose steps are shown; "" = the main one
let onClose = null; // the page that opened the steps

function skippedLogin() { try { return sessionStorage.getItem(SKIP_LOGIN_KEY) === "1"; } catch { return false; } }
function skipLogin() { try { sessionStorage.setItem(SKIP_LOGIN_KEY, "1"); } catch { /* no storage */ } }

const works = (p) => p.found && p.loggedIn;

function needed(s) {
  if (!s) return false;
  const main = s[s.main];
  return s.choose || (!works(main) && !(main.found && skippedLogin()));
}

async function load() {
  clearTimeout(timer);
  try { status = await api("/api/providers"); } catch (err) { if (err.status === 503) return; status = null; }
  if (!overlay && needed(status)) {
    choosing = first = status.choose;
    open();
  }
  if (overlay) {
    draw();
    clearTimeout(timer);
    // the installer: often; the login done in the terminal: every few seconds
    if (!choosing) timer = setTimeout(load, status && CHOICES.some(([id]) => status[id].install?.running) ? 1000 : 3000);
  }
}

// openProviderSetup: the install and login steps of a provider, from Settings → AI providers. done() runs at the end.
export function openProviderSetup(id, done) {
  if (overlay) return;
  target = id;
  onClose = done;
  open();
  draw();
  load();
}

async function choose() {
  busy = "choose"; draw();
  try {
    status = await api("/api/providers", { method: "PUT", body: { main: picked, only: true } });
    choosing = false;
  } catch (err) { toast(err.message); }
  busy = "";
  if (!choosing && works(status[status.main])) { close(); return; }
  load();
}

async function act(kind, path) {
  busy = kind; draw();
  try {
    const res = await api(path, { method: "POST" });
    if (kind === "path") pathMsg = res.message;
    if (kind.startsWith("login")) toast("A terminal window opened. Log in there, then come back here.", "ok");
  } catch (err) {
    toast(err.message);
  }
  busy = "";
  load();
}

function step(n, title, done, body) {
  return el("li", { class: "cs-step" + (done ? " done" : "") },
    el("span", { class: "cs-num", "aria-hidden": "true" }, done ? "✓" : String(n)),
    el("div", { class: "cs-body" }, el("h3", {}, title), body));
}

// installStep: tool = { key, name, cmd, api } (TOOL)
const TOOL = {
  claude: { name: "Claude Code", cmd: "claude", install: "/api/claude/install", login: "/api/claude/login", loginCmd: "claude auth login" },
  grok: { name: "Grok", cmd: "grok", install: "/api/providers/grok/install", login: "/api/providers/grok/login", loginCmd: "grok login" },
  codex: { name: "Codex", cmd: "codex", install: "/api/providers/codex/install", login: "/api/providers/codex/login", loginCmd: "codex login" },
};

function installStep(n, s, tool) {
  if (s.found) {
    return step(n, `${tool.name} is installed`, true,
      el("p", { class: "hint" }, `${s.version || tool.cmd} · ${s.path}`));
  }
  if (!s.installCommand) { // Grok on Windows
    return step(n, `Install ${tool.name}`, false, [
      el("p", {}, "On Windows its installer runs in Git Bash:"),
      el("code", { class: "cs-cmd" }, "curl -fsSL https://x.ai/cli/install.sh | bash"),
      el("p", { class: "hint" }, "This page notices when it is installed.")]);
  }
  const inst = s.install;
  const log = inst.log.length ? el("pre", { class: "cs-log" }, inst.log.join("\n")) : null;
  if (log) queueMicrotask(() => { log.scrollTop = log.scrollHeight; });
  return step(n, `Install ${tool.name}`, false, [
    el("p", {}, `HobStack runs your agents with ${tool.name} (the ${tool.cmd} command), and it is not on this computer yet.`),
    el("p", { class: "hint" }, "The official installer runs:"),
    el("code", { class: "cs-cmd" }, s.installCommand.join(" ")),
    log,
    inst.error ? el("p", { class: "upd-error" }, inst.error) : null,
    inst.done && !inst.error && !s.found ? el("p", { class: "upd-error" }, "The installer finished, but HobStack cannot find it. Check the output above.") : null,
    el("div", { class: "upd-actions" },
      el("button", { type: "button", class: "btn small primary", disabled: inst.running || !!busy, onclick: () => act("install", tool.install) },
        inst.running ? "Installing…" : inst.done ? "Try again" : `Install ${tool.name}`),
      el("button", { type: "button", class: "btn small", disabled: inst.running || !!busy, onclick: load }, "I installed it, check again")),
  ]);
}

function pathStep(n, s) {
  if (!s.found) return step(n, "Use claude in a terminal (optional)", false, el("p", { class: "hint" }, "After installing."));
  if (s.inPath) {
    return step(n, "claude works in a terminal", true, pathMsg ? el("p", { class: "hint" }, pathMsg) : el("p", { class: "hint" }, `${s.dir} is in your PATH.`));
  }
  return step(n, "Use claude in a terminal (optional)", false, [
    el("p", {}, `HobStack finds claude by itself, but ${s.dir} is not in your PATH, so typing claude in a terminal does not work yet.`),
    el("p", { class: "hint" }, s.os === "windows"
      ? "Adds the folder at the end of your user PATH; nothing else changes."
      : "Adds one line to your shell startup file (~/.zshrc or ~/.bash_profile)."),
    el("div", { class: "upd-actions" },
      el("button", { type: "button", class: "btn small", disabled: !!busy, onclick: () => act("path", "/api/claude/path") },
        busy === "path" ? "Adding…" : "Add to PATH")),
  ]);
}

function loginStep(n, s, tool) {
  if (!s.found) return step(n, `Log in to ${tool.name}`, false, el("p", { class: "hint" }, "After installing."));
  if (s.loggedIn) return step(n, `Logged in to ${tool.name}`, true, s.email ? el("p", { class: "hint" }, s.email) : null);
  const kind = "login-" + tool.cmd;
  return step(n, `Log in to ${tool.name}`, false, [
    el("p", {}, "A terminal window opens and the browser asks you to sign in; this page notices when you are done."),
    el("div", { class: "upd-actions" },
      el("button", { type: "button", class: "btn small primary", disabled: !!busy, onclick: () => act(kind, tool.login) },
        busy === kind ? "Opening…" : "Open login"),
      el("button", { type: "button", class: "btn small", disabled: !!busy, onclick: load }, "Check again")),
    el("p", { class: "hint" }, `Or run ${tool.loginCmd} in a terminal yourself.`),
  ]);
}

function drawChoice(box) {
  const s = status;
  const offered = CHOICES.filter(([key]) => s[key].available !== false);
  if (!picked) picked = (offered.find(([key]) => s[key].found) || offered[0])[0]; // the first one that is installed
  box.replaceChildren(
    el("div", { class: "upd-head" }, el("h2", {}, "Choose your AI provider")),
    el("p", { class: "hint" }, "Your agents run on it, with the account you already have. You can add others later in Settings → AI providers."),
    el("div", { class: "set-modes", role: "radiogroup", "aria-label": "AI provider" },
      offered.map(([key, title, text]) => el("label", { class: "set-mode" + (picked === key ? " on" : "") },
        el("input", { type: "radio", name: "cs-provider", value: key, checked: picked === key, disabled: !!busy,
          onchange: () => { picked = key; draw(); box.querySelector("input:checked")?.focus(); } }),
        el("span", {}, el("strong", {}, title, s[key].found ? el("span", { class: "cs-tag" }, "installed") : null), el("span", { class: "hint" }, text))))),
    el("div", { class: "upd-actions cs-foot" },
      el("button", { type: "button", class: "btn small primary", disabled: !!busy, onclick: choose }, busy === "choose" ? "Checking…" : "Continue")));
}

function draw() {
  if (!overlay) return;
  const box = overlay.firstChild;
  const s = status;
  if (!s) { box.replaceChildren(el("p", { class: "hint" }, "Loading…")); return; }
  if (choosing) { drawChoice(box); return; }
  const id = target || s.main;
  const p = s[id];
  const tool = TOOL[id];
  const steps = id === "claude"
    ? [installStep(1, p, tool), pathStep(2, p), loginStep(3, p, tool)]
    : [installStep(1, p, tool), loginStep(2, p, tool)];
  const back = first && el("button", { type: "button", class: "btn small ghost", onclick: () => { clearTimeout(timer); choosing = true; draw(); } }, "Back");
  const leave = works(p)
    ? el("button", { type: "button", class: "btn small primary", onclick: close }, "Continue")
    : target ? el("button", { type: "button", class: "btn small", onclick: close }, "Close")
      : p.found && el("button", { type: "button", class: "btn small ghost", onclick: () => { skipLogin(); close(); } }, "Continue without logging in");
  box.replaceChildren(
    el("div", { class: "upd-head" }, el("h2", {}, works(p) ? `${tool.name} is ready` : `Set up ${tool.name}`)),
    el("ol", { class: "cs-steps" }, steps),
    el("div", { class: "upd-actions cs-foot" }, back, leave));
}

function open() {
  overlay = el("div", { class: "upd-overlay cs-overlay" },
    el("div", { class: "upd-box cs-box", role: "dialog", "aria-modal": "true", "aria-label": "AI provider" }));
  document.body.append(overlay);
}

function close() {
  clearTimeout(timer);
  overlay?.remove();
  overlay = null;
  choosing = first = false;
  picked = target = "";
  onClose?.();
  onClose = null;
  maybeShowIntro(); // the first-start intro waited for this page
}

// claudeChecked: resolves after the first check (the overlay is open by then if it is needed), so the intro
// does not open under it. Started once from app.js.
let checked;
export const claudeChecked = new Promise((resolve) => { checked = resolve; });
export function initClaudeSetup() { load().finally(checked); }
