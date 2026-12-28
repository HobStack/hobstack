import { api } from "./api.js";
import { overlapNote } from "./folder-overlap.js";
import { el, field, toast } from "./ui.js";
import { copyText } from "./file-view.js";
import { repoName, joinPath, cloneText, foldersState } from "./setup-start-logic.js";

// setup-start.js: New project's first step: where the project starts (a folder here, a git repository, from scratch), then only
// what that needs. A description is asked for only when there is no code to read; otherwise it is a note you may add.

const CHOICES = [
  ["folder", "A folder on this computer", "The AI reads it and proposes the team."],
  ["git", "A git repository", "HobStack clones it here, then reads it."],
  ["scratch", "From scratch", "Say what you want to build; the folder is made for you."],
];

// startStep draws the step in body. form is the wizard's (it keeps what was typed when you come back); begin() starts the
// analysis of form.workdirs / form.description. Returns what to call when the page is left.
export function startStep(body, { info, accounts, form, modelSelect, begin }) {
  let cloning = null; // the AbortController of the clone in progress
  let submit = null;  // what the button does for the chosen start; true = go on with the analysis

  const cards = CHOICES.map(([id, title, text]) => el("button", { type: "button", class: "start-choice", "data-start": id, "aria-pressed": "false",
    onclick: () => { if (form.start !== id && !cloning) { form.start = id; choose(); fields.querySelector("input, textarea")?.focus(); } } }, el("strong", {}, title), text));
  const fields = el("div", { class: "start-fields" });
  const go = el("button", { type: "submit", class: "btn primary" }, "Analyze");
  const cancel = el("button", { type: "button", class: "btn", hidden: true, onclick: () => cloning?.abort() }, "Cancel");
  const status = el("span", { class: "hint", role: "status" });

  const model = modelSelect();
  const account = accounts.length ? el("select", { value: String(form.accountId) },
    el("option", { value: "0" }, "Default · the logged-in CLI"),
    accounts.map((a) => el("option", { value: String(a.id) }, a.name))) : null;
  const picked = el("span", {});
  const showPicked = () => {
    form.model = model.value;
    form.accountId = Number(account?.value || 0);
    picked.textContent = ` · ${[model, account].filter(Boolean).map((s) => s.selectedOptions[0]?.textContent.split(" · ")[0]).join(" · ")}`;
  };
  const options = el("details", { class: "start-options" }, el("summary", {}, "Options", picked),
    el("div", { class: "start-options-in" },
      field("Model for the analysis", model, "Sonnet is a good balance; Haiku is faster."),
      account && field("Claude account", account, "The analysis and the new project's agents run on this account.")));
  options.addEventListener("change", showPicked);

  // the description: asked for (need) when there is nothing to read, else a link that opens a note
  const text = el("textarea", { value: form.description, rows: 5, maxlength: 4000, oninput: () => { form.description = text.value; } });
  const describe = el("div", { class: "start-describe" });
  let needed = null, noteOpen = false;
  function need(on, why = "") {
    if (needed === on + why) return;
    needed = on + why;
    text.placeholder = on ? "e.g. a booking site for a small hotel, with online payments" : "e.g. I only care about the payments part";
    if (on) describe.replaceChildren(...[why && el("p", { class: "start-note", role: "status" }, why), field("What do you want to build?", text)].filter(Boolean));
    else if (noteOpen || form.description.trim()) describe.replaceChildren(field("Note for the analysis · optional", text));
    else describe.replaceChildren(el("div", {}, el("button", { type: "button", class: "link-btn", onclick: () => { noteOpen = true; needed = null; need(false); text.focus(); } }, "+ Add a note for the analysis")));
  }
  // asked: the description is there, or the field says so
  function asked() {
    if (form.description.trim()) return true;
    toast("Say what you want to build.");
    text.focus();
    return false;
  }

  const browse = (onPath) => info.canPickFolder && el("button", { type: "button", class: "btn", onclick: async () => {
    try {
      const r = await api("/api/pick-folder", { method: "POST" });
      if (r?.path) onPath(r.path);
    } catch (err) { toast(err.message); }
  } }, "Browse...");

  // ---------- a folder on this computer ----------
  function folderFields() {
    const box = el("div", { class: "folder-rows" });
    let rows = [];
    const filled = () => rows.filter((r) => r.input.value.trim());
    function sync() {
      rows.forEach((r) => { r.del.hidden = rows.length === 1; });
      form.workdirs = filled().map((r) => r.input.value.trim());
      const many = form.workdirs.length > 1;
      const { empty } = foldersState(filled().map((r) => r.check));
      need(empty, empty ? `${many ? "These folders are" : "This folder is"} empty, so say what you want to build.` : "");
    }
    async function check(row) {
      const path = row.input.value.trim();
      if (path === row.asked) return;
      row.asked = path;
      row.check = null;
      row.missing.hidden = true;
      if (path) {
        let res = null;
        try { res = await api(`/api/setup/folder?path=${encodeURIComponent(path)}`); } catch { /* the server checks again at Analyze */ }
        if (row.asked !== path) return; // typed on meanwhile
        row.check = res;
        row.missing.hidden = !res || res.exists;
      }
      sync();
    }
    function add(value = "") {
      let timer = null;
      const input = el("input", { type: "text", value, "aria-label": "Project folder", placeholder: rows.length ? "e.g. ~/code/probe-landing" : "e.g. ~/code/shop",
        oninput: () => { form.workdirs = filled().map((r) => r.input.value.trim()); clearTimeout(timer); timer = setTimeout(() => check(row), 400); }, onchange: () => check(row) });
      const row = { input, check: null, asked: "", missing: el("p", { class: "start-note bad", role: "status", hidden: true }, "There is no folder at this path.") };
      const overlap = overlapNote(input); // another project already on this folder: a warning, with its link
      row.del = el("button", { type: "button", class: "btn", "aria-label": "Remove folder", onclick: () => { rows = rows.filter((r) => r !== row); line.remove(); row.missing.remove(); overlap.remove(); sync(); } }, "\u00d7");
      const line = el("div", { class: "input-row" }, input, browse((path) => { input.value = path; input.dispatchEvent(new Event("change")); }), row.del);
      rows.push(row);
      box.append(line, row.missing, overlap);
      sync();
      if (value) check(row);
    }
    const start = form.workdirs.length ? form.workdirs : [""];
    start.forEach((v) => add(v));
    fields.replaceChildren(
      el("div", { class: "field" }, el("span", { class: "label" }, "Project folder"), box,
        el("div", { class: "actions" }, el("button", { type: "button", class: "btn small", onclick: () => { add(); rows.at(-1).input.focus(); } }, "+ Add folder")),
        el("span", { class: "hint" }, "The AI only reads. Add a folder for each part of the same product (e.g. client + landing page).")),
      describe);
    go.textContent = "Analyze";
    submit = async () => {
      await Promise.all(rows.map(check));
      sync();
      if (!form.workdirs.length) { toast("Choose the project's folder."); rows[0].input.focus(); return false; }
      const gone = filled().find((r) => r.check && !r.check.exists);
      if (gone) { gone.input.focus(); return false; }
      return !foldersState(filled().map((r) => r.check)).empty || asked();
    };
  }

  // ---------- a git repository ----------
  function gitFields() {
    const home = info.workspaces || "~/HobStack";
    const suggested = () => (repoName(form.repo) ? joinPath(home, repoName(form.repo)) : "");
    let own = Boolean(form.repoDir) && form.repoDir !== suggested(); // the user chose the place
    const bad = el("div", { class: "start-error", role: "alert", hidden: true });
    const refused = (err) => { // what to do comes first, git's own words last
      const { command, git } = err.data || {};
      bad.replaceChildren(...[el("p", {}, err.message),
        command && el("div", { class: "start-command" }, el("code", {}, command), el("button", { type: "button", class: "btn small", onclick: () => copyText(command) }, "Copy")),
        git && el("p", { class: "start-error-git" }, `Git said: ${git}`)].filter(Boolean));
      bad.hidden = false;
    };
    const isCloned = () => form.cloned && form.cloned.url === form.repo && form.cloned.dir === form.repoDir;
    const sync = () => {
      bad.hidden = true;
      const empty = isCloned() && form.cloned.empty;
      need(Boolean(empty), empty ? "The repository is empty, so say what you want to build." : "");
      go.textContent = isCloned() ? "Analyze" : "Clone and analyze";
    };
    const dir = el("input", { type: "text", value: form.repoDir, placeholder: joinPath(home, "repo"), oninput: () => { own = true; form.repoDir = dir.value.trim(); sync(); } });
    const url = el("input", { type: "text", value: form.repo, placeholder: "e.g. https://github.com/owner/repo", autocapitalize: "off", spellcheck: false, oninput: () => {
      form.repo = url.value.trim();
      if (!own) { form.repoDir = suggested(); dir.value = form.repoDir; }
      sync();
    } });
    fields.replaceChildren(field("Repository address", url, "Uses the git access this computer already has."),
      el("div", { class: "field" }, el("span", { class: "label" }, "Where to put it"),
        el("div", { class: "input-row" }, dir, browse((path) => { own = true; form.repoDir = joinPath(path, repoName(form.repo) || "repo"); dir.value = form.repoDir; sync(); }))),
      bad, describe);
    sync();
    dir.setAttribute("aria-label", "Where to put it");
    submit = async () => {
      if (!repoName(form.repo)) { toast("Write the repository's address."); url.focus(); return false; }
      if (!form.repoDir) { form.repoDir = suggested(); dir.value = form.repoDir; own = false; }
      if (!isCloned()) {
        bad.hidden = true;
        const asking = { url: form.repo, dir: form.repoDir };
        url.disabled = dir.disabled = true;
        try {
          const res = await clone(asking);
          form.cloned = { ...asking, ...res };
        } catch (err) {
          if (err.name !== "AbortError") refused(err);
          return false;
        } finally { url.disabled = dir.disabled = false; }
        sync();
      }
      form.workdirs = [form.cloned.path];
      return !form.cloned.empty || asked();
    };
  }

  // clone: the server's answer comes line by line while git works; -> {path, empty}
  async function clone(asking) {
    const mine = cloning = new AbortController();
    cancel.hidden = false;
    status.textContent = cloneText("");
    try {
      const res = await fetch("/api/setup/clone", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(asking), signal: mine.signal });
      if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText);
      const reader = res.body.getReader(), utf8 = new TextDecoder();
      let rest = "";
      for (;;) {
        const { done, value } = await reader.read();
        if (done) throw new Error("The connection to HobStack was lost while cloning. Try again.");
        const lines = (rest + utf8.decode(value, { stream: true })).split("\n");
        rest = lines.pop();
        for (const line of lines.filter(Boolean)) {
          const m = JSON.parse(line);
          if (m.error) throw Object.assign(new Error(m.error[0].toUpperCase() + m.error.slice(1)), { data: m });
          if (m.path) return m;
          if (m.progress) status.textContent = cloneText(m.progress);
        }
      }
    } finally {
      if (cloning === mine) cloning = null;
      cancel.hidden = true;
      status.textContent = "";
    }
  }

  // ---------- from scratch ----------
  function scratchFields() {
    need(true);
    fields.replaceChildren(describe);
    go.textContent = "Propose the team";
    submit = async () => { form.workdirs = []; return asked(); };
  }

  function choose() {
    cards.forEach((c) => c.setAttribute("aria-pressed", String(c.dataset.start === form.start)));
    options.hidden = actions.hidden = !form.start;
    if (!form.start) return;
    needed = null;
    if (form.start !== "folder" && form.cloned && form.workdirs[0] === form.cloned.path) form.workdirs = [];
    ({ folder: folderFields, git: gitFields, scratch: scratchFields })[form.start]();
  }

  const actions = el("div", { class: "actions" }, go, cancel, status);
  body.replaceChildren(el("form", { class: "section wizard-step", onsubmit: async (e) => {
    e.preventDefault();
    if (go.disabled) return;
    go.disabled = true;
    try {
      if (await submit()) await begin();
    } catch (err) {
      toast(err.message);
    } finally { go.disabled = false; }
  } }, el("h2", {}, "1. Where does the project start?"), el("div", { class: "start-choices", role: "group", "aria-label": "Where does the project start?" }, cards), fields, options, actions));
  showPicked();
  choose();
  return () => cloning?.abort();
}
