import { api } from "./api.js";
import { el, toast, effortSelect } from "./ui.js";
import { railEnabled, setRailEnabled } from "./recent-rail.js";
import { tabsEnabled, setTabsEnabled, tabMaxAge, setTabMaxAge } from "./project-tabs.js";
import { TAB_AGES } from "./project-tabs-logic.js";
import { setupAgain } from "./setup-first.js";
import { feedbackRows } from "./feedback.js";
import { MODES, MODES_NOW, refreshAssistant, newChat } from "./assistant.js";
import { confirmDialog } from "./dialog.js";
import { personaSettings } from "./persona-settings.js";
import { factsSettings } from "./facts-settings.js";
import { personaName, setPersona } from "./persona.js";
import { SETTINGS_TABS } from "./kai-logic.js";

// app-settings.js: the app's own settings, one section each in Settings: General (start at login, window,
// floating button, feedback, quit), Interface (tabs, recent projects, tips), Notifications and Assistant. HobStack runs without a
// terminal (on Windows the console is hidden), so it is stopped from General; started again, it opens the UI.

// fill: replaceChildren without the holes from conditions (native replaceChildren writes false / null as text)
function fill(box, ...children) { box.replaceChildren(...children.flat().filter((c) => c != null && c !== false && c !== "")); }

// settingRow: one setting: the title and its explanation on the left, the control on the right
// off: the setting cannot be used here (greyed); nested: it belongs to the row above (indented)
export function settingRow(title, hint, control, { off = false, nested = false } = {}) {
  return el("div", { class: "set-row" + (off ? " off" : "") + (nested ? " nested" : "") },
    el("div", { class: "set-text" }, el("strong", {}, title), hint ? el("span", { class: "hint" }, hint) : null),
    control ? el("div", { class: "set-control" }, control) : null);
}

// toggle: an on/off switch; label is read by screen readers (the visible title is in the row)
export function toggle(checked, label, onchange, disabled = false) {
  return el("label", { class: "set-switch" },
    el("input", { type: "checkbox", class: "switch-input", checked, disabled, "aria-label": label,
      onchange: (e) => onchange(e.target.checked) }),
    el("span", { class: "switch-track", "aria-hidden": "true" }));
}

// sectionHead: the title and the line under it, the same in every section
export function sectionHead(title, text) {
  return [el("h2", {}, title), text ? el("p", { class: "hint set-lead" }, text) : null];
}

// appState: GET /api/app, shared by the three sections; the PUTs return the new state
function appState(draw) {
  const s = { st: null, busy: false };
  s.load = async () => {
    try { s.st = await api("/api/app"); } catch (err) { if (err.status !== 503) toast(err.message); s.st = null; }
    draw();
  };
  s.put = async (path, body) => {
    s.busy = true; draw();
    try { s.st = await api(path, { method: "PUT", body }); } catch (err) { toast(err.message); }
    s.busy = false; draw();
  };
  return s;
}

// generalSettings: Settings > General
export function generalSettings() {
  const box = el("section", { class: "section set-section" });
  const s = appState(draw);
  const feedback = feedbackRows(settingRow, toggle); // built once: it keeps its own state

  async function quit(force) {
    try {
      await api("/api/app/quit", { method: "POST", body: { force } });
    } catch (err) {
      if (err.status === 409 && err.data && (err.data.running || err.data.terminals)) {
        const n = err.data.running, t = err.data.terminals;
        const terms = t ? `${t} terminal${t === 1 ? " has a command" : "s have commands"} running` : "";
        const text = [n && "The agents' tasks go back to Queued and continue the next time HobStack starts.", t && n && `${terms}; quitting stops what runs there.`,
          t && !n && "Quitting stops what runs in them."].filter(Boolean).join(" ");
        if (await confirmDialog(text,
          { title: `${n ? `${n} agent${n === 1 ? " is" : "s are"} working right now` : terms}. Quit anyway?`, ok: "Quit anyway", danger: true })) quit(true);
        return;
      }
      toast(err.message);
      return;
    }
    document.body.replaceChildren(el("main", { class: "app-stopped" },
      el("div", { class: "logo", "aria-hidden": "true" }, "H"),
      el("h1", {}, "HobStack stopped"),
      el("p", { class: "hint" }, "Start it again to continue; this page opens by itself.")));
  }

  // openIn: App window / Browser as a two-button switch (only where the window exists)
  function openIn(st) {
    if (!st.windowSupported && !st.windowReason) return null;
    const off = s.busy || !st.windowSupported;
    const opt = (value, label) => el("button", { type: "button", class: "seg-btn" + (st.openIn === value ? " active" : ""),
      "aria-pressed": String(st.openIn === value), disabled: off,
      onclick: () => { if (st.openIn !== value) s.put("/api/app/open-in", { openIn: value }); } }, label);
    return settingRow("Open HobStack in",
      st.windowSupported ? "Its own window, like any other app, or a tab in your default browser. Takes effect the next time you open HobStack."
        : `App window is not available: ${st.windowReason}`,
      el("div", { class: "cmd-seg", role: "group", "aria-label": "Open HobStack in" }, opt("window", "App window"), opt("browser", "Browser")),
      { off: !st.windowSupported });
  }

  function draw() {
    const st = s.st;
    if (!st) { fill(box, sectionHead("General"), el("p", { class: "hint" }, "Loading…")); return; }
    const where = st.os === "windows" ? "Windows" : st.os === "darwin" ? "macOS" : "Your desktop";
    const shown = window.hobstackApp ? "window" : "tab";
    fill(box,
      sectionHead("General", `HobStack runs in the background at ${location.origin}; you can close the terminal and this ${shown}. Starting it again opens it.`),
      el("div", { class: "set-group" },
        settingRow("Start HobStack when I log in", `${where} starts it in the background, without opening it.`,
          toggle(st.autostart, "Start HobStack when I log in", (on) => s.put("/api/app/autostart", { enabled: on }), s.busy || !st.supported),
          { off: !st.supported }),
        openIn(st),
        st.floatingSupported && settingRow("Floating button on the desktop",
          `${personaName()}'s icon above all windows. Right-click it for Quick Chat and the rest of its menu, drag it to move it.`,
          toggle(!!st.floating, "Floating button on the desktop", (on) => s.put("/api/app/floating", { on }), s.busy)),
        st.os === "windows" && settingRow("Notification area", "HobStack also sits next to the clock: click the H to open it, right-click to quit.", null)),
      el("h3", { class: "set-sub" }, "Feedback"),
      feedback,
      el("h3", { class: "set-sub" }, "Stop"),
      el("div", { class: "set-group" },
        settingRow("Quit HobStack", "Stops the app and every agent. Tasks in progress go back to Queued and continue the next time HobStack starts.",
          el("button", { type: "button", class: "btn small danger", onclick: () => quit(false) }, "Quit")),
        settingRow("Log", el("code", { class: "set-path" }, st.logFile), null)));
  }

  draw();
  s.load();
  return box;
}

// interfaceSettings: Settings > Interface (all in this browser's localStorage)
export function interfaceSettings() {
  const box = el("section", { class: "section set-section" });
  function draw() {
    const tabs = tabsEnabled();
    fill(box,
      sectionHead("Interface", "How HobStack looks on this computer."),
      el("div", { class: "set-group" },
        settingRow("Project tabs", "A tab for each project you open, under the top bar; click one to switch. Up to 8.",
          toggle(tabs, "Project tabs", (on) => { setTabsEnabled(on); draw(); })),
        tabs && settingRow("Close tabs I haven't opened for",
          "Only weekdays count: tabs do not close over the weekend. The tab you are on never closes.",
          el("select", { class: "select-small", value: String(tabMaxAge()), "aria-label": "Close tabs I haven't opened for",
            onchange: (e) => setTabMaxAge(Number(e.target.value)) },
          TAB_AGES.map(([ms, label]) => el("option", { value: String(ms) }, label))), { nested: true }),
        window.hobstackApp && settingRow("Recent projects on the side",
          "Up to 5 recently opened projects at the left edge of this window; click one to open it.",
          toggle(railEnabled(), "Recent projects on the side", (on) => setRailEnabled(on))),
        settingRow("Setup", "Goes through how you work, the theme and the layouts again, and brings back the short note at the top of each page.",
          el("button", { type: "button", class: "btn small", onclick: setupAgain }, "Set up again"))));
  }
  draw();
  return box;
}

// notificationSettings: Settings > Notifications (system notifications; app.json)
export function notificationSettings() {
  const box = el("section", { class: "section set-section" });
  const s = appState(draw);
  function draw() {
    const st = s.st;
    if (!st) { fill(box, sectionHead("Notifications"), el("p", { class: "hint" }, "Loading…")); return; }
    const row = (key, checked, title, hint) => settingRow(title, hint,
      toggle(checked, title, (on) => s.put("/api/app/notify", { [key]: on }), s.busy));
    fill(box,
      sectionHead("Notifications", "System notifications while you are not looking at the project. A project can turn them off in its Settings."),
      el("div", { class: "set-group" },
        row("done", st.notifyDone !== false, "When a project finishes", "A project that was working has stopped for a minute."),
        row("needs", st.notifyNeeds !== false, "When something needs me", "New questions, approvals and blocked tasks in Needs you."),
        row("kai", st.notifyKai !== false, `${personaName()}'s reports`, `${personaName()} reported by itself about work it follows, while you were not looking at its chat.`)));
  }
  draw();
  s.load();
  return box;
}

// assistantSettings: the assistant's settings (app.json assistant, PUT /api/assistant/settings), drawn in the window over its
// page (assistant-window.js), one pane per tab (kai-logic.js SETTINGS_TABS). Returns { el, show(tab), isDirty() } (dirty = a name
// or personality typed and not saved).
export function assistantSettings() {
  const note = el("p", { class: "hint" }); // until it is read
  const panes = Object.fromEntries(SETTINGS_TABS.map(([key]) => [key, el("div", { class: "as-pane", id: `as-${key}`, role: "tabpanel", "aria-labelledby": `as-tab-${key}`, hidden: true })]));
  const box = el("section", { class: "section set-section" }, note, Object.values(panes));
  let d = null, app = {}, info = { models: [], efforts: [] }, accounts = [], busy = false, failed = "";
  const facts = factsSettings();
  let persona = null; // the Persona group: built once, so a text not saved yet survives the redraws below

  async function load() {
    try {
      [d, info, accounts, app] = await Promise.all([
        api("/api/assistant"),
        api("/api/info").catch(() => ({ models: [], efforts: [] })),
        api("/api/accounts").catch(() => []),
        api("/api/app").catch(() => ({})),
      ]);
    } catch (err) { failed = err.message; }
    if (d) persona = personaSettings(d.prefs || {}, (prefs) => { d.prefs = prefs; setPersona(prefs); draw(); });
    draw();
  }
  async function put(body) {
    busy = true; draw();
    try {
      d.prefs = await api("/api/assistant/settings", { method: "PUT", body });
      refreshAssistant(); // the panel and the button follow at once
    } catch (err) { toast(err.message); }
    busy = false; draw();
  }

  function draw() {
    if (!d) {
      note.textContent = failed ? `The assistant is not available: ${failed}` : "Loading…";
      return;
    }
    note.hidden = true;
    const p = d.prefs || {};
    const modes = el("div", { class: "set-modes", role: "radiogroup", "aria-label": "Mode" },
      MODES.map(([key, title, text]) => el("label", { class: "set-mode" + (p.mode === key ? " on" : "") },
        el("input", { type: "radio", name: "hsa-mode", value: key, checked: p.mode === key, disabled: busy,
          onchange: () => put({ mode: key }) }),
        el("span", {}, el("strong", {}, title), el("span", { class: "hint" }, text)))));

    const models = info.models || [];
    const model = el("select", { class: "select-small", "aria-label": "Model", disabled: busy,
      onchange: (e) => put({ model: e.target.value }) },
      el("option", { value: "" }, "Default (Sonnet)"),
      models.map((m) => el("option", { value: m.id }, m.label)),
      p.model && !models.some((m) => m.id === p.model) ? el("option", { value: p.model }, p.model) : null);
    model.value = p.model || "";
    const effort = effortSelect(info.efforts, p.effort || "");
    effort.classList.add("select-small");
    effort.disabled = busy;
    effort.addEventListener("change", () => put({ effort: effort.value }));
    const account = el("select", { class: "select-small", "aria-label": "Claude account", disabled: busy,
      onchange: (e) => put({ accountId: Number(e.target.value) }) },
      el("option", { value: "0" }, "Default"),
      (accounts || []).map((a) => el("option", { value: String(a.id) }, a.name)),
      // an account deleted after it was chosen: shown, so the select is not blank (the assistant says it was deleted)
      p.accountId && !(accounts || []).some((a) => a.id === p.accountId)
        ? el("option", { value: String(p.accountId) }, "(deleted account)") : null);
    account.value = String(p.accountId || 0);

    const bubble = el("select", { class: "select-small", "aria-label": "Bubble next to the desktop icon", disabled: busy,
      onchange: (e) => put({ bubble: e.target.value }) },
      [["", "Ready-made phrases"], ["ai", `Written by ${personaName()}`], ["off", "Off"]].map(([v, label]) => el("option", { value: v }, label)));
    bubble.value = p.bubble || "";

    const perDay = [1, 3, 5, 10, 20], max = Number(p.ideasMax) || 5;
    const ideasMax = el("select", { class: "select-small", "aria-label": "Suggestions a day", disabled: busy || p.ideasOff,
      onchange: (e) => put({ ideasMax: Number(e.target.value) }) },
      [...new Set([...perDay, max])].sort((a, b) => a - b).map((v) => el("option", { value: String(v) }, String(v))));
    ideasMax.value = String(max);

    // the context limit: -1 = never, 0 = the default (150K); a value set by hand elsewhere still shows
    const limits = [[50000, "50K tokens"], [100000, "100K tokens"], [0, "150K tokens (default)"], [200000, "200K tokens"], [-1, "Never"]];
    const cur = Number(p.contextLimit) || 0;
    const context = el("select", { class: "select-small", "aria-label": "Start a fresh session after", disabled: busy,
      onchange: (e) => put({ contextLimit: Number(e.target.value) }) },
      limits.map(([v, label]) => el("option", { value: String(v) }, label)),
      limits.some(([v]) => v === cur) ? null : el("option", { value: String(cur) }, `${Math.round(cur / 1000)}K tokens`));
    context.value = String(cur);

    const focused = box.contains(document.activeElement) ? document.activeElement : null; // the persona form is moved, not rebuilt
    const usd = (n) => "$" + (Number(n) || 0).toFixed(2);
    const sp = d.spend || {};
    fill(panes.persona, persona);
    fill(panes.about, facts);
    fill(panes.behavior,
      el("h3", { class: "set-sub" }, "Mode"),
      el("div", { class: "set-group" }, el("div", { class: "set-row set-modes-row" }, modes)),
      el("p", { class: "hint set-note" }, MODES_NOW),
      el("p", { class: "hint set-note" }, "In every mode, anything with a key or token, installing an MCP server that runs a command, installing a skill and turning on Full autonomy always wait for you."),
      el("h3", { class: "set-sub" }, "Following"),
      el("div", { class: "set-group" },
        settingRow("Follow work", `${personaName()} follows the work it was given and what you ask it to follow, and reports by itself when it is done, stuck or needs you: at most once a minute and 30 times a day. Off: what it follows is kept, but it does not look.`,
          toggle(!p.followOff, "Follow work", (on) => put({ followOff: !on }), busy))),
      el("h3", { class: "set-sub" }, "Suggestions"),
      el("div", { class: "set-group" },
        settingRow("Suggest things by itself", `Once a day, after you worked, ${personaName()} looks at what you and the agents do again and again and suggests what would save you work: a hook, a tool, a skill, a recurring task, a connection. It may ask one short question a day, and the leads can suggest things too. Nothing starts before you press Apply.`,
          toggle(!p.ideasOff, "Suggest things by itself", (on) => put({ ideasOff: !on }), busy)),
        settingRow("Suggestions a day", "At most this many cards, from it and the leads together.", ideasMax, { off: p.ideasOff }),
        settingRow("Look now", "Looks through the last two months right away. It takes a few minutes; what it finds comes in its chat.",
          el("button", { type: "button", class: "btn small", disabled: busy || p.ideasOff, onclick: async (e) => {
            const btn = e.currentTarget;
            btn.disabled = true;
            try { await api("/api/assistant/ideas/look", { method: "POST", body: {} }); toast(`${personaName()} is looking`, "ok"); }
            catch (err) { toast(err.message); }
            btn.disabled = false;
          } }, "Look now"), { off: p.ideasOff })));
    fill(panes.model,
      el("h3", { class: "set-sub" }, "Model"),
      el("div", { class: "set-group" },
        settingRow("Model", "The Claude model that answers. Sonnet by default.", model),
        settingRow("Effort", "How hard it thinks before answering. Higher is better on hard questions, but slower and costs more. Default lets Claude Code choose.", effort),
        settingRow("Claude account", "Default uses the Claude Code you are signed in with. Add other accounts in Settings → Claude accounts.", account),
        settingRow("Spend", "What the assistant cost. It is not counted in any project's Total cost.",
          el("span", { class: "set-spend" }, el("span", {}, el("strong", {}, usd(sp.monthUsd)), " this month"),
            el("span", {}, el("strong", {}, usd(sp.totalUsd)), " all time")))),
      el("h3", { class: "set-sub" }, "Conversation"),
      el("div", { class: "set-group" },
        settingRow("Start a fresh session after", "When the conversation's context passes this size, the next message starts a fresh Claude session with a short recap of the last messages. A smaller context is cheaper and faster. The chat itself stays.", context),
        settingRow("New chat", "Starts a fresh conversation. Earlier messages stay saved.",
          el("button", { type: "button", class: "btn small", disabled: busy, onclick: async () => {
            if (await newChat()) toast("New chat started", "ok");
          } }, "New chat"))));
    fill(panes.display,
      el("div", { class: "set-group" },
        settingRow("Show the floating button", `The "Ask ${personaName()}" button at the bottom right of every page. Off: its page and ⌘K still open it.`,
          toggle(!p.hidden, "Show the floating button", (on) => put({ hidden: !on }), busy)),
        app.floatingSupported && settingRow("Bubble next to the desktop icon", `While you have something unread, ${personaName()} says a few funny words beside its icon on the desktop, until you read it: other ones after 10 minutes and after an hour. Written by ${personaName()}: about what it just did, in your language, with a few extra words in each answer. It shows over every app, also when you share your screen.${app.floating ? "" : " Needs the Floating button on the desktop (Settings → General)."}`, bubble)));
    if (focused?.isConnected && document.activeElement !== focused) focused.focus({ preventScroll: true });
  }
  draw();
  load();
  const show = (tab) => { for (const [key, pane] of Object.entries(panes)) pane.hidden = key !== tab; };
  return { el: box, show, isDirty: () => !!persona?.isDirty() };
}
