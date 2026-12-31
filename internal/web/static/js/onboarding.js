// onboarding.js: the tip card shown the first time each page is opened ("Got it" hides it for good), after the setup of the
// first start (setup-first.js). Settings > Interface "Set up again" resets both.
// The texts live here, next to their page keys (onboarding-logic.js pageKey), so they are easy to edit.
import { el } from "./ui.js";
import { pageKey, parseSeen, withSeen } from "./onboarding-logic.js";

const INTRO_KEY = "hobstack-intro-done"; // "1" once the setup was closed
const SEEN_KEY = "hobstack-tips-seen";   // JSON list of the page keys whose tip was closed

const TIPS = {
  projects: ["Your projects", "Each row is a project with its team. Set up a new one with AI: it reads your folder and proposes the team. The dot shows which projects are working; the amber number, what needs you."],
  new: ["New project", "Pick the folders and write a short brief. You can add agents after, or let AI propose the team from the folder instead."],
  setup: ["Set up with AI", "Say where the project starts: a folder, a git repository or from scratch. An analyst reads the code (read-only) and proposes the project, its context and the team. Change anything before you create it; the assistant, beside it, changes the proposal on request."],
  "project-edit": ["Settings", "The brief and the folders every agent sees, how the team works (autonomy, sessions), linked projects, command rules and what this project takes from the Library. Save sends all the form tabs."],
  "new-agent": ["New agent", "Describe the role and AI drafts the rest. The lead decides what goes to this agent; its tools decide what it may do (write files, run commands, install packages)."],
  tasks: ["The board", "Tasks move from Queued to Done by themselves. Needs you, on the left, is where agents wait for you. Drag a card to move it; click it for the whole story."],
  team: ["The team", "The lead at the top talks to you and splits the work. Drag between agents to change who reports to whom; click an agent for its chat and settings."],
  files: ["Files", "Files you keep for the whole project; every agent can read them. Task deliverables stay on their task, in its Files tab."],
  memory: ["Memory", "Facts and decisions the agents saved, so a new session does not start from zero. Lock an entry to stop agents from changing it."],
  hooks: ["Hooks", "Rules for this project: when something happens (an agent edits a file, a task moves to a column), run a command or tell the agent what to do."],
  map: ["Map", "Diagrams of how the project works, drawn by AI from the code. Click a box with a file to open the code; Refresh when the code has moved on."],
  brainstorm: ["Brainstorm", "Ask a question: each agent answers, then they react to each other while HobStack sums up where they agree and where they differ. Tick the parts you like, decide the disputes, then ask for a verdict that turns into tasks."],
  stats: ["Stats", "What the team spent, how long tasks take, how often work is sent back, and how much of your Claude limit is left."],
  library: ["Library", "Tools, skills and MCP servers you reuse across projects. Turn them on per project in its Settings, or make one a default for all."],
  gallery: ["Mods", "Mods add features to HobStack's own pages. Before a mod is installed you see what it does and what it asks for; install one from the community list, GitHub, a .zip or a folder."],
  "library-item": ["Library item", "Its versions, where it is used and its keys. A published version is fixed; a new one goes to the projects that take the latest."],
  settings: ["Settings", "Pick a section on the left: how the app starts and looks, notifications, the Claude accounts your projects run on, command rules for all projects and updates."],
};

function read(key) { try { return localStorage.getItem(key); } catch { return "1"; } }
function write(key, value) { try { localStorage.setItem(key, value); } catch { /* no storage */ } }

export function introDone() { return read(INTRO_KEY) === "1"; }
function seen() {
  const raw = read(SEEN_KEY);
  return raw === "1" ? null : parseSeen(raw); // null = no storage: everything counts as seen
}

// placeTip: the tip card of the page at hash, at the top of the page in box (the route's container).
// Removes the card of the previous page (a project's sections change without a new box).
export function placeTip(box, hash) {
  if (!box) return;
  for (const old of box.querySelectorAll(".page-tip:not(.work-offer)")) old.remove();
  if (!introDone() || document.querySelector(".first-setup")) return;
  const key = pageKey(hash);
  const list = seen();
  if (!key || !TIPS[key] || !list || list.includes(key)) return;
  // inside the page's own container; the Library list redraws its .page (and the item page is a grid), so there
  // the card goes just before it
  const inside = box.querySelector(".ws-main") || box.querySelector(".page:not(.lib-page), .settings-page");
  const before = inside ? null : box.querySelector(".lib-page, .lib-item");
  if (!inside && !before) return;
  const [title, text] = TIPS[key];
  const card = el("section", { class: "page-tip", role: "note" },
    el("div", { class: "page-tip-text" }, el("strong", {}, title), el("p", {}, text)),
    el("button", { type: "button", class: "btn small", onclick: () => {
      write(SEEN_KEY, JSON.stringify(withSeen(seen() || [], key)));
      card.remove();
    } }, "Got it"));
  if (inside) inside.prepend(card);
  else { card.classList.add("outside"); before.before(card); }
}

// showTip: the tip of the page on screen (after the setup, which kept them away)
export function showTip() { placeTip(document.getElementById("view")?.lastElementChild || null, location.hash); }

export function finishIntro() { write(INTRO_KEY, "1"); }

// resetOnboarding: Settings > App "Set up again"
export function resetOnboarding() {
  try { localStorage.removeItem(INTRO_KEY); localStorage.removeItem(SEEN_KEY); } catch { /* no storage */ }
}
