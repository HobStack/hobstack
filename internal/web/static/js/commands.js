import { api } from "./api.js";
import { el, toast } from "./ui.js";
import { confirmDialog } from "./dialog.js";

// Settings -> Commands and a project's Settings -> Commands: what is risky, described in words (the agent judges its
// commands against them and asks), and under them, folded, the exact commands with a rule of their own.

const MODES = [["allow", "Allow"], ["ask", "Ask"], ["block", "Block"]];

// modeSwitch: the Allow / Ask / Block switch; onChange(mode)
function modeSwitch(current, onChange, { inherit = null, disabled = false } = {}) {
  const opts = inherit ? [["", `Inherit (${inherit})`], ...MODES] : MODES;
  return el("div", { class: "cmd-seg", role: "group" }, opts.map(([v, label]) =>
    el("button", { type: "button", class: "seg-btn" + (v === current ? " active" : ""), "aria-pressed": String(v === current), disabled,
      onclick: () => onChange(v) }, label)));
}

// saver: load() and save(path, body) that do not overlap; busy() disables the buttons meanwhile.
function saver(read, draw) {
  let busy = false;
  const load = async () => { try { await read(); draw(); } catch (err) { toast(err.message); } };
  const save = async (path, body, method = "PUT") => {
    if (busy) return;
    busy = true; draw();
    try { await api(path, { method, body }); busy = false; await load(); }
    catch (err) { busy = false; toast(err.message); draw(); }
  };
  return { load, save, busy: () => busy };
}

const removeBtn = (what, disabled, onclick) =>
  el("button", { type: "button", class: "link-btn danger", disabled, "aria-label": `Remove ${what}`, onclick }, "Remove");

// addLine: a field with its button; Enter adds
function addLine({ placeholder, label, button, maxlength, cls = "", disabled, onAdd }) {
  const input = el("input", { type: "text", maxlength, placeholder, "aria-label": label });
  const add = () => { const v = input.value.trim(); if (v) onAdd(v); };
  input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); add(); } });
  return el("div", { class: `cmd-add ${cls}` }, input, el("button", { type: "button", class: "btn small", disabled, onclick: add }, button));
}

// dangerRow: the description, the commands HobStack knows for it, and what is done about it
function dangerRow(d, control, remove = null) {
  return el("div", { class: "cmd-row danger-row" },
    el("div", { class: "danger-text" }, el("span", {}, d.text),
      d.commands?.length ? el("span", { class: "danger-known" }, `HobStack itself stops ${d.commands.join(", ")}`) : null),
    control, remove);
}

const addDanger = (disabled, onAdd) => addLine({ placeholder: "e.g. Sends emails to customers", label: "Something risky, in your words",
  button: "+ Add", maxlength: 160, cls: "danger-add", disabled, onAdd });

// exact: the folded list of exact commands; it stays open while the page is redrawn
function exact(state, count, ...body) {
  return el("details", { class: "cmd-exact", open: state.open, ontoggle: (e) => { state.open = e.target.open; } },
    el("summary", {}, count ? `Exact commands (${count})` : "Exact commands"),
    el("p", { class: "hint" }, "A rule for one command wins over the descriptions, however the command is written: rm -rf also covers rm -r. Of two rules the longer one decides, and Block always wins."),
    ...body);
}

const HINT = "Agents judge each command against these descriptions, in any language or framework. Ask: the agent explains what the command does and waits for your OK in Needs you, for that command only. " +
  "Block: it does not run it. What can be made again, like node_modules or build output, is deleted without asking. It is a safety net, not a sandbox: a command an agent misjudges can still run.";

// globalCommands: Settings -> Commands (every change is saved at once).
export function globalCommands() {
  const box = el("section", { class: "section cmd-rules" });
  let dangers = [], rules = [];
  const fold = { open: false };
  const { load, save, busy } = saver(async () => {
    [dangers, rules] = await Promise.all([api("/api/settings/dangers"), api("/api/settings/commands")]);
  }, draw);
  const saveDangers = (list) => save("/api/settings/dangers", list.map(({ key, text, mode }) => ({ key, text, mode })));
  const saveRules = (list) => save("/api/settings/commands", list);
  function draw() {
    box.replaceChildren(
      el("h2", {}, "Commands"),
      el("p", { class: "hint" }, HINT),
      el("div", { class: "cmd-table" }, dangers.map((d) => dangerRow(d,
        modeSwitch(d.mode, (mode) => saveDangers(dangers.map((x) => x.key === d.key ? { ...x, mode } : x)), { disabled: busy() }),
        d.own ? removeBtn(d.text, busy(), () => saveDangers(dangers.filter((x) => x.key !== d.key))) : null))),
      addDanger(busy(), (text) => saveDangers([...dangers, { key: "", text, mode: "ask" }])),
      exact(fold, rules.length,
        el("div", { class: "cmd-table" }, rules.map((r) => el("div", { class: "cmd-row" },
          el("code", { class: "cmd-prefix" }, r.prefix),
          modeSwitch(r.mode, (mode) => saveRules(rules.map((x) => x.prefix === r.prefix ? { ...x, mode } : x)), { disabled: busy() }),
          removeBtn(r.prefix, busy(), () => saveRules(rules.filter((x) => x.prefix !== r.prefix)))))),
        addLine({ placeholder: "e.g. docker", label: "Command", button: "+ Add command", maxlength: 80, disabled: busy(),
          onAdd: (prefix) => saveRules([...rules, { prefix, mode: "ask" }]) })),
      el("div", { class: "cmd-reset" }, el("button", { type: "button", class: "link-btn", disabled: busy(), onclick: async () => {
        if (!(await confirmDialog("Reset to the defaults? The descriptions and the exact commands you added for all projects are removed.", { ok: "Reset", danger: true }))) return;
        save("/api/settings/commands/reset", undefined, "POST");
      } }, "Reset to defaults")));
  }
  load();
  return box;
}

// projectCommands: the same for one project: Inherit or its own answer, plus what only this project has.
export function projectCommands(projectId) {
  const box = el("section", { class: "section cmd-rules" });
  let data = { global: [], project: [], warnings: [], dangers: [], projectDangers: [] };
  const fold = { open: false };
  const { load, save, busy } = saver(async () => { data = await api(`/api/projects/${projectId}/commands`); }, draw);
  const setMode = (prefix, mode) => {
    const rest = data.project.filter((x) => x.prefix !== prefix);
    save(`/api/projects/${projectId}/commands`, mode ? [...rest, { prefix, mode }] : rest);
  };
  const saveDangers = (list) => save(`/api/projects/${projectId}/dangers`, list.map(({ key, text, mode }) => ({ key, text, mode })));
  const setDanger = (d, mode) => {
    const has = data.projectDangers.some((x) => x.key === d.key);
    if (!mode) return saveDangers(data.projectDangers.filter((x) => x.key !== d.key));
    saveDangers(has ? data.projectDangers.map((x) => x.key === d.key ? { ...x, mode } : x) : [...data.projectDangers, { key: d.key, text: "", mode }]);
  };
  function draw() {
    const own = data.project.filter((r) => !data.global.some((g) => g.prefix === r.prefix));
    box.replaceChildren(
      el("h2", {}, "Commands"),
      el("p", { class: "hint" }, "What agents must ask you about before they run it. The answers come from HobStack's Settings; change them here for this project, or add something only this project has. Changes save immediately."),
      el("div", { class: "cmd-table" },
        data.dangers.map((d) => dangerRow(d, modeSwitch(data.projectDangers.find((x) => x.key === d.key)?.mode || "", (m) => setDanger(d, m), { inherit: d.mode, disabled: busy() }))),
        data.projectDangers.filter((d) => d.own).map((d) => dangerRow(d, modeSwitch(d.mode, (m) => setDanger(d, m), { disabled: busy() }),
          removeBtn(d.text, busy(), () => setDanger(d, ""))))),
      addDanger(busy(), (text) => saveDangers([...data.projectDangers, { key: "", text, mode: "ask" }])),
      exact(fold, data.global.length + own.length,
        el("div", { class: "cmd-table" },
          data.global.map((g) => el("div", { class: "cmd-row" }, el("code", { class: "cmd-prefix" }, g.prefix),
            modeSwitch(data.project.find((x) => x.prefix === g.prefix)?.mode || "", (m) => setMode(g.prefix, m), { inherit: g.mode, disabled: busy() }))),
          own.map((r) => el("div", { class: "cmd-row" }, el("code", { class: "cmd-prefix" }, r.prefix),
            modeSwitch(r.mode, (m) => setMode(r.prefix, m), { disabled: busy() }),
            removeBtn(r.prefix, busy(), () => setMode(r.prefix, ""))))),
        data.warnings.length ? el("ul", { class: "cmd-warnings" }, data.warnings.map((w) => el("li", {}, w))) : null,
        addLine({ placeholder: "e.g. docker", label: "Command", button: "+ Add command", maxlength: 80, disabled: busy(), onAdd: (p) => setMode(p, "ask") })));
  }
  load();
  return box;
}
