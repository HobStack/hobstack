// assistant-logic.js: the pure rules that route the ⌘K text to the assistant and describe the page it is asked on.
// No DOM; the folding helper comes from text-logic.js. Tested by scripts/jstest/assistant.test.mjs.
import { fold } from "./text-logic.js";

// ASK_WORDS: first words (folded, English + Romanian) that make a longer text an instruction or a question.
export const ASK_WORDS = new Set([
  "how", "where", "why", "what", "which", "can", "could", "should", "install", "add", "change", "set", "show", "open",
  "remove", "delete", "create", "make", "help", "explain",
  "cum", "unde", "de", "ce", "care", "poti", "instaleaza", "adauga", "schimba", "seteaza", "arata", "deschide",
  "sterge", "creeaza", "fa", "ajuta", "explica",
]);

// looksLikeSentence: true when the text ends with "?", or has 4+ words and starts with an ask word.
// Short names ("SelfAWB API tests", "Fix login page") stay a search.
export function looksLikeSentence(text) {
  const t = String(text || "").trim();
  if (!t) return false;
  if (t.endsWith("?")) return true;
  const words = t.split(/\s+/);
  return words.length >= 4 && ASK_WORDS.has(fold(words[0]));
}

const TABS = new Set(["chat", "tasks", "team", "files", "memory", "map", "brainstorm", "stats", "hooks"]);

// pageContext: what the assistant is told about the page (assistant.Page without clientId).
// hash = location.hash; known = the objects the page already has ({project:{id,name}, task:{ref|number}, agent:{name}, item:{name}}).
// Unknown values are "" / 0.
export function pageContext(hash, { project, task, agent, item } = {}) {
  const h = String(hash || "#/");
  const path = h.split("?")[0];
  const query = h.includes("?") ? h.slice(h.indexOf("?") + 1) : "";
  const parts = path.replace(/^#\/?/, "").split("/").filter(Boolean);
  const ctx = {
    route: h, projectId: 0, projectName: "", taskRef: "", agentName: "", itemName: "", section: "",
  };
  const m = /^p\/(\d+)$/.exec(parts.slice(0, 2).join("/"));
  const agentRoute = parts[2] === "agent"; // the old #/p/3/agent/7 links open the Team tab
  const modRoute = parts[2] === "mod"; // a mod's tab: #/p/3/mod/<slug>.<id>
  if (m) {
    ctx.projectId = Number(m[1]);
    ctx.projectName = project?.name || "";
    if (parts[2] === "edit") {
      ctx.section = "settings";
      const tab = /(?:^|&)tab=(\w+)/.exec(query)?.[1];
      if (tab) ctx.section += "/" + tab;
    } else if (agentRoute) {
      ctx.section = "team";
    } else if (modRoute) {
      ctx.section = "mod";
    } else {
      ctx.section = TABS.has(parts[2]) ? parts[2] : "tasks";
    }
    const overlay = /(?:^|&)task=(\d+)/.test(query) || (ctx.section === "tasks" && /^\d+$/.test(parts[3] || ""));
    if (overlay && task) ctx.taskRef = task.ref || (task.number ? "T-" + task.number : "");
    if ((ctx.section === "team" || ctx.section === "chat") && agent) ctx.agentName = agent.name || "";
  } else if (parts[0] === "library") {
    ctx.section = parts[1] === "item" ? "library/item" : "library" + (parts[1] ? "/" + parts[1] : "");
    if (parts[1] === "item" && item) ctx.itemName = item.name || "";
  } else if (parts[0] === "settings") {
    ctx.section = "settings" + (parts[1] ? "/" + parts[1] : "");
  } else if (parts[0] === "mods" || parts[0] === "gallery") {
    ctx.section = "mods";
  } else if (parts[0] === "kai") {
    ctx.section = "kai";
    if (parts[1] === "p" && parts[3] === "tasks") { // a task's window over Kai's page
      ctx.projectId = Number(parts[2]) || 0;
      ctx.projectName = project?.name || "";
      if (task) ctx.taskRef = task.ref || (task.number ? "T-" + task.number : "");
    }
  } else if (parts[0] === "setup" || parts[0] === "new") {
    ctx.section = "new-project";
  } else if (parts[0] === "quick") {
    ctx.section = "small window on the desktop"; // quick.js
  } else if (!parts.length) {
    ctx.section = "projects";
  }
  return ctx;
}

// ROUTE_RE: a markdown link to an app route "[label](#/p/3/hooks)", or a bare route "#/p/3/hooks" (not inside a word or
// a URL; a trailing "." or "," is not part of it).
const ROUTE_RE = /\[([^\]\n]+)\]\((#\/[^\s)]*)\)|(?<![\w/#])(#\/[\w\-./?=&%]*[\w/=])/g;

// splitRoutes: the text of an assistant answer cut into plain text and the app routes it names, so the panel can draw
// each route as an "Open it" link. -> [string | {route, label}] (label = the markdown link's text, "" for a bare route).
export function splitRoutes(text) {
  const s = String(text || "");
  const out = [];
  let last = 0;
  for (const m of s.matchAll(ROUTE_RE)) {
    if (m.index > last) out.push(s.slice(last, m.index));
    out.push(m[1] != null ? { route: m[2], label: m[1] } : { route: m[3], label: "" });
    last = m.index + m[0].length;
  }
  if (last < s.length) out.push(s.slice(last));
  return out;
}

// isRoute: the whole text is one app route ("`#/kai/settings`" in an answer becomes a link).
export function isRoute(text) {
  const parts = splitRoutes(String(text || "").trim());
  return parts.length === 1 && typeof parts[0] === "object" && !parts[0].label;
}

// ---- change cards (phase 2) ----

// BATCH_STATUS: a card's status badge and its tone (a CSS class suffix)
const BATCH_STATUS = {
  proposed: ["Waiting for you", "wait"],
  applied: ["Done", "done"],
  dropped: ["Dropped", "off"],
  undone: ["Undone", "off"],
  failed: ["Failed", "bad"],
};
const IDEA_STATUS = {
  suggest_idea: { proposed: ["Suggestion", "wait"], applied: ["You said yes", "done"], dropped: ["Put aside", "off"] },
  ask_question: { proposed: ["Question", "wait"], applied: ["Answered", "done"], dropped: ["Put aside", "off"] },
};
export function batchStatus(status, tool = "") {
  const [text, tone] = IDEA_STATUS[tool]?.[status] || BATCH_STATUS[status] || [status || "", "off"];
  return { text, tone };
}

export const isSuggestion = (b) => b?.tool === "suggest_idea" || b?.tool === "ask_question";

// openSuggestions: the suggestions and questions that wait for the user, newest first (the work column shows them)
export const openSuggestions = (batches) => [...batches].filter((b) => isSuggestion(b) && b.status === "proposed").sort((a, b) => b.id - a.id);

// chatShows: whether a row is drawn in the chat. Suggestions are in the work column; of what an accepted one changed the
// chat shows only what still needs the user or failed: the rest is under its summary (madeFor).
export function chatShows(m, batch) {
  if (m.role !== "batch") return true;
  if (isSuggestion(batch)) return false;
  return !m.about || batch?.status === "proposed" || batch?.status === "failed";
}

// madeFor: the changes behind a summary: the ones its run made for the suggestion, in order
export function madeFor(m, messages, batches) {
  if (!m.about || m.role !== "assistant") return [];
  return messages.filter((x) => x.role === "batch" && x.about === m.about && x.runId === m.runId).map((x) => batches.get(x.batchId))
    .filter((b) => b && !isSuggestion(b) && (b.status === "applied" || b.status === "undone"));
}

// batchActions: the buttons a card has in its status (Apply / Drop while proposed, Undo once applied);
// noUndo = a change that can't be taken back (a message sent, a decision made)
// tool: a suggestion can also be refused for good; a question is answered instead of applied
export function batchActions(status, noUndo = false, tool = "") {
  if (status === "proposed") return tool === "suggest_idea" ? ["apply", "drop", "never"] : tool === "ask_question" ? ["drop", "never"] : ["apply", "drop"];
  if (status === "applied" && !noUndo) return ["undo"];
  return [];
}

// clipValue: a card value cut at n characters (spaces folded) for the short view; full = the whole text, for "more"
export function clipValue(text, n = 160) {
  const full = String(text ?? "");
  const flat = full.replace(/\s+/g, " ").trim();
  if (flat.length <= n) return { short: flat, cut: false, full };
  return { short: flat.slice(0, n).replace(/\s+\S*$/, "") + "…", cut: true, full };
}
