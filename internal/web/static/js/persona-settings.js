// persona-settings.js: Settings → Assistant → Persona: the assistant's picture (saved at once), and its name and personality
// (saved with Save). The text is only for how it talks: what it may do stays with the mode and the server.
import { api, upload } from "./api.js";
import { el, toast } from "./ui.js";
import { squareBlob } from "./avatar-field.js";
import { confirmDialog } from "./dialog.js";
import { parsePersona, changedFields, followSaved, DEFAULT_NAME } from "./persona-logic.js";
import { botMark } from "./bot.js";
import { pickAvatar } from "./avatar-picker.js";
import { onPersona } from "./persona.js";

const MAX_TEXT = 4000, MAX_NAME = 40;

// EXAMPLES: they only fill the field; the user edits and saves
const EXAMPLES = [
  ["Short and direct", "Answer in one or two sentences. Start with what is blocked or waits for me. No introductions, no praise."],
  ["Friendly", "Be warm and relaxed, with a bit of humor. Explain technical terms in plain words, and say what went well too."],
  ["Demanding critic", "Question my decisions. Point out risks, missing tests and vague tasks before anything else, politely but without softening them."],
];

// personaSettings: prefs = the saved ones; onSaved(prefs) after each save. The node keeps what the user typed until they save.
export function personaSettings(prefs, onSaved) {
  let saved = prefs, busy = false;
  const chars = (t) => [...t].length; // as the server counts them

  const face = el("span", { class: "avatar-mark" });
  const file = el("input", { type: "file", accept: "image/*", hidden: true });
  const removeBtn = el("button", { type: "button", class: "btn small ghost", onclick: () => run(() => api("/api/assistant/avatar", { method: "DELETE" })) }, "Remove");
  const name = el("input", { type: "text", id: "persona-name", "aria-describedby": "persona-name-count", placeholder: DEFAULT_NAME, autocomplete: "off", value: prefs.name || "" });
  const text = el("textarea", { id: "persona-text", rows: 7, "aria-describedby": "persona-hint persona-count",
    placeholder: "For example: short answers, dry humor, always start with what is blocked." });
  text.value = prefs.persona || "";
  const nameCount = el("span", { class: "hint persona-count", id: "persona-name-count" });
  const count = el("span", { class: "hint persona-count", id: "persona-count" });
  const saveBtn = el("button", { type: "button", class: "btn small primary", onclick: save }, "Save");
  const resetBtn = el("button", { type: "button", class: "btn small ghost", onclick: reset }, `Reset to ${DEFAULT_NAME}`);

  const clean = (t) => t.trim();
  const changes = () => changedFields(saved, name.value, text.value);

  function draw() {
    const { avatar, bot } = parsePersona(saved);
    face.replaceChildren(bot ? botMark(bot, "avatar-mark-ini") : avatar ? el("span", { class: "avatar-mark-ini persona-image" }, el("img", { src: avatar, alt: "The assistant's picture" }))
      : el("span", { class: "avatar-mark-ini persona-star", "aria-hidden": "true" }, "✦"));
    const n = chars(clean(text.value));
    count.textContent = `${n} / ${MAX_TEXT}`;
    count.classList.toggle("over", n > MAX_TEXT);
    const m = chars(clean(name.value));
    nameCount.textContent = `${m} / ${MAX_NAME}`;
    nameCount.classList.toggle("over", m > MAX_NAME);
    name.readOnly = text.readOnly = busy; // what is typed during a save would be lost
    removeBtn.hidden = !avatar && !bot;
    for (const b of root.querySelectorAll("button")) b.disabled = busy;
    saveBtn.disabled = busy || !Object.keys(changes()).length || n > MAX_TEXT || m > MAX_NAME;
    resetBtn.hidden = !saved.name && !saved.persona && !saved.avatar;
  }

  // run: one request at a time; its answer is the assistant's new prefs. A failure keeps everything typed.
  async function run(fn) {
    if (busy) return false;
    busy = true; draw();
    try {
      saved = await fn();
      onSaved(saved);
      return true;
    } catch (err) {
      toast(err.message);
      return false;
    } finally { busy = false; draw(); }
  }

  async function save() {
    if (await run(() => api("/api/assistant/settings", { method: "PUT", body: changes() }))) {
      name.value = saved.name || ""; text.value = saved.persona || "";
      draw();
      toast("Saved. It applies from your next message.", "ok");
    }
  }

  async function reset() {
    if (!(await confirmDialog("The name, the picture and the personality go back to the default. The conversation stays.",
      { title: `Reset to ${DEFAULT_NAME}?`, ok: "Reset", danger: true }))) return;
    if (await run(async () => {
      saved = await api("/api/assistant/avatar", { method: "DELETE" }); // first: if it fails, the text is still there
      return api("/api/assistant/settings", { method: "PUT", body: { name: "", persona: "" } });
    })) { name.value = ""; text.value = ""; draw(); }
  }

  // choose: one of the drawn avatars, with its colors
  function choose() {
    pickAvatar({ name: parsePersona(saved).name, value: saved.avatar, clear: "Use the star", onSave: async (avatar) => {
      if (!(await run(() => api("/api/assistant/avatar", { method: "PUT", body: { avatar } })))) throw new Error("The avatar was not saved.");
    } });
  }

  file.addEventListener("change", async () => {
    const f = file.files[0];
    file.value = "";
    if (!f) return;
    let blob;
    try { blob = await squareBlob(f); } catch { toast("That image could not be read."); return; }
    const form = new FormData();
    form.append("image", blob, "avatar.png");
    run(() => upload("/api/assistant/avatar", form, "PUT"));
  });
  name.addEventListener("input", draw);
  text.addEventListener("input", draw);

  // an example never throws away what the user wrote without asking
  async function example(value) {
    if (clean(text.value) && !EXAMPLES.some(([, t]) => t === clean(text.value)) &&
      !(await confirmDialog("The example replaces the text in the field.", { title: "Use this example?", ok: "Replace" }))) return;
    text.value = value;
    draw();
    text.focus();
  }

  const root = el("div", { class: "persona" },
    el("h3", { class: "set-sub" }, "Persona"),
    el("div", { class: "set-group persona-form" },
      el("div", { class: "field" }, el("span", { class: "label" }, "Picture"),
        el("div", { class: "avatar-row" }, face,
          el("button", { type: "button", class: "btn small", onclick: choose }, "Choose an avatar\u2026"),
          el("button", { type: "button", class: "btn small", onclick: () => file.click() }, "Upload image…"), removeBtn, file),
        el("span", { class: "hint" }, "Saved right away.")),
      el("div", { class: "field" }, el("label", { class: "label", for: "persona-name" }, "Name"), name,
        nameCount),
      el("div", { class: "field" }, el("label", { class: "label", for: "persona-text" }, "Personality and instructions"), text,
        el("div", { class: "persona-under" }, el("span", { class: "hint", id: "persona-hint" }, "How it talks and what it puts first. It does not change what it may do or what it asks you before doing."), count),
        el("div", { class: "persona-examples" }, el("span", { class: "hint" }, "Examples:"),
          EXAMPLES.map(([label, value]) => el("button", { type: "button", class: "hsa-suggest", onclick: () => example(value) }, label)))),
      el("div", { class: "persona-actions" }, saveBtn, resetBtn)));
  draw();
  // another tab changed it: the fields not edited here follow
  const stop = onPersona((now) => {
    if (!root.isConnected) { stop(); return; }
    name.value = followSaved(name.value, saved.name, now.name);
    text.value = followSaved(text.value, saved.persona, now.persona);
    saved = now;
    draw();
    onSaved(now);
  });
  return root;
}
