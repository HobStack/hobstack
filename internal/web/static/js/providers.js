import { api } from "./api.js";
import { el, toast, CLI_TOOLS } from "./ui.js";
import { confirmDialog } from "./dialog.js";
import { openProviderSetup } from "./claude-setup.js";
import { toggle } from "./app-settings.js";

// ago: "5 min ago" / "2h ago" / "3d ago", for the last check
function ago(iso) {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)}h ago`;
  return `${Math.round(s / 86400)}d ago`;
}

// providers.js: Settings → AI providers. A card per provider: on or off, the main one, its setup and its accounts.
const PROVIDERS = [
  ["claude", "Claude Code", "The claude command, with your Claude subscription or API key.", claudeAccounts],
  ["grok", "Grok", "The grok command, with your Grok account. It reports no cost and no context size, so its agents show none.", (reload) => toolAccounts("grok", reload)],
  ["codex", "Codex", "The codex command, with your ChatGPT or OpenAI account. It reports no cost, so its agents show none.", (reload) => toolAccounts("codex", reload)],
];

export function providersSettings() {
  const box = el("section", { class: "section accounts" });
  const accounts = {}; // each provider's accounts, built once it is on (they keep their own state)
  let st = null;
  let busy = false;

  async function load() {
    try { st = await api("/api/providers"); } catch (err) { toast(err.message); }
    draw();
  }
  async function put(body) {
    busy = true; draw();
    try { st = await api("/api/providers", { method: "PUT", body }); } catch (err) { toast(err.message); }
    busy = false; draw();
  }

  function state(p) {
    if (p.available === false) return el("span", { class: "acct-state" }, "Not available on this system yet");
    if (!p.found) return el("span", { class: "acct-state" + (p.on ? " bad" : "") }, "Not installed");
    if (!p.on) return el("span", { class: "acct-state" }, "Installed");
    return p.loggedIn ? el("span", { class: "acct-state ok" }, "Works") : el("span", { class: "acct-state bad" }, "Not logged in");
  }

  function card([id, name, text, list]) {
    const p = st[id];
    const main = st.main === id;
    if (p.on && p.found && !accounts[id]) accounts[id] = list(load);
    const sw = main || p.available === false && !p.on ? null : toggle(p.on, `Use ${name}`, (on) => put({ provider: id, on }), busy);
    return el("div", { class: "prov-card" },
      el("div", { class: "prov-head" },
        el("div", { class: "acct-main" }, el("strong", {}, name), main ? el("span", { class: "prov-main" }, "Main") : null, state(p),
          p.agents ? el("span", { class: "hint" }, `${p.agents} ${p.agents === 1 ? "agent" : "agents"}`) : null),
        el("div", { class: "acct-actions" },
          p.on && !(p.found && p.loggedIn) ? el("button", { type: "button", class: "btn small", onclick: () => openProviderSetup(id, load) }, "Set up…") : null,
          p.on && !main && p.found && p.loggedIn ? el("button", { type: "button", class: "btn small", disabled: busy, onclick: () => put({ main: id }) }, "Make main") : null,
          sw)),
      el("p", { class: "hint" }, text),
      p.on && accounts[id] ? accounts[id] : null);
  }

  function draw() {
    box.replaceChildren(
      el("h2", {}, "AI providers"),
      el("p", { class: "hint" }, "What your agents can run on. New agents and HobStack's own helpers (Kai, the project wizard, the map) use the main provider; with more than one on, you choose each agent's model in its settings."),
      ...(st ? PROVIDERS.map(card) : [el("p", { class: "hint" }, "Loading…")]));
  }
  draw();
  load();
  return box;
}

// toolAccounts: the accounts of Grok or Codex. "Default" is the one signed in on this machine; the others are separate logins, chosen per project.
function toolAccounts(id, reload) {
  const tool = CLI_TOOLS.find((t) => t.id === id);
  const url = `/api/providers/${id}/accounts`;
  const box = el("div", { class: "prov-accounts" });
  let list = [];
  const signedIn = {}; // id -> true / false; missing = being checked
  let adding = false;
  let busy = false;

  async function load() {
    try { list = await api(url); } catch (err) { toast(err.message); }
    draw();
    list.forEach(check);
  }
  async function check(a) {
    delete signedIn[a.id]; draw();
    try { signedIn[a.id] = (await api(`${url}/${a.id}/check`)).signedIn; } catch { signedIn[a.id] = false; }
    draw();
  }
  async function run(fn, done) {
    busy = true; draw();
    try { await fn(); if (done) toast(done, "ok"); adding = false; } catch (err) { toast(err.message); }
    busy = false;
    await load();
  }
  const LOGIN = "A terminal window opened. Log in there, then press Check.";

  function row(a) {
    const s = signedIn[a.id];
    return el("div", { class: "acct-row" },
      el("div", { class: "acct-main" }, el("strong", {}, a.name),
        el("span", { class: "acct-state" + (s === undefined ? "" : s ? " ok" : " bad") }, s === undefined ? "Checking…" : s ? "Works" : "Not logged in")),
      el("div", { class: "acct-actions" },
        el("span", { class: "hint" }, a.projects ? `Used by ${a.projects} ${a.projects === 1 ? "project" : "projects"}` : "Not used"),
        el("button", { type: "button", class: "btn small", disabled: busy, onclick: () => check(a) }, "Check"),
        el("button", { type: "button", class: "btn small", disabled: busy,
          onclick: () => run(() => api(`${url}/${a.id}/login`, { method: "POST" }), LOGIN) }, "Log in"),
        el("button", { type: "button", class: "link-btn danger", disabled: busy || a.projects > 0,
          title: a.projects ? "Move its projects to another account first" : null,
          onclick: async () => { if (await confirmDialog(`Delete the ${tool.name} account ${a.name}?`, { ok: "Delete", danger: true })) run(() => api(`${url}/${a.id}`, { method: "DELETE" })); } }, "Delete")));
  }
  function addForm() {
    const name = el("input", { type: "text", maxlength: 40, placeholder: "e.g. Work", "aria-label": "Account name" });
    const save = () => run(() => api(url, { method: "POST", body: { name: name.value.trim() } }), LOGIN);
    name.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); save(); } });
    queueMicrotask(() => name.focus());
    return el("div", { class: "acct-add" },
      el("p", { class: "hint" }, `A terminal opens with ${tool.cmd} login: sign in with the other account in the browser. ${tool.name} keeps the sign-in in HobStack's folder on this machine, apart from the Default one. An agent on this account could read it.`),
      el("div", { class: "acct-form" }, name,
        el("button", { type: "button", class: "btn small primary", disabled: busy, onclick: save }, "Add and log in"),
        el("button", { type: "button", class: "btn small", onclick: () => { adding = false; draw(); } }, "Cancel")));
  }
  function draw() {
    box.replaceChildren(
      el("h3", {}, "Accounts"),
      el("div", { class: "acct-table" },
        el("div", { class: "acct-row" },
          el("div", { class: "acct-main" }, el("strong", {}, "Default"), el("span", { class: "hint" }, `the ${tool.cmd} you are logged in with`)),
          el("div", { class: "acct-actions" }, el("button", { type: "button", class: "btn small", disabled: busy, onclick: () => openProviderSetup(id, reload) }, "Log in…"))),
        list.map(row)),
      adding ? addForm() : el("div", { class: "cmd-add" },
        el("button", { type: "button", class: "btn small", disabled: busy, onclick: () => { adding = true; draw(); } }, "+ Add account")));
  }
  draw();
  load();
  return box;
}

// claudeAccounts: "Default" is the logged-in CLI (informational only);
// the others have a token from `claude setup-token` and are chosen per project.
function claudeAccounts() {
  const box = el("div", { class: "prov-accounts" });
  let list = [];
  let def = null;      // claude auth status; null = we do not know yet
  let busy = 0;        // the id of the account being checked/saved now (-1 = Add)
  let replacing = 0;   // the account with the "Replace token" form open
  let adding = false;

  async function load() {
    try { list = await api("/api/accounts"); } catch (err) { toast(err.message); }
    draw();
  }
  async function loadDefault() {
    try { def = await api("/api/accounts/default"); } catch { def = { loggedIn: false }; }
    draw();
  }
  // run: an action on an account; the buttons stay disabled until it finishes (Check can take a few seconds)
  async function run(id, fn) {
    busy = id; draw();
    try { await fn(); } catch (err) { toast(err.message); }
    busy = 0;
    await load();
  }

  function state(a) {
    if (busy === a.id) return el("span", { class: "acct-state" }, "Checking…");
    if (a.lastError) return el("span", { class: "acct-state bad", title: a.lastError }, a.lastError);
    if (a.checkedAt) return el("span", { class: "acct-state ok" }, `Works · checked ${ago(a.checkedAt)}`);
    return el("span", { class: "acct-state" }, "Not checked yet");
  }

  function tokenInput() {
    return el("input", { type: "password", autocomplete: "off", spellcheck: "false", placeholder: "sk-ant-oat01-…", "aria-label": "Token" });
  }

  function replaceForm(a) {
    const token = tokenInput();
    const save = () => run(a.id, async () => {
      await api(`/api/accounts/${a.id}`, { method: "PUT", body: { token: token.value.trim() } });
      replacing = 0;
    });
    token.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); save(); } });
    queueMicrotask(() => token.focus());
    return el("div", { class: "acct-form" }, token,
      el("button", { type: "button", class: "btn small primary", disabled: !!busy, onclick: save }, "Save and check"),
      el("button", { type: "button", class: "btn small", onclick: () => { replacing = 0; draw(); } }, "Cancel"));
  }

  function row(a) {
    const used = a.projects ? `Used by ${a.projects} ${a.projects === 1 ? "project" : "projects"}` : "Not used";
    return el("div", { class: "acct-row" },
      el("div", { class: "acct-main" },
        el("strong", {}, a.name),
        el("code", { class: "acct-hint" }, a.tokenHint ? `••••${a.tokenHint}` : "••••"),
        state(a)),
      el("div", { class: "acct-actions" },
        el("span", { class: "hint" }, used),
        el("button", { type: "button", class: "btn small", disabled: !!busy,
          onclick: () => run(a.id, () => api(`/api/accounts/${a.id}/check`, { method: "POST" })) }, "Check"),
        el("button", { type: "button", class: "btn small", disabled: !!busy,
          onclick: () => { replacing = replacing === a.id ? 0 : a.id; draw(); } }, "Replace token"),
        el("button", { type: "button", class: "link-btn danger", disabled: !!busy || a.projects > 0,
          title: a.projects ? "Move its projects to another account first" : null,
          onclick: async () => { if (await confirmDialog(`Delete the Claude account ${a.name}?`, { ok: "Delete", danger: true })) run(a.id, () => api(`/api/accounts/${a.id}`, { method: "DELETE" })); } }, "Delete")),
      replacing === a.id ? replaceForm(a) : null);
  }

  function defaultRow() {
    let text = "…";
    let cls = "acct-state";
    if (def && def.loggedIn) {
      text = [def.email || def.authMethod, def.subscriptionType].filter(Boolean).join(" · ");
      cls += " ok";
    } else if (def) {
      text = "Not logged in: run claude in a terminal and log in";
      cls += " bad";
    }
    return el("div", { class: "acct-row" },
      el("div", { class: "acct-main" }, el("strong", {}, "Default"), el("span", { class: "hint" }, "the logged-in Claude CLI"),
        el("span", { class: cls }, text)));
  }

  function addForm() {
    const name = el("input", { type: "text", maxlength: 40, placeholder: "e.g. Work", "aria-label": "Account name" });
    const token = tokenInput();
    const save = () => run(-1, async () => {
      await api("/api/accounts", { method: "POST", body: { name: name.value.trim(), token: token.value.trim() } });
      adding = false;
    });
    queueMicrotask(() => name.focus());
    return el("div", { class: "acct-add" },
      el("p", { class: "hint" }, "In a terminal, run ", el("code", {}, "claude setup-token"),
        " and sign in with the other account in the browser. Paste the token it prints. It is stored in HobStack's database on this machine and never shown again in the UI. Agents of projects on this account run with it in their environment, so an agent with Shell (or a Library tool) could read it."),
      el("div", { class: "acct-form" }, name, token,
        el("button", { type: "button", class: "btn small primary", disabled: !!busy, onclick: save }, busy === -1 ? "Checking…" : "Add and check"),
        el("button", { type: "button", class: "btn small", onclick: () => { adding = false; draw(); } }, "Cancel")));
  }

  function draw() {
    box.replaceChildren(
      el("h3", {}, "Accounts"),
      el("p", { class: "hint" }, "Each project runs on Default or on one of these accounts (pick it in the project's Settings). Use this to keep work projects on the company subscription."),
      el("div", { class: "acct-table" }, defaultRow(), list.map(row)),
      adding ? addForm() : el("div", { class: "cmd-add" },
        el("button", { type: "button", class: "btn small", disabled: !!busy, onclick: () => { adding = true; draw(); } }, "+ Add account")));
  }

  draw();
  load();
  loadDefault();
  return box;
}
