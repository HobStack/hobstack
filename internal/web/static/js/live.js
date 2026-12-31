import { el } from "./ui.js";
import { lastAction, lastSaid } from "./live-logic.js";

const HOLD_MS = 1200; // a sentence stays at least this long: quick steps do not flicker
let stepsOpen = false; // "Details" stays as the user left it, from one run to the next

// liveNow: a run told in words: label (in the box's head) says what the agent does now and changes with it (live-logic.js), what
// the agent itself wrote last is under it. "Details", before `before` in the head, shows the raw steps. -> render(event)
export function liveNow(box, label, before = null) {
  const said = el("div", { class: "live-text live-said", hidden: true });
  const steps = el("div", { class: "live-steps", hidden: !stepsOpen });
  const more = el("button", { type: "button", class: "live-more", "aria-expanded": String(stepsOpen), title: "The steps, as the agent makes them", onclick: () => {
    stepsOpen = !stepsOpen;
    steps.hidden = !stepsOpen;
    more.setAttribute("aria-expanded", String(stepsOpen));
  } }, "Details");
  label.parentNode.insertBefore(more, before);
  box.append(said, steps);
  const renderStep = liveRenderer(steps);
  const say = sentence(label);
  return (ev) => {
    renderStep(ev);
    if (ev.type !== "assistant") return;
    const words = lastSaid(ev.message?.content), action = lastAction(ev.message?.content);
    if (words) { said.textContent = words; said.hidden = false; }
    if (action) say(action);
  };
}

// sentence: label shows what it is told, each for at least HOLD_MS, the last one wins. every = none is skipped: they wait their
// turn, a little quicker. -> say(text)
export function sentence(label, every = false) {
  label.classList.add("live-now");
  let shownAt = -Infinity, next = "", timer = 0, queue = [];
  const later = () => { timer = setTimeout(show, Math.max(0, shownAt + (every ? 800 : HOLD_MS) - performance.now())); };
  const show = () => {
    timer = 0;
    if (every) next = queue.shift();
    if (queue.length) setTimeout(() => { if (!timer) later(); });
    if (!next || label.textContent === next) return;
    label.textContent = next;
    label.classList.remove("fresh");
    void label.offsetWidth; // the fade starts again
    label.classList.add("fresh");
    shownAt = performance.now();
  };
  const say = (text) => {
    if (!every) next = text;
    else if (text !== (queue.at(-1) ?? next)) queue.push(text);
    else return; // told again: the page was only drawn again
    if (!timer) later();
  };
  // reset: at once, for a new run
  say.reset = (text) => { clearTimeout(timer); timer = 0; queue = []; next = label.textContent = text; shownAt = -Infinity; };
  return say;
}

// liveRenderer returns a function that adds the stream-json events of a run
// to the box: the agent's text and the tool calls, collapsed to one line each.
export function liveRenderer(box) {
  const tools = new Map(); // tool_use_id -> <details>
  return function render(ev) {
    switch (ev.type) {
      case "app_start":
        box.append(el("details", {},
          el("summary", {}, "Message received by the agent"),
          el("pre", {}, ev.prompt || "")));
        break;
      case "assistant":
        for (const block of ev.message?.content || []) {
          if (block.type === "text" && block.text.trim()) {
            box.append(el("div", { class: "live-text" }, block.text));
          } else if (block.type === "tool_use") {
            const d = el("details", {},
              el("summary", {}, `${toolName(block.name)} ${hint(block.input)}`),
              el("pre", {}, JSON.stringify(block.input, null, 2)));
            tools.set(block.id, d);
            box.append(d);
          }
        }
        break;
      case "user":
        for (const block of ev.message?.content || []) {
          if (block.type !== "tool_result") continue;
          const d = tools.get(block.tool_use_id);
          if (!d) continue;
          if (block.is_error) d.querySelector("summary").classList.add("err");
          d.append(el("pre", {}, truncate(resultText(block.content), 3000)));
        }
        break;
      case "result":
        if (ev.is_error) {
          box.append(el("div", { class: "err" }, "Error: " + ((ev.errors || []).join("; ") || ev.result || ev.subtype)));
        } else if (ev.total_cost_usd != null) {
          box.append(el("div", { class: "hint" }, `Done, $${ev.total_cost_usd.toFixed(4)}`));
        }
        break;
      case "app_stderr":
        box.append(el("div", { class: "err" }, ev.text));
        break;
    }
  };
}

function toolName(name) {
  return name.replace(/^mcp__team__/, "team: ");
}

// a short hint next to the tool's name: the file, the command, the task title
function hint(input = {}) {
  const h = input.file_path || input.command || input.pattern || input.title || input.task || input.url || "";
  return truncate(String(h).split("\n")[0], 80);
}

function resultText(content) {
  if (typeof content === "string") return content;
  if (Array.isArray(content)) return content.map((c) => c.text ?? JSON.stringify(c)).join("\n");
  return JSON.stringify(content, null, 2);
}

function truncate(s, n) {
  return s.length > n ? s.slice(0, n) + " [...]" : s;
}
