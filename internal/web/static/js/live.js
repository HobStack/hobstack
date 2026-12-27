import { el } from "./ui.js";
import { toolName, liveTool } from "./live-logic.js";
export { toolName, liveTool };

// liveRenderer returns a function that adds the live events of a run
// to the box: the agent's text and the tool calls, collapsed to one line each.
// Claude Code stream-json and OpenCode --format json are both understood;
// older Claude logs stay readable.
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
            addTool(tools, box, block.id, block.name, block.input);
          }
        }
        break;
      case "user":
        for (const block of ev.message?.content || []) {
          if (block.type !== "tool_result") continue;
          finishTool(tools, block.tool_use_id, block.is_error, resultText(block.content));
        }
        break;
      case "result":
        if (ev.is_error) {
          box.append(el("div", { class: "err" }, "Error: " + ((ev.errors || []).join("; ") || ev.result || ev.subtype)));
        } else if (ev.total_cost_usd != null) {
          box.append(el("div", { class: "hint" }, `Done, $${ev.total_cost_usd.toFixed(4)}`));
        }
        break;
      // OpenCode --format json
      case "text":
        if (ev.part?.text?.trim()) box.append(el("div", { class: "live-text" }, ev.part.text));
        break;
      case "tool_use": {
        const part = ev.part || {};
        const id = part.id || part.callID || "";
        addTool(tools, box, id, part.tool || part.name || "tool", part.state?.input || part.input || {});
        if (part.state?.status === "completed" || part.state?.status === "error") {
          finishTool(tools, id, part.state.status === "error", part.state.output || part.state.error || "");
        }
        break;
      }
      case "step_finish":
        if (ev.part?.cost != null) {
          box.append(el("div", { class: "hint" }, `Step, $${Number(ev.part.cost).toFixed(4)}`));
        }
        break;
      case "error": {
        const msg = ev.error?.data?.message || ev.error?.message || ev.error?.name || ev.error || "error";
        box.append(el("div", { class: "err" }, "Error: " + msg));
        break;
      }
      case "app_stderr":
        box.append(el("div", { class: "err" }, ev.text));
        break;
    }
  };
}

function addTool(tools, box, id, name, input) {
  const d = el("details", {},
    el("summary", {}, `${toolName(name)} ${hint(input)}`),
    el("pre", {}, JSON.stringify(input, null, 2)));
  if (id) tools.set(id, d);
  box.append(d);
}

function finishTool(tools, id, isErr, text) {
  const d = tools.get(id);
  if (!d) return;
  if (isErr) d.querySelector("summary").classList.add("err");
  d.append(el("pre", {}, truncate(String(text || ""), 3000)));
}

// a short hint next to the tool's name: the file, the command, the task title
function hint(input = {}) {
  const h = input.file_path || input.filePath || input.command || input.pattern || input.title || input.task || input.url || "";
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
