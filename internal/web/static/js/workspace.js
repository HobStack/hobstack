import { workRequestBox } from "./project-requests.js";
import { choicesNode } from "./reply-choices.js";
import { api, upload } from "./api.js";
import { resetText, switchChoices, usageLine } from "./usage-logic.js";
import { openButtons } from "./open-file.js";
import { openImage, closeImage } from "./image-viewer.js";
import { pathLinker } from "./paths.js";
import { LINK, linkTarget } from "./md-link-logic.js";
import { mcpRequestBox } from "./mcp-requests.js";
import { hookRequestBox } from "./hook-requests.js";
import { modRequestBox } from "./mods-install.js";
import { el, agentAvatar, svg, toast, clock, kindOf, agentBody, field, projectTopbar, contextChip, effortLabel, menuIcon } from "./ui.js";
import { agentEditor, editableKey } from "./agent.js";
import { keepAtEnd } from "./chat-end.js";
import { PAGE, chatPager, watchTop } from "./chat-pages.js";
import { pickAgentAvatar } from "./avatar-picker.js";
import { setChatOpen, viewingChanged } from "./viewing.js";
import { liveNow } from "./live.js";
import { stagesEditor } from "./stages.js";
import { moveStage } from "./stage-order.js";
import { recurringPanel } from "./recurring.js";
import { recurringHistory } from "./recurring-history.js";
import { questionBox } from "./questions.js";
import { stuckAge, stuckBox, refreshStuckAges } from "./stuck.js";
import { accessBox } from "./access.js";
import { agentRequestBox } from "./agent-requests.js";
import { taskModal } from "./task-modal.js";
import { taskActions } from "./task-actions.js";
import { statsView } from "./stats.js";
import { memoryView } from "./memory.js";
import { hooksPane } from "./hooks.js";
import { refreshNeeds } from "./needs.js";
import { mapView } from "./map.js";
import { brainstormView } from "./brainstorm.js";
import { renderMarkdown, userText, collapsible, setAgentNames, agentText } from "./md.js";
import { attachMentions, attachSkills } from "./mentions.js";
import { openCodeExplorer, shortcutLabel, modKey } from "./code-explorer.js";
import { libraryProposalBox, librarySharePrompt } from "./library-cards.js";
import { moveAction, moveTask } from "./board-move.js";
import { heldKey, hookLabel, liveHookText } from "./hooks-logic.js";
import { deletedPanel } from "./deleted.js";
import { taskMatcher } from "./omnibox-logic.js";
import { onPasteFiles, fileThumb, openPicture, pendingFiles, releaseThumb } from "./paste.js";
import { growField } from "./grow-field.js";
import { loadAppearance } from "./theme.js";
import { openStream } from "./sse.js";
import { modsEvent, projectTabLinks, projectTabView, needsSlot, onPlacesChange } from "./mods.js";
import { modRoute, splitTaskParam } from "./mods-logic.js";
import { mountDevbar } from "./devbar.js";
import { mountTerminal } from "./terminal.js";
import { confirmDialog } from "./dialog.js";
import { afterLine, waitingLine, waitingTag } from "./waiting-logic.js";
import { workColumn, openedNeed } from "./kai-work.js";
import { chatNeeds } from "./needs-logic.js";
import { assistantLayout, onWorkLayout } from "./work-layout.js";
import { openTab } from "./project-tabs.js";
import { yourTurn, yoursFirst, inNeeds } from "./your-turn-logic.js";

// long chat messages are shown collapsed: the visible lines (user message / agent code block)
const USER_LINES = 10;
const CODE_LINES = 14;

const SUB_STATUS = {
  queued: "Queued", in_progress: "In progress", review: "Review", blocked: "Blocked", done: "Done",
  archived: "Deleted",
};
const COLUMNS = [
  { title: "Queued", statuses: ["queued"] },
  { title: "In progress", statuses: ["in_progress"] },
  { title: "Review", statuses: ["review", "blocked"] },
  { title: "Done", statuses: ["done"] },
];

const ref = (t) => `T-${t.number}`;

// The Done column initially shows this many cards; "Show N more" brings in all of them.
const DONE_PAGE = 12;

// savedDrawer / saveDrawer: the right panel stays open or closed between pages.
// On narrow screens the panel covers the board, so there we always start with it closed.
function savedDrawer() {
  if (window.innerWidth <= 1100) return false;
  try { return localStorage.getItem("hobstack-drawer") === "1"; } catch { return false; }
}
function saveDrawer(on) {
  try { localStorage.setItem("hobstack-drawer", on ? "1" : "0"); } catch {}
}

// openChatNext: the next view of the project opens on this agent's chat (a link from Kai's page)
let chatNext = null;
// agentChat: the address of an agent's chat: its own page in the assistant layout, else the project (with openChatNext: the panel)
export function agentChat(projectId, agentId) { return assistantLayout() ? `#/p/${projectId}/chat/${agentId}` : `#/p/${projectId}`; }

// what was typed and not sent, per agent: it waits while the user talks to another one, in this project or in another
const drafts = new Map();
export function openChatNext(projectId, agentId) { chatNext = { projectId, agentId }; }

// BRAINSTORM: the Brainstorm tab; kept equal to the server's config.Brainstorm (off there, its routes answer 404).
// Off, #/p/<id>/brainstorm falls back to the first tab.
const BRAINSTORM = true;

// The tabs of the project page; HOME_TAB is the default. "chat" is an agent's chat as a page (the assistant layout: a lead's
// page, beside Kai's); the board layout has the chat in the side panel and does not list it. The mods' tabs come after them (tab "mod", see mods.js).
const ALL_TABS = [
  { id: "chat", label: "Chat" },
  { id: "tasks", label: "Tasks" },
  { id: "files", label: "Files" },
  { id: "memory", label: "Memory" },
  { id: "hooks", label: "Hooks" },
  { id: "map", label: "Map" },
  { id: "brainstorm", label: "Brainstorm" },
  { id: "stats", label: "Stats" },
];
const TABS = ALL_TABS.filter((t) => BRAINSTORM || t.id !== "brainstorm");

const HOME_TAB = "tasks";

// parseWorkspaceRoute: the rest of the hash after #/p/3 -> { tab, agentId, taskId, recurringId, topicId, topicView }.
// #/p/3/brainstorm/4 opens topic 4 in Brainstorm, #/p/3/brainstorm/4/verdict its verdict.
// The old links #/p/3/agent/7 lead to the Team tab, with agent 7 selected.
// #/p/3/chat/7 is the chat with agent 7 as a page.
// #/p/3/tasks/12 opens the modal of task 12 over the board.
// "?task=12" at the end opens it over any other tab (a mod's tab: hs.openTask), and closing it stays there.
export function parseWorkspaceRoute(rest) {
  const over = splitTaskParam(rest);
  const r = parseTabRoute(over.rest);
  if (over.taskId && !r.taskId) { r.taskId = over.taskId; r.overlay = true; }
  return r;
}

function parseTabRoute(rest) {
  const parts = (rest || "").split("/").filter(Boolean);
  // the old addresses (in Romanian) lead to the new tabs
  const legacy = { "task-uri": "tasks", "echipa": "team", "fisiere": "files" };
  if (parts[0] in legacy) parts[0] = legacy[parts[0]];
  // a mod's tab: #/p/3/mod/<slug>.<id>[/rest]
  const mod = parts[0] === "mod" ? modRoute("#/mod/" + parts.slice(1).join("/")) : null;
  if (mod) return { tab: "mod", mod, agentId: null, taskId: null, recurringId: null, topicId: null, memoryId: null, mapKey: null };
  const tab = TABS.some((t) => t.id === parts[0]) ? parts[0] : HOME_TAB;
  const num = /^\d+$/.test(parts[1] || "") ? Number(parts[1]) : null;
  const agentId = tab === "team" || tab === "chat" ? num : null;
  const taskId = tab === "tasks" ? num : null;
  // #/p/3/tasks/recurring/5 opens the Run history of recurring task 5 over the board
  const recurringId = tab === "tasks" && parts[1] === "recurring" && /^\d+$/.test(parts[2] || "") ? Number(parts[2]) : null;
  const topicId = tab === "brainstorm" ? num : null;
  // #/p/3/brainstorm/4/verdict opens the verdict view of topic 4
  const topicView = topicId && parts[2] === "verdict" ? "verdict" : null;
  const memoryId = tab === "memory" ? num : null; // #/p/3/memory/5 opens entry 5
  const mapKey = tab === "map" && parts[1] ? decodeURIComponent(parts[1]) : null; // #/p/3/map/overview opens that diagram
  return { tab, agentId, taskId, recurringId, topicId, topicView, memoryId, mapKey };
}

export async function workspaceView(root, projectId, route) {
  const state = {
    project: await api(`/api/projects/${projectId}`),
    tab: route.tab,
    mod: route.mod || null, // {slug, id, rest} on a mod's tab
    panel: route.tab === "team" ? "details" : "chat", // the right panel: "details" or "chat"
    selected: null,   // the selected agent (chat and details)
    seen: new Set(),  // the ids of the messages shown in the thread
    delivered: new Set(), // messages already seen as delivered (an old answer no longer marks them "queued")
    liveRunId: null,
    liveStream: null,
    pending: [],      // files picked for the next message
    replyTo: null,    // {id, author, text}: the agent message the next message replies to (Reply on a message)
    doneRunId: null,  // the last finished run: activeRunId may stay stale until reload
    // the right panel (chat / details) is open; on Team with an agent in the address it opens by itself
    drawer: route.tab === "team" && !!route.agentId || savedDrawer(),
    doneShown: DONE_PAGE, // how many cards the Done column shows (the rest under "Show N more")
    query: "",            // the board search (title or T-N)
  };
  // the "Open" buttons: created once and moved into the header on every
  // redraw, so the editor selection is not lost
  const info = await api("/api/info").catch(() => ({ editors: [] }));
  const openFolder = el("select", { class: "select-small", "aria-label": "Folder of this project to open" });
  const openFolderLabel = el("span", { class: "menu-label", hidden: true }, "Folder");
  const openBar = buildOpenBar(info.editors || []);
  // the "Open" menu in the top bar: created once, so the open/closed state survives a reload
  const openMenu = el("details", { class: "menu" },
    el("summary", { class: "btn ghost", title: "Open the project folder, an editor or the browser" }, "Open"),
    el("div", { class: "menu-panel" },
      // the code explorer (read-only, inside HobStack); the rest opens outside
      el("button", { type: "button", class: "btn small open-code", title: `Code explorer (${shortcutLabel})`,
        onclick: () => { openMenu.open = false; toggleExplorer(); } },
        "Code explorer", el("kbd", {}, shortcutLabel)),
      openBar));
  // a press outside closes the open menus (Open, the chat panel's agent dropdown)
  const closeMenus = (e) => {
    if (!openMenu.contains(e.target)) openMenu.open = false;
    for (const d of document.querySelectorAll("details.agent-pick[open], details.chat-who[open]")) if (!d.contains(e.target)) d.open = false;
  };
  document.addEventListener("pointerdown", closeMenus);
  let disposed = false; // the view was closed: we no longer open streams and no longer draw
  // the view is closed if cleanup was called or if #view was emptied in the meantime
  const gone = () => disposed || !header.isConnected;
  state.selected = state.project.agents.some((a) => a.id === route.agentId) ? route.agentId : firstRootId();
  if (chatNext?.projectId === Number(projectId) && state.project.agents.some((a) => a.id === chatNext.agentId)) {
    state.selected = chatNext.agentId;
    state.drawer = true;
  }
  chatNext = null;
  if (state.tab === "chat" && !state.selected) state.tab = HOME_TAB; // no agents yet: nobody to talk to
  const inChat = () => state.tab === "chat";
  // the shared field in the top bar (omnibox.js): this project's tasks, and its root lead for "Send to <root>"
  const omniCtx = {
    projectId,
    tasks: () => state.project?.tasks || [],
    root: () => {
      const r = state.project?.agents.find((a) => a.isRoot && !a.detached);
      return r ? { id: r.id, name: r.name } : null;
    },
    onSend: async (agentId, text) => {
      await api(`/api/agents/${agentId}/messages`, { method: "POST", body: { text } });
      // the chat with the lead opens (not toggled closed if it is already open), with the message just sent
      state.panel = "chat";
      setDrawer(true);
      await select(agentId, "chat");
      renderHeader();
    },
    onTask: (id) => { location.hash = `#/p/${projectId}/tasks/${id}`; },
  };
  let editor = null;     // the form in Details
  let editorKey = "";    // editableKey for the data in the form
  let modal = null;      // the open task's modal (address #/p/<id>/tasks/<taskId>)
  const { taskAction, assign, decide, deleteTask, assignable, stageName, waitingOn } = taskActions({
    project: () => state.project, reload: () => reload(), onDeleted: () => { if (boardPanel === "deleted") openDeleted(); },
  });
  let runHistory = null; // the open Run history modal (address #/p/<id>/tasks/recurring/<id>); not "history", it would hide window.history

  const hasFiles = (e) => Array.from(e.dataTransfer?.types || []).includes("Files");
  const dropResets = []; // counter + outline resets, called on any drop/dragend
  // the project title sits in the left column, so the chat starts from
  // the top of the page and fits entirely on screen (including the input field)
  const header = el("div", { class: "ws-head" });
  const tabsNav = el("nav", { class: "top-tabs", "aria-label": "Project sections" });
  // the agents' open questions ("Needs you"): the container is created once
  // and is not removed from the page, so a typed answer is not lost
  // Two sub-containers created once: the questions and the blocked tasks are
  // redrawn separately, so a change in the blocked list does not erase
  // the answer typed to a question.
  const needsTitle = el("h2", { class: "col-head needs-head" });
  const questionsBox = el("div", { class: "needs-questions" });
  const stuckList = el("div", { class: "needs-stuck" });
  const fillList = el("div", { class: "needs-fill" });
  const accessList = el("div", { class: "needs-access" });
  const agentReqList = el("div", { class: "needs-agent-requests" });
  const mcpReqList = el("div", { class: "needs-mcp-requests" });
  let mcpReqKey = null;
  const hookReqList = el("div", { class: "needs-hook-requests" });
  let hookReqKey = null;
  const modReqList = el("div", { class: "needs-mod-requests" });
  let modReqKey = null;     // the ids of the agents' mod requests last drawn
  const workReqList = el("div", { class: "needs-work-requests" });
  const libraryList = el("div", { class: "needs-library" });
  const accountList = el("div", { class: "needs-account" });
  // the task cards that wait on the user (a question on the task, a decision, steps to tick): drawn here instead of in
  // their own column (renderBoard); a click opens the task, where the answer goes
  const needsTasks = el("div", { class: "needs-tasks col-cards" });
  // the mods' blocks at the end (mods.js): they show the column even with nothing else, but do not count
  const modNeeds = needsSlot(() => state.project, () => { if (!gone()) renderNeeds(); });
  const needsBox = el("section", { class: "needs-you", "aria-live": "polite", hidden: true },
    needsTitle, accountList, needsTasks, questionsBox, fillList, stuckList, accessList, agentReqList, mcpReqList, hookReqList, modReqList, workReqList, libraryList, modNeeds.el);
  // the ages of the blocked tasks ("N min") update every minute,
  // without redrawing the boxes
  const agesTimer = setInterval(() => refreshStuckAges(needsBox), 60000);
  let questionsKey = null; // the ids of the questions last drawn in the strip
  let fillKey = null;      // the "To fill in" tasks last drawn
  let stuckKey = null;     // the ids of the blocked tasks last drawn
  let agentReqKey = null;  // the ids of the agent requests last drawn
  let libraryKey = null;   // the ids of the Library proposals last drawn
  let workReqKey = null;   // the ids of the work requests last drawn
  let accountKey = null;   // the account error last drawn
  let accessKey = null;    // id:count of the access requests last drawn
  // in the head of the right panel you pick who you talk to (a dropdown with the agents)
  const strip = el("div", { class: "team-strip" });
  const board = el("div", { class: "board" });
  const count = el("span", { class: "board-count" });
  const boardTools = el("div", { class: "actions" }); // Recurring, Columns
  const pausedNote = el("span", { class: "paused-note", hidden: true });
  const editorSlot = el("div"); // the columns editor, opened on request
  // search by title (or number: T-215 / 215); the field stays the same between redraws, so it does not lose focus
  const taskSearch = el("input", { type: "search", class: "task-search", placeholder: "Search tasks", "aria-label": "Search tasks by title" });
  taskSearch.addEventListener("input", () => { state.query = taskSearch.value; renderBoard(); });
  taskSearch.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && taskSearch.value) { e.stopPropagation(); taskSearch.value = ""; state.query = ""; renderBoard(); }
  });
  // the team on the top bar's first row: the root lead's chip (click = chat)
  const teamBox = el("div", { class: "board-team", role: "group", "aria-label": "Team" });
  const teamActions = el("span", { class: "team-actions" }); // Start / Stop team, on row 2 next to Open
  let teamKey = null; // what was drawn last time (the list stays open between refreshes)
  const subsOpen = new Set(); // the groups expanded on the board (root id); they stay on refresh
  let boardPanel = null; // "stages" | "recurring" | "deleted" | null
  let taskForm = null; // the open New task window: { pick(stageId, agentId), close }
  let dragging = null; // the task being dragged on the board now (null = none)
  let explorer = null; // the open code explorer (Cmd/Ctrl+P), null = closed
  let stageDrag = null; // the id of the own column whose header is being dragged (null = none)
  let dragFrom = null, dragOver = null; // the column the card left from and the one it is over now
  let cardMenu = null; // the open "⋯" menu ({ btn, close }); only one at a time
  let boardStale = false; // a refresh that arrived while dragging / while the menu is open: drawn afterwards
  let recurring = null; // the Recurring panel when open ({ el, update, edit })
  const filesList = el("div", { class: "files-list" });
  const projectPicker = el("input", { type: "file", multiple: true, hidden: true });
  projectPicker.addEventListener("change", () => { uploadProjectFiles(projectPicker.files); projectPicker.value = ""; });
  const filesSection = el("section", { class: "section" },
    el("div", { class: "section-head" },
      el("h2", {}, "Files"),
      el("button", { type: "button", class: "btn small", onclick: () => projectPicker.click() }, "Upload"),
      projectPicker),
    filesList);
  setupDrop(filesSection, uploadProjectFiles);
  const consoleHead = el("div", { class: "console-head" });
  const thread = el("div", { class: "thread", "aria-live": "polite" });
  // the chat stays at its last message; if the user scrolled up to read, new messages no longer bring them down
  const chatEnd = keepAtEnd(thread);
  let pager = null; // the older messages of the open chat (chat-pages.js)
  const checkTop = watchTop(thread, () => pager?.older());
  const input = el("textarea", { rows: 1, "aria-label": "Message" });
  input.value = drafts.get(state.selected) || "";
  const note = el("span", { class: "hint" });
  const chips = el("div", { class: "chips" });
  const replyBar = el("div", { class: "reply-bar", hidden: true }); // "Replying to <agent>" + the excerpt + ×
  const chatPicker = el("input", { type: "file", multiple: true, hidden: true });
  chatPicker.addEventListener("change", () => { addPending(chatPicker.files); chatPicker.value = ""; });
  const clip = el("button", {
    type: "button", class: "clip", "aria-label": "Attach files", title: "Attach files",
    onclick: () => chatPicker.click(),
  }, "\u{1F4CE}");
  let sending = false; // sending in progress: blocks a double submit
  const sendBtn = el("button", { type: "submit", class: "btn primary" }, "Send");
  const composer = el("form", { onsubmit: send }, clip, chatPicker, input, sendBtn);
  onPasteFiles(input, addPending);
  const grow = growField(input); // after sending it returns to one row
  input.addEventListener("input", () => { drafts.set(state.selected, input.value); });
  input.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && state.replyTo) { // Esc drops the reply first (the text stays)
      e.preventDefault();
      e.stopPropagation();
      clearReply();
      return;
    }
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      composer.requestSubmit();
    }
  });

  // the right panel: on Team it has two tabs (Details | Chat), otherwise only chat
  const panelTabs = el("div", { class: "panel-tabs", role: "tablist" });
  const detailsBox = el("div", { class: "details" });
  const chatShare = el("div", { class: "chat-share", hidden: true }); // the selected agent's Library proposals
  let chatShareKey = null;
  const threadHint = el("div", { class: "thread-hint" });
  // paths in the chat become links (code files: the explorer at the line, the rest Show in Finder); the server's answers are remembered per chat
  const paths = pathLinker(projectId, () => state.selected, (ref) => toggleExplorer(ref));
  const quick = el("div", { class: "quick-actions" }); // Open T-<nr>, while the agent has a task
  const chatAsks = el("div", { class: "chat-asks", hidden: true }); // on the chat page: what the agent asks, the last thing in the conversation, answered there
  thread.append(chatAsks);
  const askNodes = new Map(); // key -> its box, kept while the item is open, so a half-typed answer stays
  const writeBox = el("div", { class: "composer" }, replyBar, chips, composer, quick, note);
  const watchOnly = el("div", { class: "chat-watch", hidden: true }); // instead of the field, for an agent that is not a root lead
  const chatBox = el("div", { class: "chat" }, threadHint, thread, chatShare, watchOnly, writeBox);
  // @ in a message: the project's code files (paths relative to the selected agent's folder)
  attachMentions(input, chatBox.querySelector(".composer"), async (q) => {
    const agent = state.selected ? `&agent=${state.selected}` : "";
    const res = await api(`/api/projects/${projectId}/code-files?q=${encodeURIComponent(q)}${agent}`);
    return res.files;
  });
  // "/" at the start of the message: the skills enabled in the project (kept 30 s, so the list appears immediately)
  let skillsCache = null;
  attachSkills(input, chatBox.querySelector(".composer"), async () => {
    if (!skillsCache || Date.now() - skillsCache.at > 30000) {
      skillsCache = { at: Date.now(), list: await api(`/api/projects/${projectId}/skills`) };
    }
    return skillsCache.list;
  });
  const drawerClose = el("button", {
    type: "button", class: "drawer-close", "aria-label": "Close panel", title: "Close",
    onclick: () => setDrawer(false),
  }, "×");
  const consoleBox = el("aside", { class: "console", "aria-label": "Agent panel" },
    el("div", { class: "drawer-top" }, strip, drawerClose),
    consoleHead, panelTabs, detailsBox, chatBox);
  setupDrop(chatBox, (files) => { if (canTalk(selectedAgent())) addPending(files); });

  // the chat page (#/p/<id>/chat/<agent>): Kai's page for an agent. The panel's own head, list of agents and chat move here
  // while it is open (placeChat); on the right, the project's work.
  // no bar above it: a small button in the middle, the agent's picture and name; the rest of the head is its menu
  const leadName = el("summary", { class: "chat-who-btn", title: "New chat, context, team" });
  const leadMenu = el("div", { class: "menu-panel chat-who-panel" });
  const leadWho = el("details", { class: "chat-who" }, leadName, leadMenu);
  leadWho.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || !leadWho.open) return;
    e.stopPropagation();
    leadWho.open = false;
    leadName.focus();
  });
  const leadHead = el("header", { class: "kai-head lead-head" }, leadWho);
  const leadChat = el("section", { class: "kai-chat lead-chat" }, leadHead);
  const leadPage = el("div", { class: "kai-page lead-page", "data-tab": "chat" });
  const leadTabs = el("div", { class: "kai-tabs", role: "group", "aria-label": "Chat or work" }, [["chat", "Chat"], ["work", "Work"]].map(([key, label]) =>
    el("button", { type: "button", "aria-pressed": String(key === "chat"), onclick: (e) => {
      leadPage.dataset.tab = key;
      for (const b of leadTabs.children) b.setAttribute("aria-pressed", String(b === e.currentTarget));
    } }, label)));
  leadPage.append(leadTabs, leadChat);
  let workCol = null; // the project's work (kai-work.js), only while the chat page is open
  function placeChat() {
    if (inChat() === (chatBox.parentNode === leadChat)) return;
    if (inChat()) {
      workCol = workColumn({ projectId: Number(projectId) });
      leadMenu.append(consoleHead, strip);
      leadChat.append(chatBox);
      leadPage.append(workCol.el);
      writeBox.before(workCol.bar);
    } else {
      workCol?.destroy();
      workCol?.el.remove();
      workCol?.bar.remove();
      workCol = null;
      consoleBox.querySelector(".drawer-top").prepend(strip);
      panelTabs.before(consoleHead);
      consoleBox.append(chatBox);
    }
    leadWho.open = false;
    if (selectedAgent()) { renderStrip(); renderConsoleHead(); } // they look different in the two places
    applyDrawer();
    grow();
    scrollDown(true); // moving the thread lost its scroll
  }

  // the Stats tab: the data loads only on entering the tab (no auto-refresh)
  const stats = statsView(projectId, {
    agentKind: (id) => kindOf(state.project.agents.find((a) => a.id === id)),
    agentRole: (id) => state.project.agents.find((a) => a.id === id)?.role || "",
  });
  // the Brainstorm tab: the topic list loads from the start (badge: the topics waiting on the user)
  let bsBadge = 0;
  const brainstorm = BRAINSTORM ? brainstormView(projectId, {
    agents: () => state.project.agents,
    onBadge: (n) => { if (n !== bsBadge) { bsBadge = n; renderTabs(); } },
    newTask: (draft) => openTaskForm(draft), // "Make a task from the selection"
  }) : { el: el("div", { hidden: true }), open() {}, refresh() {}, destroy() {} }; // off: no requests, no badge
  // the Memory tab: loads on first entry, then on "memory" events
  const memory = memoryView(projectId, { lead: () => state.project?.agents.find((a) => a.isRoot && !a.detached) || null, onCode: (start) => toggleExplorer(start) });
  // the Map tab: the project map's diagrams; a node with a file opens the code explorer (toggleExplorer is hoisted)
  const map = mapView(projectId, { onCode: (start) => toggleExplorer(start) });
  // the Hooks tab: the project's hook rules; built (and loaded) on first entry, then re-read on "hooks" events
  let hooks = null;
  const hooksBody = el("div", { class: "tab-body hooks-body" });
  const enterHooks = () => {
    if (hooks) return;
    hooks = hooksPane(projectId, () => state.project.stages || [], () => state.project.agents || [], () => state.project.folders || []);
    hooksBody.append(hooks);
  };
  // a mod's project tab (mods.js): drawn while it is the open tab
  const modTab = projectTabView(projectId, () => state.project);
  const bodies = {
    "chat": leadPage,
    "tasks": el("section", { class: "tab-body tasks-body" },
      el("div", { class: "board-toolbar" }, taskSearch, pausedNote, el("span", { class: "grow" }), boardTools, count),
      editorSlot,
      el("div", { class: "board-row" }, needsBox, board)),
    "files": el("div", { class: "tab-body files-body" }, filesSection),
    "memory": memory.el,
    "hooks": hooksBody,
    "map": map.el,
    "brainstorm": brainstorm.el,
    "stats": stats.el,
    "mod": modTab.el,
  };
  // the git and Docker status bar (devbar.js): at the bottom of every section; a file opens in the code explorer
  const terminal = mountTerminal({ projectId, folders: () => state.project?.folders || [] });
  const devbar = mountDevbar({ projectId, tail: terminal.button, getProject: () => state.project, prefillChat: (id, text) => prefillChat(id, text),
    openFile: (folder, path) => toggleExplorer({ folder, path }) });
  const ws = el("div", { class: "ws" },
    header,
    el("div", { class: "ws-body" },
      el("div", { class: "ws-main" }, Object.values(bodies)),
      consoleBox),
    el("div", { class: "ws-dock" }, terminal.panel, devbar.el));
  root.append(ws);

  setChatOpen(() => (chatBox.isConnected && !chatBox.hidden && (inChat() || state.drawer) ? state.selected : 0));

  // setDrawer: opens / closes the right panel (chat and details)
  // On the chat page there is no panel: the chat is the page.
  function setDrawer(on) {
    if (inChat()) return;
    state.drawer = on;
    saveDrawer(on);
    applyDrawer();
    if (on && !chatBox.hidden) { grow(); scrollDown(true); }
  }
  function applyDrawer() {
    const on = state.drawer && !inChat();
    ws.classList.toggle("drawer-open", on);
    consoleBox.hidden = !on;
    viewingChanged();
  }
  // openAgent: the agent in the panel, on Chat or Details (top bar, avatars)
  async function openAgent(id, panel) {
    if (!inChat() && state.drawer && id === state.selected && state.panel === panel) { setDrawer(false); return; }
    state.panel = panel;
    setDrawer(true);
    await select(id, panel);
    renderHeader();
  }

  // toggleExplorer: opens / closes the code explorer (Cmd/Ctrl+P, the Code button);
  // start = { project?, folder, path, line, to } opens the file directly (click on a path in the chat);
  // project = a linked project: that project's explorer, with the agents from here for Ask
  let explorerPid = projectId;
  async function toggleExplorer(start) {
    const pid = start?.project || projectId;
    if (explorer && (!start || explorerPid === pid)) { if (start) explorer.goTo(start); else explorer.close(); return; }
    explorer?.close();
    let project = state.project;
    if (pid !== projectId) {
      try { project = { ...(await api(`/api/projects/${pid}`)), agents: state.project.agents }; }
      catch (err) { toast(err.message); return; }
      if (explorer) return; // opened in the meantime
    }
    const rootId = state.project.agents.find((a) => a.isRoot && !a.detached)?.id ?? firstRootId();
    explorerPid = pid;
    explorer = openCodeExplorer({
      projectId: pid, project,
      // the lead in the panel, otherwise the root
      defaultAgentId: (state.drawer || inChat()) && canTalk(selectedAgent()) ? state.selected : rootId,
      onAsk: prefillChat,
      onClose: () => { explorer = null; },
      start,
    });
  }

  // prefillChat: the open agent's chat, with text at the start of the field (the typed text stays after it)
  async function prefillChat(agentId, text) {
    agentId = leadOf(agentId);
    if (!((state.drawer || inChat()) && state.selected === agentId && state.panel === "chat")) await openAgent(agentId, "chat");
    input.value = text + input.value.replace(/^\s+/, "");
    input.setSelectionRange(text.length, text.length);
    input.dispatchEvent(new Event("input", { bubbles: true })); // the field's height, the draft
    input.focus();
  }

  // Cmd/Ctrl+P on the project pages: the code explorer instead of the print dialog
  const onShortcut = (e) => {
    if (modKey(e) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "p") {
      e.preventDefault();
      toggleExplorer();
    }
  };
  document.addEventListener("keydown", onShortcut);

  // ---------- drawing ----------
  function renderAll() {
    setAgentNames(state.project.agents.map((a) => a.name)); // bold agent names in every text on the page
    renderHeader();
    terminal.refresh();
    applyDrawer();
    renderTabs();
    renderStrip();
    renderBoard();
    renderConsoleHead();
    renderChatShare();
    renderChatAsks();
    renderNeeds();
    renderDetails();
  }

  // ---------- questions for the user ----------
  // openQuestionOf: the agent's first open question (they are in order of arrival)
  function openQuestionOf(agentId) {
    return (state.project.questions || []).find((q) => q.agentId === agentId) || null;
  }

  // questionNode: the box of a question, with the agent's name and the task (T-<nr>) if it has one
  function questionNode(q) {
    const p = state.project;
    const agent = p.agents.find((a) => a.id === q.agentId);
    const task = q.taskId ? p.tasks.find((t) => t.id === q.taskId) : null;
    return questionBox(q, {
      agentName: agent ? agent.name : "Agent",
      avatar: agent ? agentAvatar(agent, 20) : null,
      taskRef: task ? ref(task) : null,
      onDone: reload,
    });
  }

  // stuckNode: the box of a blocked task (nobody is moving it)
  function stuckNode(s) {
    return stuckBox(s, {
      agent: state.project.agents.find((a) => a.id === s.agentId),
      projectId,
      onDone: reload,
      onOpen: openDetails,
    });
  }

  // agentReqNode: the box of an add_agent request (a lead wants a new agent)
  function agentReqNode(r) {
    return agentRequestBox(r, {
      lead: state.project.agents.find((a) => a.id === r.leadId),
      onDone: reload,
    });
  }

  // accountNode: the project's Claude account failed authentication; the project is paused
  function accountNode(p) {
    return el("div", { class: "question access" },
      el("div", { class: "question-head" },
        el("span", { class: "label" }, "CLAUDE ACCOUNT"),
        el("strong", {}, `Claude account ${p.accountName} failed`)),
      el("p", { class: "question-text" }, el("code", {}, p.accountError)),
      el("p", { class: "question-text hint" }, p.paused
        ? "The project is paused. Replace the token or check the account in Settings, then Start team."
        : "Agents can't run on this account until you replace the token or check it again in Settings."),
      el("div", { class: "actions" }, el("a", { class: "btn small primary", href: "#/settings/accounts" }, "Open Settings")));
  }

  // limitNode: the project's Claude account hit its usage limit and the team is paused until it resets. One click
  // moves the project to another account; it goes back to its own by itself at the reset (team/account_limit.go).
  function limitNode(p) {
    const u = p.usage;
    const when = resetText(u.until);
    const choices = switchChoices(u);
    const back = u.home?.name || u.accountName;
    return el("div", { class: "question access usage-limit" },
      el("div", { class: "question-head" },
        el("span", { class: "label" }, "USAGE LIMIT"),
        el("strong", {}, `Claude usage limit on ${u.accountName}`)),
      el("p", { class: "question-text" }, when
        ? `It resets ${when}. The team starts again by itself then.`
        : "The team starts again by itself when it resets."),
      choices.length
        ? el("div", { class: "actions" }, choices.map((c, i) => el("button", {
          type: "button", class: "btn small" + (i === 0 && !c.used ? " primary" : ""), disabled: c.used,
          title: c.used ? `${c.name} is used up too; it resets ${resetText(c.until)}` : "",
          onclick: () => switchAccount(c),
        }, c.used ? `${c.name} · used up` : `Switch to ${c.name}`)))
        : el("div", { class: "actions" }, el("a", { class: "btn small", href: "#/settings/accounts" }, "Add a Claude account")),
      choices.length ? el("p", { class: "question-text hint" },
        `The team goes on at once on the other account and comes back to ${back} by itself when it resets. Agents start new Claude sessions on each switch.`) : null);
  }

  // switchAccount: move the project to another Claude account (Needs you, the board's line); the switch waits for
  // the runs still working on the old account
  async function switchAccount(c) {
    try {
      const r = await api(`/api/projects/${projectId}/switch-account`, { method: "POST", body: { accountId: c.id } });
      toast(r?.later ? `Switches to ${c.name} once the running agents finish.` : `Switched to ${c.name}.`);
      await reload();
    } catch (err) {
      toast(err.message);
    }
  }

  // accessNode: the box of an access request (a tool denied to an agent)
  function accessNode(r) {
    return accessBox(r, {
      agent: state.project.agents.find((a) => a.id === r.agentId),
      projectId,
      onDone: reload,
      onOpen: openDetails,
    });
  }

  // needBox: the box of a thing that waits on the user, on the board and at the end of the chat (kinds: needs-logic.js chatNeeds)
  const agentOf = (id) => state.project.agents.find((a) => a.id === id);
  const needBox = {
    account: accountNode, limit: limitNode, question: questionNode, access: accessNode, agent: agentReqNode,
    mcp: (r) => mcpRequestBox(r, { agent: agentOf(r.agentId), onDone: reload }),
    hook: (r) => hookRequestBox(r, { agent: agentOf(r.agentId), stages: state.project.stages || [], folders: state.project.folders || [], onDone: reload }),
    mod: (r) => modRequestBox(r, { agent: agentOf(r.agentId), onDone: reload }),
    work: (r) => workRequestBox(r, { onDone: reload }),
    library: (p) => libraryProposalBox(p, { onDone: reload }),
  };

  // renderChatAsks: on the chat page, all that waits on the user and belongs to no task, after the last message (on the
  // board it is in Needs you). Only the boxes that come or go change, so a typed answer is not lost.
  function renderChatAsks() {
    if (!inChat()) return;
    const open = chatNeeds(state.project, state.selected);
    workCol?.skipInBar(open.map((x) => `${projectId}/${x.need}`)); // they are right here
    const keys = new Set(open.map((x) => x.key));
    for (const key of [...askNodes.keys()]) if (!keys.has(key)) askNodes.delete(key);
    const nodes = open.map((x) => {
      if (!askNodes.has(x.key)) {
        const box = needBox[x.kind](x.item);
        box.dataset.need = `${projectId}/${x.need}`;
        askNodes.set(x.key, box);
      }
      const node = askNodes.get(x.key); // kept with what is typed in it; only the agent's avatar may have changed
      const a = agentOf(x.item.agentId);
      if (a && (x.kind === "question" || x.kind === "access")) node.querySelector(".avatar")?.replaceWith(agentAvatar(a, 20));
      return node;
    });
    if (nodes.length === chatAsks.children.length && nodes.every((n, i) => n === chatAsks.children[i])) return;
    for (const n of [...chatAsks.children]) if (!nodes.includes(n)) n.remove();
    nodes.forEach((n, i) => { if (chatAsks.children[i] !== n) chatAsks.insertBefore(n, chatAsks.children[i] || null); });
    chatAsks.hidden = !nodes.length;
    scrollDown();
    showNeed();
  }

  // showNeed: brings the box of the row of Needs you just pressed (kai-work.js openedNeed) into view; false = it is not here
  function showNeed() {
    const box = openedNeed.key && [...chatAsks.children].find((n) => n.dataset.need === openedNeed.key);
    if (!box) return false;
    openedNeed.key = "";
    leadTabs.firstElementChild.click(); // a narrow window shows the chat or the work
    box.scrollIntoView({ block: "nearest" });
    box.classList.remove("need-here");
    void box.offsetWidth; // the mark starts again
    box.classList.add("need-here");
    return true;
  }
  // pressed in the work column of this very chat: nothing to open
  leadPage.addEventListener("click", (e) => { if (e.target.closest("a.kai-need") && showNeed()) e.preventDefault(); });

  // openDetails: "Open <agent>" from Needs you stays on the current page and opens the agent's panel on Details
  // (Cmd/Ctrl/Shift/middle click go to the link, in a new tab)
  function openDetails(href, e) {
    if (e && (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0)) return;
    const id = Number(href.split("/").pop());
    if (!state.project.agents.some((a) => a.id === id)) return; // agent gone: the link leads to Team
    e?.preventDefault();
    if (inChat()) { location.hash = `#/p/${projectId}/edit?tab=team&agent=${id}`; return; } // no panel there
    state.panel = "details";
    setDrawer(true);
    select(id, "details").then(renderHeader);
  }

  // fillNode: "To fill in" card: a finished task that still has items left for the user
  function fillNode(f) {
    const agent = state.project.agents.find((a) => a.id === f.agentId);
    return el("div", { class: "question fill-in" },
      el("div", { class: "question-head" }, el("strong", {}, `To fill in \u00b7 ${f.open}`)),
      el("p", { class: "question-text fill-title" }, agentText(f.title)),
      f.first ? el("p", { class: "question-text hint" }, f.first) : null,
      el("div", { class: "actions" },
        el("span", { class: "task-id" }, `T-${f.number}`), agent ? el("span", { class: "hint" }, agent.name) : null,
        el("span", { class: "grow" }),
        el("a", { class: "btn small primary", href: `#/p/${projectId}/tasks/${f.taskId}` }, "Fill in")));
  }

  // fillAllBar: "N to fill in · Mark all done" above the "To fill in" cards (ticks everything at once)
  function fillAllBar(fills) {
    const items = fills.reduce((n, f) => n + f.open, 0);
    const btn = el("button", { class: "btn small", type: "button" }, "Mark all done");
    btn.onclick = async () => {
      if (!(await confirmDialog(`Mark all ${items} open item${items === 1 ? "" : "s"} on ${fills.length} tasks as done?`, { ok: "Mark all done" }))) return;
      btn.disabled = true;
      try {
        const r = await api(`/api/projects/${projectId}/fill-ins/done`, { method: "POST" });
        toast(`Marked ${r.ticked} item${r.ticked === 1 ? "" : "s"} as done`, "ok");
        reload();
      } catch (e) { toast(e.message, "error"); btn.disabled = false; }
    };
    return el("div", { class: "fill-all" },
      el("span", { class: "hint" }, `${fills.length} tasks to fill in`), el("span", { class: "grow" }), btn);
  }

  // renderNeeds: the "Needs you" strip. The title and visibility are updated
  // always; the questions and blocked tasks are each redrawn only when
  // their set changes: frequent reloads (SSE) would erase the answer you are typing.
  let lastNeedsTotal = null; // the Needs you count last drawn (null before the first draw)
  // turnOf: what a task waits for from the user (your-turn-logic.js), with who a Review waits on
  function turnOf(t, byId) {
    const who = byId.get(t.assigneeId);
    return yourTurn(t, state.project, t.status === "review" ? stageName(t, who, byId) : null);
  }

  // movedToNeeds: the ids of the open tasks whose card sits in Needs you (inNeeds), whatever the board's filter
  function movedToNeeds() {
    const byId = new Map(state.project.agents.map((a) => [a.id, a]));
    return new Set(state.project.tasks.filter((t) => t.status !== "done" && t.status !== "archived" && inNeeds(turnOf(t, byId))).map((t) => t.id));
  }

  function renderNeeds() {
    const moved = movedToNeeds();
    // a question on a task that moved is answered in the task window; the card shows only the chat questions
    const questions = (state.project.questions || []).filter((q) => !q.taskId || !moved.has(q.taskId));
    const stuck = state.project.stuck || [];
    const access = state.project.access || [];
    const agentReqs = state.project.agentRequests || [];
    const workReqs = state.project.workRequests || [];
    const allFills = state.project.fillIns || [];
    const fills = allFills.filter((f) => !moved.has(f.taskId)); // the moved ones are ticked in the task window
    const proposals = state.project.libraryProposals || [];
    const mcpReqs = state.project.mcpRequests || [];
    const modReqs = state.project.modRequests || [];
    const hookReqs = state.project.hookRequests || [];
    const total = moved.size + modReqs.length + hookReqs.length + mcpReqs.length + proposals.length + questions.length + fills.length + stuck.length + access.length + agentReqs.length + workReqs.length + (state.project.accountError ? 1 : 0) + (state.project.usage?.waiting ? 1 : 0);
    needsTitle.replaceChildren(el("span", {}, "Needs you"), el("span", { class: "col-count" }, total));
    // the tabs and the work columns read the same lists: re-read it now, not at its next 15 s tick
    if (lastNeedsTotal !== null && total !== lastNeedsTotal) refreshNeeds();
    lastNeedsTotal = total;
    needsBox.hidden = !total && !modNeeds.has();
    const qKey = questions.map((q) => q.id).join(",");
    if (qKey !== questionsKey) {
      questionsKey = qKey;
      questionsBox.replaceChildren(...questions.map(questionNode)); // native replaceChildren does not flatten arrays
    }
    // "N tasks to fill in · Mark all done" still counts every task with steps left, moved ones included
    const fKey = allFills.map((f) => f.taskId + ":" + f.open).join(",") + "|" + fills.map((f) => f.taskId).join(",");
    if (fKey !== fillKey) {
      fillKey = fKey;
      fillList.replaceChildren(allFills.length > 1 ? fillAllBar(allFills) : "", ...fills.map(fillNode));
    }
    const sKey = stuck.map((s) => s.taskId).join(",");
    if (sKey !== stuckKey) {
      stuckKey = sKey;
      stuckList.replaceChildren(...stuck.map(stuckNode));
    }
    const aKey = access.map((r) => `${r.id}:${r.count}`).join(",");
    if (aKey !== accessKey) {
      accessKey = aKey;
      accessList.replaceChildren(...access.map(accessNode));
    }
    const rKey = agentReqs.map((r) => r.id).join(",");
    if (rKey !== agentReqKey) {
      agentReqKey = rKey;
      agentReqList.replaceChildren(...agentReqs.map(agentReqNode));
    }
    const mKey = mcpReqs.map((r) => r.id).join(",");
    if (mKey !== mcpReqKey) {
      mcpReqKey = mKey;
      mcpReqList.replaceChildren(...mcpReqs.map(needBox.mcp));
    }
    const hKey = hookReqs.map((r) => r.id).join(",");
    if (hKey !== hookReqKey) {
      hookReqKey = hKey;
      hookReqList.replaceChildren(...hookReqs.map(needBox.hook));
    }
    const dKey = modReqs.map((r) => `${r.id}:${r.version}`).join(",");
    if (dKey !== modReqKey) {
      modReqKey = dKey;
      modReqList.replaceChildren(...modReqs.map(needBox.mod));
    }
    const wKey = workReqs.map((r) => r.id).join(",");
    if (wKey !== workReqKey) {
      workReqKey = wKey;
      workReqList.replaceChildren(...workReqs.map(needBox.work));
    }
    const lKey = proposals.map((p) => p.id).join(",");
    if (lKey !== libraryKey) {
      libraryKey = lKey;
      libraryList.replaceChildren(...proposals.map(needBox.library));
    }
    const u = state.project.usage;
    const acKey = (state.project.accountError ? `${state.project.accountName}:${state.project.accountError}` : "")
      + (u?.waiting ? `|limit:${JSON.stringify(u)}` : "");
    if (acKey !== accountKey) {
      accountKey = acKey;
      accountList.replaceChildren(...(state.project.accountError ? [accountNode(state.project)] : []), ...(u?.waiting ? [limitNode(state.project)] : []));
    }
  }

  // renderChatShare: the selected agent's open Library proposals (the "Share to ... library?" card);
  // redrawn only when the set changes (the agent or the proposals)
  function renderChatShare() {
    // the lead's own page has them above the field already (chatNeeds)
    const mine = state.selected && !inChat() ? (state.project.libraryProposals || []).filter((p) => p.madeByAgentId === state.selected) : [];
    const key = state.selected + ":" + mine.map((p) => `${p.id}/${p.update?.id || ""}`).join(",");
    if (key === chatShareKey) return;
    chatShareKey = key;
    chatShare.hidden = !mine.length;
    chatShare.replaceChildren(...mine.map((p) => librarySharePrompt(p, { onDone: reload })));
    if (mine.length) scrollDown();
  }

  // renderTabs: the active tab of the page and of the right panel
  function renderTabs() {
    ws.dataset.tab = state.tab;
    tabsNav.replaceChildren(
      ...TABS.filter((t) => t.id !== "chat" || (assistantLayout() && state.selected) || inChat()).map((t) => el("a", {
      class: "tab", href: `#/p/${projectId}/${t.id}` + (t.id === "chat" ? `/${state.selected}` : ""),
      "aria-current": t.id === state.tab ? "page" : null,
    }, t.label, t.id === "brainstorm" && bsBadge
      ? el("span", { class: "tab-badge", title: `${bsBadge} ${bsBadge === 1 ? "topic waits" : "topics wait"} on you` }, bsBadge) : null)),
      ...projectTabLinks(projectId, state.project, state.tab === "mod" ? `${state.mod.slug}.${state.mod.id}` : null));
    for (const [id, body] of Object.entries(bodies)) body.hidden = id !== state.tab;
    placeChat();
    // Done fits the window only while the board is on screen: refit when you come back to Tasks
    if (state.tab === "tasks" && fitTab !== "tasks" && state.project) refitDone();
    fitTab = state.tab;
    const panel = state.panel;
    panelTabs.replaceChildren(...[["details", "Details"], ["chat", canTalk(selectedAgent()) ? "Chat" : "Activity"]].map(([id, label]) =>
      el("button", {
        type: "button", role: "tab", class: "panel-tab", "aria-selected": String(panel === id),
        onclick: () => { state.panel = id; renderTabs(); if (id === "chat") scrollDown(true); },
      }, label)));
    consoleBox.classList.toggle("on-details", panel === "details"); // the thread hint is only for chat
    detailsBox.hidden = panel !== "details";
    chatBox.hidden = panel !== "chat" && !inChat();
    if (!chatBox.hidden) grow();
  }

  // renderStrip: the agent the panel shows, as a dropdown (the agents are not listed side by side)
  function renderStrip() {
    const a = selectedAgent();
    const marks = (x) => [
      openQuestionOf(x.id) ? el("span", { class: "ask-mark", title: "Waiting for your answer" }, "?") : null,
      (x.status || "").toLowerCase() === "working" ? el("span", { class: "dot working", title: "Working" }) : null];
    const leads = state.project.agents.filter(canTalk); // who the user talks to; an agent opened to be watched is not in the list
    const rows = [
      leads.length > 1 || a && !canTalk(a) ? el("span", { class: "menu-label" }, leads.length > 1 ? "Leads" : "Lead") : null,
      (leads.length > 1 || a && !canTalk(a) ? leads : []).map((x) => el("button", {
        type: "button", class: "filter-item" + (x.id === state.selected ? " selected" : ""),
        "aria-pressed": String(x.id === state.selected), title: x.role || x.name,
        onclick: () => { for (const d of [strip.querySelector("details"), leadWho]) if (d) d.open = false; select(x.id); },
      }, agentAvatar(x, 22),
        el("span", { class: "grow agent-pick-row" }, el("span", {}, x.name), x.role ? el("span", { class: "agent-pick-role" }, x.role) : null),
        ...marks(x))),
      el("a", { class: "filter-item agent-pick-manage", href: `#/p/${projectId}/edit?tab=team` }, "Manage team…")];
    if (inChat()) { // inside the name's menu: the list itself
      const at = strip.firstElementChild?.scrollTop || 0;
      strip.replaceChildren(el("div", { class: "filter-panel agent-pick-panel" }, rows));
      strip.firstElementChild.scrollTop = at;
      return;
    }
    const wasOpen = !!strip.querySelector("details[open]");
    const pick = el("details", { class: "menu agent-pick" },
      el("summary", { class: "agent-pick-btn", title: "Choose who you talk to", "aria-label": "Choose the agent" },
        a ? agentAvatar(a, 22) : null,
        el("span", { class: "agent-pick-name" }, a ? a.name : "Choose an agent"),
        ...(a ? marks(a) : []),
        el("span", { class: "agent-pick-caret", "aria-hidden": "true" }, "▾")),
      el("div", { class: "menu-panel filter-panel agent-pick-panel" }, rows));
    strip.replaceChildren(pick);
    if (wasOpen) pick.open = true;
  }

  // renderDetails: the selected agent's form. We do not rebuild a form
  // modified by the user; an unmodified one is rebuilt if the data changed.
  function renderDetails(force) {
    const a = selectedAgent();
    if (!a) {
      editor?.destroy();
      editor = null;
      editorKey = "";
      detailsBox.replaceChildren(el("p", { class: "empty" }, "Pick an agent above. Add or link agents in Settings \u2192 Team."));
      return null;
    }
    const key = a.id + ":" + editableKey(a, state.project.agents);
    if (!force && editor && editorKey.startsWith(a.id + ":") && (editor.isDirty() || key === editorKey)) return editor;
    editor?.destroy();
    editorKey = key;
    editor = agentEditor({
      projectId, project: state.project, info, agent: a,
      onSaved: () => reload(),
      onDeleted: async () => { state.selected = null; editor = null; await reload(); },
    });
    detailsBox.replaceChildren(editor.el);
    return editor;
  }

  // leaveEditor: true if we can switch the agent in the form (without unsaved
  // changes or the user confirmed giving them up). Synchronous true when nothing is unsaved,
  // otherwise a promise of the user's answer.
  function leaveEditor() {
    if (!editor || !editor.isDirty()) return true;
    return confirmDialog("You have unsaved changes to " + (selectedAgent()?.name || "agent") + ". Discard them?",
      { title: "Discard your changes?", ok: "Discard", danger: true }).then((yes) => {
      if (!yes) return false;
      editor?.destroy();
      editor = null;
      return true;
    });
  }

  // syncHash: on Team, the address contains the selected agent (refresh keeps it).
  // replaceState does not trigger hashchange, so it does not go through the router.
  // On the chat page it contains the agent talked to, and the project's tab follows it (project-tabs.js).
  function syncHash() {
    if (inChat() && state.selected) {
      // the user may have left while this page was loading: the address is another page's now
      if (gone() || !new RegExp(`^#/p/${projectId}/chat(/|\\?|$)`).test(location.hash)) return;
      const { rest, taskId } = splitTaskParam(location.hash);
      const at = `#/p/${projectId}/chat/${state.selected}`;
      if (rest !== at) history.replaceState(null, "", at + (taskId ? `?task=${taskId}` : ""));
      openTab(Number(projectId), at);
      return;
    }
    if (state.tab !== "team" || !state.selected) return;
    const want = `#/p/${projectId}/team/${state.selected}`;
    if (location.hash !== want) history.replaceState(null, "", want);
  }

  // update: the route changed within the same project (another tab or another agent)
  async function update(r) {
    if (r.tab === "chat" && !state.project.agents.length) r = { ...r, tab: HOME_TAB };
    syncModal(r.taskId);
    syncHistory(r.recurringId);
    if (r.tab === "team" && state.tab !== "team") state.panel = "details"; // entering Team shows Details
    if (r.tab !== "team" && state.tab === "team") state.panel = "chat"; // leaving Team: back to chat
    const enteringStats = r.tab === "stats" && state.tab !== "stats";
    state.tab = r.tab;
    state.mod = r.mod || null;
    if (r.tab === "chat") {
      const agent = state.project.agents.some((a) => a.id === r.agentId) ? r.agentId : firstRootId();
      if (agent !== state.selected) await select(agent, "chat");
    }
    renderStrip();
    renderConsoleHead();
    renderChatAsks();
    renderNeeds(); // the "N need you" label in the top bar appears only outside the board
    if (r.tab === "team" && r.agentId && r.agentId !== state.selected) {
      if (!state.project.agents.some((a) => a.id === r.agentId)) { renderTabs(); return; }
      state.panel = "details";
      state.drawer = true;
      applyDrawer();
      await select(r.agentId);
      return;
    }
    renderTabs();
    if (enteringStats) stats.load();
    if (r.tab === "memory") memory.enter(r.memoryId); else memory.destroy(); // the modal does not stay over another tab
    if (r.tab === "map") map.enter(r.mapKey); else map.destroy();
    if (r.tab === "hooks") enterHooks();
    if (r.tab === "mod") modTab.show(r.mod); else modTab.hide();
    if (r.tab === "brainstorm") brainstorm.open(r.topicId, r.topicView);
    syncHash();
    if (!chatBox.hidden) scrollDown(true);
  }

  // renderHeader: the top bar is built once (projectTopbar), so the shared field keeps its text and focus across
  // reloads; here only the parts that change are refreshed: the folders in Open, Start / Stop team, the team.
  function renderHeader() {
    const p = state.project;
    const folders = p.folders || [];
    const keep = openFolder.value;
    // this project's folders (not other projects): the name and where it is, so similar names are not confused
    openFolder.replaceChildren(...folders.map((f) => el("option", { value: f.id, title: f.path }, `${f.name} \u2014 ${homePath(f.path)}`)));
    if (folders.some((f) => String(f.id) === keep)) openFolder.value = keep;
    openFolder.hidden = folders.length < 2;
    openFolderLabel.hidden = openFolder.hidden;
    teamActions.replaceChildren(p.paused
      ? el("button", { type: "button", class: "btn team-start", title: "The team is paused: agents answer your messages but don't pick up tasks until you start it.",
        onclick: () => projectAction("resume") }, "Start team")
      : el("button", { type: "button", class: "btn team-stop", title: "Stop team", onclick: () => projectAction("stop") }, "Stop team"));
    renderTeamFaces(p.agents);
    if (!header.firstChild) {
      header.append(projectTopbar({
        sections: tabsNav,
        team: teamBox,
        omni: () => (gone() ? null : omniCtx),
        right: [teamActions, openMenu,
          el("a", { class: "btn ghost btn-with-icon", href: `#/p/${projectId}/edit`, "aria-label": "Settings", title: "Goal, shared context, folders, linked projects" },
            menuIcon("settings"), el("span", { class: "set-label" }, "Settings")),
          el("button", { type: "button", class: "btn primary", onclick: newTaskFromTop }, "+ Task")],
      }));
    }
  }

  // renderTeamFaces: the team on the top bar's first row. The root lead comes first, as a chip with the team's state
  // (idle / working / paused); the other agents are reached from the chat panel's dropdown. Redrawn only when it changes.
  function renderTeamFaces(list) {
    const working = (a) => (a.status || "").toLowerCase() === "working";
    const rootId = firstRootId();
    const agents = [...list].sort((a, b) => (b.id === rootId) - (a.id === rootId));
    const paused = !!state.project.paused;
    const key = JSON.stringify([paused, agents.map((a) => [a.id, a.name, a.role, a.avatar, kindOf(a), working(a)])]);
    if (key === teamKey) return;
    teamKey = key;
    const root = agents.find((a) => a.id === rootId);
    let chip = null;
    if (root) {
      const label = paused ? "paused" : working(root) ? "working" : "idle";
      chip = el("button", {
        type: "button", class: `team-root s-${label}`, "data-tip": root.name, "data-tip-sub": state.project.name, "data-tip-more": label, title: `${root.name} (${label}): chat`,
        "aria-label": `Chat with ${root.name}`, onclick: () => openAgent(root.id, "chat"),
      }, agentAvatar(root, 26, "team"), el("span", { class: "team-state" }, label),
        // a chat bubble + "Chat": a click on the chip opens the chat with the root lead
        el("span", { class: "team-chat" },
          svg("svg", { viewBox: "0 0 16 16", width: 14, height: 14, "aria-hidden": "true" },
            svg("path", { d: "M3 3.5h10a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H7l-3 2.5v-2.5H3a1 1 0 0 1-1-1v-6a1 1 0 0 1 1-1z",
              fill: "none", stroke: "currentColor", "stroke-width": "1.4", "stroke-linejoin": "round" })),
          "Chat"));
    }
    teamBox.replaceChildren(...(chip ? [chip] : []));
    teamBox.hidden = !chip;
  }

  // newTaskFromTop: "+ Task" from the top bar (or "+ Add a task" from a column): the New task window,
  // over whatever section is open; stageId (from a stage's column) preselects the stage at Assignee
  function newTaskFromTop(stageId = null) {
    if (typeof stageId !== "number") stageId = null; // the event comes from onclick
    openTaskForm({ stageId });
  }

  function buildOpenBar(editors) {
    let saved = null;
    try { saved = localStorage.getItem("hobstack-editor"); } catch {}
    const known = editors.some((e) => e.id === saved);
    const select = el("select", {
      class: "select-small", "aria-label": "Editor",
      value: known ? saved : editors[0]?.id,
      onchange: () => { try { localStorage.setItem("hobstack-editor", select.value); } catch {} },
    }, editors.map((e) => el("option", { value: e.id }, e.name)));
    return el("div", { class: "open-bar" },
      openFolderLabel,
      openFolder,
      el("span", { class: "menu-label" }, "Open in"),
      el("button", { type: "button", class: "btn small", onclick: () => openIn("folder") }, "Folder"),
      el("button", { type: "button", class: "btn small", onclick: () => openIn("browser") }, "Browser"),
      editors.length > 0 && [select,
        el("button", { type: "button", class: "btn small", onclick: () => openIn("editor", select.value) }, "Editor")]);
  }

  async function openIn(target, editor) {
    openMenu.open = false;
    try {
      await api(`/api/projects/${projectId}/open`, { method: "POST", body: { target, editor, folderId: openFolder.hidden ? null : Number(openFolder.value) } });
    } catch (err) {
      toast(err.message);
    }
  }

  // renderBoard: the standard columns, with the project's stages (own columns) between In progress and Review
  function renderBoard() {
    // while you drag a card or its menu is open, the board is not redrawn (the card would vanish from under the mouse)
    if (dragging || stageDrag || cardMenu) { boardStale = true; return; }
    boardStale = false;
    const p = state.project;
    const byId = new Map(p.agents.map((a) => [a.id, a]));
    const stages = p.stages || [];
    const usage = usageLine(p.usage);
    pausedNote.hidden = !p.paused && usage?.kind !== "moved";
    // paused by HobStack (an agent could not start): the reason, so Start team is not a mystery loop
    pausedNote.classList.toggle("paused-error", !!p.pauseReason && usage?.kind !== "limit");
    pausedNote.classList.toggle("usage-note", !!usage);
    if (usage?.kind === "limit" && p.paused) {
      // a usage limit: it starts again by itself; the other accounts are one click away
      const free = switchChoices(p.usage).find((c) => !c.used);
      pausedNote.replaceChildren(el("span", { class: "dot" }), `Paused: ${usage.text}`,
        ...(free ? [". ", el("button", { type: "button", class: "link-btn", onclick: () => switchAccount(free) }, `Switch to ${free.name}`)] : ["."]));
    } else if (p.paused) {
      pausedNote.replaceChildren(el("span", { class: "dot" }),
        p.pauseReason ? `Paused: ${p.pauseReason}. Fix it, then ` : "Paused: agents answer messages but don't pick up tasks. ",
        el("button", { type: "button", class: "link-btn", onclick: () => projectAction("resume") }, "Start team"));
    } else if (usage?.kind === "moved") {
      // on another account while its own is used up: it goes back by itself; Switch back once the own one works
      const home = p.usage.home;
      pausedNote.replaceChildren(el("span", { class: "dot" }), usage.text,
        ...(usage.back != null ? [". ", el("button", { type: "button", class: "link-btn", onclick: () => switchAccount(home) }, "Switch back now")] : []));
    }
    const passes = taskMatcher(state.query);
    // only in Done are tasks grouped (tree or work thread, from the finished tasks); in
    // the other columns each task has its own card, in its status column
    const single = (t) => ({ root: t, subs: [], follows: [] });
    const groups = [
      ...p.tasks.filter((t) => t.status !== "done" && t.status !== "archived").map(single),
      ...doneGroups(taskGroups(p.tasks)),
    ].filter((g) => passes(g.root) || g.subs.some((s) => passes(s.task)));
    // in each column, the most recent first: the last activity in the group (the root or
    // any other member); on a tie, the task created later (higher number)
    const lastActivity = (g) => Math.max(Date.parse(g.root.updatedAt) || 0,
      ...g.subs.map((s) => Date.parse(s.task.updatedAt) || 0));
    for (const g of groups) g.last = lastActivity(g);
    groups.sort((a, b) => b.last - a.last || b.root.number - a.root.number);
    // the cards that wait on the user go first in their column (your-turn-logic.js), the rest keep that order
    const ordered = yoursFirst(groups, (g) => !!yourTurn(g.root, p, g.root.status === "review" ? stageName(g.root, byId.get(g.root.assigneeId), byId) : null));
    groups.splice(0, groups.length, ...ordered);
    // a task's column, as a key: a task that waits / works / is blocked in a stage sits in the stage's
    // column; the rest by status (Review also holds the tasks that went through stages and wait for the decision)
    const colKey = (t) => {
      // a before-move hook holds the task: it stays drawn in the column it is leaving
      const held = heldKey(t, stages);
      if (held) return held;
      if (t.stageId && t.status !== "review" && t.status !== "done" && stages.some((s) => s.id === t.stageId)) return "s" + t.stageId;
      return "c" + COLUMNS.findIndex((c) => c.statuses.includes(t.status));
    };
    for (const g of groups) g.key = colKey(g.root);
    // a task that waits on the user (a question, a decision, steps) is drawn in Needs you, not in its column
    const moved = movedToNeeds();
    for (const g of groups) if (g.root.status !== "done" && moved.has(g.root.id)) g.key = "needs";
    needsTasks.replaceChildren(...groups.filter((g) => g.key === "needs").map((g) => groupCard(g, byId)));
    const inCol = (key) => groups.filter((g) => g.key === key);
    count.textContent = p.total ? `${p.done} of ${p.total} done` : "No tasks yet";
    // replaceChildren does not ignore false (el() does): we filter ourselves
    // the buttons open and close their panel (deleted tasks, recurring, the columns editor)
    const toggle = (id, label, onclick) => el("button", {
      type: "button", class: "btn ghost small" + (boardPanel === id ? " active" : ""),
      "aria-pressed": String(boardPanel === id), onclick,
    }, label);
    // Deleted (N): only when there are deleted tasks (or the panel is open, so it can be closed)
    const archived = p.archived || 0;
    boardTools.replaceChildren(...[
      archived > 0 || boardPanel === "deleted" ? toggle("deleted", archived ? `Deleted (${archived})` : "Deleted", toggleDeleted) : null,
      toggle("recurring", "\u21bb Recurring", toggleRecurring), toggle("stages", "Columns", toggleStages),
    ].filter(Boolean));
    board.className = "board" + (stages.length ? " stages-board" : "");
    // drop targets: Queued, the stages and Done; In progress and Review receive tasks only through the agents' work
    const std = (i) => {
      const c = COLUMNS[i];
      const last = i === COLUMNS.length - 1;
      return column(c.title, inCol("c" + i), byId, null,
        { add: i === 0, page: last, target: i === 0 ? "queued" : last ? "done" : null });
    };
    board.replaceChildren(
      std(0), std(1),
      ...stages.map((s) => column(s.name, inCol("s" + s.id), byId, s, { add: true, target: "stage:" + s.id })),
      std(2), std(3));
    fitDone();
  }

  // fitDone: the Done column shows only the cards that fit, so the board does not scroll the page: it drops its last
  // cards while the page scrolls and Done is longer than every other column (those may scroll it); the rest go under
  // "Show N more". Nothing is trimmed after Show more, with a search, or while the board is not on screen.
  let fitTab = null, fitTimer = 0, fitWidth = 0;
  // refitDone: redraws the board (all the cards up to the page size) so fitDone measures again; on a resize of the window or the board
  function refitDone() {
    clearTimeout(fitTimer);
    fitTimer = setTimeout(() => { if (!gone() && state.project && state.doneShown !== Infinity) renderBoard(); }, 120);
  }
  const fitObserver = new ResizeObserver(() => {
    const w = Math.round(board.clientWidth);
    if (w && w !== fitWidth) { fitWidth = w; refitDone(); } // the width changes the cards' height (the agent panel opens / closes)
  });
  fitObserver.observe(board);
  window.addEventListener("resize", refitDone);

  function fitDone(tries = 0) {
    if (state.doneShown === Infinity || state.query.trim() || state.tab !== "tasks") return;
    const col = board.querySelector('.col[data-target="done"]');
    if (!col) return;
    // not on screen yet, or still drawn hidden behind the page it replaces (app.js .view-pending: the old page counts in the
    // scroll height): measure once the transition is over
    if (!board.isConnected || !board.offsetParent || board.closest(".view-pending")) {
      if (tries < 40) setTimeout(() => { if (!gone()) fitDone(tries + 1); }, 100);
      return;
    }
    const cards = col.querySelector(".col-cards");
    const total = Number(col.dataset.total) || 0;
    // a taller other column scrolls the page anyway: Done may reach its bottom
    let floor = 0;
    for (const other of [...board.querySelectorAll(".col"), needsBox]) {
      if (other !== col && !other.hidden) floor = Math.max(floor, other.getBoundingClientRect().bottom);
    }
    // the scrolling box: the page, or the board's own pane when the chat is docked beside it (layouts.css)
    const main = board.closest(".ws-main");
    const page = main && /auto|scroll/.test(getComputedStyle(main).overflowY) ? main : document.scrollingElement;
    const overflows = () => page.scrollHeight > page.clientHeight && col.getBoundingClientRect().bottom > floor;
    const shown = [...cards.children].filter((c) => !c.matches(".col-more, .col-add"));
    let kept = shown.length;
    const more = () => cards.querySelector(".col-more");
    // keep at least 3 cards, so Done never looks empty on a short window
    while (kept > 3 && overflows()) {
      shown[--kept].remove();
      const hidden = total - kept;
      if (more()) more().textContent = `Show ${hidden} more`;
      else cards.append(el("button", { type: "button", class: "col-more", onclick: () => { state.doneShown = Infinity; renderBoard(); } }, `Show ${hidden} more`));
    }
  }

  // doneGroups: the groups in Done, from the complete groups (tree + thread): only the finished members remain.
  // If the root is not finished, the card is the first finished member (by number), and the rest sit under it.
  // A member whose parent is not in the group (it is open) is not indented: the depth would lie.
  function doneGroups(all) {
    const out = [];
    for (const g of all) {
      let subs = g.subs.filter((s) => s.task.status === "done");
      let root = g.root;
      let follows = g.follows.filter((t) => t.status === "done");
      if (root.status !== "done") {
        if (!subs.length) continue;
        const [first, ...rest] = [...subs].sort((a, b) => a.task.number - b.task.number);
        root = first.task;
        subs = rest;
        follows = [];
      }
      const ids = new Set([root.id, ...subs.map((s) => s.task.id)]);
      subs = subs.map((s) => (s.follow || ids.has(s.task.parentTaskId) ? s : { ...s, depth: 0 }));
      out.push({ root, subs, follows });
    }
    return out;
  }

  // column: a board column; items are groups (root + its descendants).
  // opts.add: "+ Add a task" under the cards; opts.page: shows only the first state.doneShown cards.
  // opts.target: what it means to drop a card here ("queued" | "done" | "stage:<id>"); missing = it does not accept cards.
  function column(title, items, byId, stage, opts = {}) {
    const agents = stage ? stage.agentIds.map((id) => byId.get(id)).filter(Boolean) : [];
    const visible = opts.page && !state.query.trim() ? items.slice(0, state.doneShown) : items; // with a search: all
    const hidden = items.length - visible.length;
    const target = opts.target || null;
    return el("div", {
      class: "col" + (items.length ? "" : " empty-col"),
      "data-target": target || "", "data-title": title, "data-total": opts.page ? items.length : null,
      // preventDefault on dragover = a card can be dropped here
      ondragover: (e) => {
        if (stageDrag && stage) { stageDragOver(e, stage); return; }
        if (!dragging) return;
        dragOver = e.currentTarget; // the column under the card (for the refusal reason at dragend)
        if (moveAction(dragging, target).ok) e.preventDefault();
      },
      ondragleave: (e) => {
        if (stageDrag && !e.currentTarget.contains(e.relatedTarget)) e.currentTarget.classList.remove("col-drop-before", "col-drop-after");
        if (!e.currentTarget.contains(e.relatedTarget) && dragOver === e.currentTarget) dragOver = null; },
      ondrop: async (e) => {
        e.preventDefault();
        if (stageDrag) { if (stage) dropStage(stage); return; }
        const t = dragging;
        const inPlace = dragFrom === e.currentTarget; // dropped on the column it left from
        endDrag();
        if (t && await moveTask(t, target, askReason, { confirmUnblock: inPlace })) reload();
      },
    },
      el("div", stage ? {
        class: "col-head col-head-drag", draggable: "true", title: "Drag to reorder your columns",
        ondragstart: (e) => {
          // own type: the card handlers ignore it (they read only `dragging`)
          e.dataTransfer.setData("application/x-hobstack-stage", String(stage.id));
          e.dataTransfer.effectAllowed = "move";
          stageDrag = stage.id;
          e.currentTarget.closest(".col").classList.add("col-dragging");
        },
        ondragend: () => endStageDrag(),
      } : { class: "col-head" },
        el("span", { class: "col-title" }, title, stage?.kind === "check" && el("span", { class: "tag col-kind" }, "check")),
        el("span", { class: "col-count" }, items.length)),
      stage && el("div", { class: "col-agents" },
        agents.length ? agents.map((a) => agentAvatar(a, 18)) : el("span", { class: "badge-blocked" }, "no agents")),
      el("div", { class: "col-cards" },
        visible.map((g) => groupCard(g, byId)),
        hidden > 0 ? el("button", {
          type: "button", class: "col-more",
          onclick: () => { state.doneShown = Infinity; renderBoard(); },
        }, `Show ${hidden} more`) : null,
        opts.add ? el("button", { type: "button", class: "col-add", onclick: () => newTaskFromTop(stage?.id || null) }, "+ Add a task") : null));
  }

  // own columns dragged by their header: the indicator shows on which side of the target the column lands
  function stageDragOver(e, stage) {
    e.preventDefault();
    const stages = state.project.stages || [];
    const from = stages.findIndex((s) => s.id === stageDrag), to = stages.findIndex((s) => s.id === stage.id);
    const col = e.currentTarget;
    col.classList.toggle("col-drop-before", from > to);
    col.classList.toggle("col-drop-after", from < to);
  }

  function endStageDrag() {
    if (!stageDrag) return;
    stageDrag = null;
    board.querySelectorAll(".col-dragging, .col-drop-before, .col-drop-after").forEach((c) =>
      c.classList.remove("col-dragging", "col-drop-before", "col-drop-after"));
    if (boardStale) renderBoard();
  }

  // dropStage: the new order is saved like the Columns panel does (names, kinds and agents unchanged)
  async function dropStage(target) {
    const p = state.project;
    const next = moveStage(p.stages || [], stageDrag, target.id);
    endStageDrag();
    if (!next) return;
    try {
      await api(`/api/projects/${p.id}/stages`, { method: "PUT", body: {
        stages: next.map((s) => ({ id: s.id, name: s.name, kind: s.kind, agentIds: s.agentIds })),
      } });
    } catch (err) {
      toast(err.message);
    }
    reload();
  }

  // taskGroups: the board's groups. First the trees: the roots (without a parent, with a missing parent
  // or in a cycle) and all their descendants, at any depth. Then the work threads: a tree
  // whose root has a threadId to another task in the project goes into the group of that task's
  // tree (follow-up). Returns [{ root, subs: [{ task, depth, follow }], follows }]
  // in the order of the tasks received; follows are the roots of the follow-ups, by number.
  function taskGroups(tasks) {
    const byTask = new Map(tasks.map((t) => [t.id, t]));
    const kids = new Map(); // parent -> its children
    const tops = [];
    for (const t of tasks) {
      if (t.parentTaskId && t.parentTaskId !== t.id && byTask.has(t.parentTaskId)) {
        if (!kids.has(t.parentTaskId)) kids.set(t.parentTaskId, []);
        kids.get(t.parentTaskId).push(t);
      } else {
        tops.push(t);
      }
    }
    const seen = new Set();
    const treeOf = new Map(); // task -> its tree
    const walk = (id, depth, out) => {
      for (const c of kids.get(id) || []) {
        if (seen.has(c.id)) continue;
        seen.add(c.id);
        out.push({ task: c, depth });
        walk(c.id, depth + 1, out);
      }
    };
    const tree = (root) => {
      seen.add(root.id);
      const subs = [];
      walk(root.id, 0, subs);
      const tr = { root, subs };
      treeOf.set(root.id, tr);
      for (const s of subs) treeOf.set(s.task.id, tr);
      return tr;
    };
    const trees = tops.map(tree);
    // cycle in parent_task_id (corrupt data): what was not touched becomes a root, so we do not lose the task
    for (const t of tasks) if (!seen.has(t.id)) trees.push(tree(t));

    // hostOf: the tree into whose group a tree goes. thread_id is always canonical (the start
    // of the thread), but if the target is itself a follow-up we go further up; a missing target
    // stops the climb (the last tree found is the host). A cycle in thread_id (corrupt data):
    // the host is the tree in the cycle with the lowest root number, the same for all
    // trees that reach the cycle, so exactly one hosts the rest.
    const hostOf = (tr) => {
      const path = [tr];
      for (;;) {
        const cur = path[path.length - 1];
        const target = cur.root.threadId && byTask.get(cur.root.threadId);
        const next = target && treeOf.get(target.id);
        if (!next) return cur;
        const at = path.indexOf(next);
        if (at >= 0) {
          return path.slice(at).reduce((a, b) => (b.root.number < a.root.number ? b : a));
        }
        path.push(next);
      }
    };
    const followers = new Map(); // host tree -> the follow-up trees
    for (const tr of trees) {
      const host = hostOf(tr);
      if (host === tr) continue;
      if (!followers.has(host)) followers.set(host, []);
      followers.get(host).push(tr);
    }
    const groups = [];
    const shown = new Set(); // the trees already put in a group
    const emit = (tr, fs) => {
      fs.sort((a, b) => a.root.number - b.root.number);
      const subs = [...tr.subs];
      shown.add(tr);
      for (const f of fs) {
        shown.add(f);
        subs.push({ task: f.root, depth: 0, follow: true });
        for (const s of f.subs) subs.push({ task: s.task, depth: s.depth + 1 });
      }
      groups.push({ root: tr.root, subs, follows: fs.map((f) => f.root) });
    };
    for (const tr of trees) {
      if (hostOf(tr) !== tr) continue; // it is already in its thread's group
      emit(tr, followers.get(tr) || []);
    }
    // safety net: an untouched tree (it should not happen) becomes its own group, so we do not lose tasks
    for (const tr of trees) if (!shown.has(tr)) emit(tr, []);
    return groups;
  }

  // groupCard: the root's card plus "▸ 3 more done", which expands the rest of the members as compact
  // rows (only Done is grouped); a click on a row opens the task modal (like a card)
  function groupCard(g, byId) {
    const members = new Set([g.root.id, ...g.subs.map((s) => s.task.id)]);
    const card = cardWrap(g.root, taskCard(g.root, byId.get(g.root.assigneeId), byId, members));
    if (!g.subs.length) return card;
    const n = g.subs.length;
    const label = (open) => `${open ? "\u25be" : "\u25b8"} ${n} more done`;
    const listId = `task-subs-${g.root.id}`;
    const list = el("ul", { class: "task-subs", id: listId, hidden: !subsOpen.has(g.root.id) },
      g.subs.map(({ task, depth, follow }) => {
        const who = byId.get(task.assigneeId);
        // follow: the root of a follow-up in the thread (visually separated from the row above)
        return el("li", { style: `--depth:${depth}`, class: follow ? "follow" : null },
          el("button", {
            type: "button", class: "task-sub", "data-sub-id": task.id,
            onclick: () => { location.hash = `#/p/${projectId}/tasks/${task.id}`; },
          },
            el("span", { class: "task-id" }, ref(task)),
            el("span", { class: "task-sub-title" }, task.title),
            who ? el("span", { class: "hint" }, who.name) : null,
            el("span", { class: `pill pill-task-${task.status}` }, SUB_STATUS[task.status] || task.status)));
      }));
    const btn = el("button", {
      type: "button", class: "subs-toggle", "aria-controls": listId, "aria-expanded": String(subsOpen.has(g.root.id)),
      onclick: () => {
        if (subsOpen.has(g.root.id)) subsOpen.delete(g.root.id); else subsOpen.add(g.root.id);
        const open = subsOpen.has(g.root.id);
        list.hidden = !open;
        btn.setAttribute("aria-expanded", String(open));
        btn.textContent = label(open);
      },
    }, label(subsOpen.has(g.root.id)));
    const head = el("div", { class: "subs-head" }, btn);
    return el("div", { class: "task-group" }, card, head, list);
  }

  // boardPanel: what is open above the board: null, "stages", "recurring" or "deleted"
  function showPanel(id, node) {
    boardPanel = node ? id : null;
    if (boardPanel !== "recurring") recurring = null;
    editorSlot.replaceChildren(...(node ? [node] : []));
    renderBoard(); // the buttons' state
  }
  const closePanel = () => showPanel(null, null);

  function toggleStages() {
    if (boardPanel === "stages") return closePanel();
    showPanel("stages", stagesEditor({
      project: state.project,
      onSaved: async () => { closePanel(); await reload(); },
      onClose: closePanel,
    }));
  }

  function toggleRecurring() {
    if (boardPanel === "recurring") return closePanel();
    recurring = recurringPanel({ projectId, project: state.project, assignable, onClose: closePanel, onChanged: reload });
    showPanel("recurring", recurring.el);
  }

  // toggleDeleted: the panel with the deleted tasks (Restore)
  function toggleDeleted() {
    if (boardPanel === "deleted") return closePanel();
    openDeleted();
  }
  // openDeleted: (re)opens the panel with a fresh list (also after a Delete / Undo done elsewhere)
  function openDeleted() {
    showPanel("deleted", deletedPanel({ projectId, onClose: closePanel, onChanged: reload }).el);
  }

  // ---------- move, card menu, delete ----------

  // startDrag: the columns show where the card can be dropped (drop-ok) and where not (drop-no, with the reason)
  // The column the card leaves from (from) stays unchanged when it does not accept it (dropped there, it does not move);
  // a task blocked in its stage sees it as a target (there = Unblock).
  function startDrag(t, from = null) {
    closeCardMenu();
    dragging = t;
    dragFrom = from;
    dragOver = null;
    for (const col of board.querySelectorAll(".col")) {
      const a = moveAction(t, col.dataset.target || null);
      if (col === from && !a.ok) continue;
      col.classList.add(a.ok ? "drop-ok" : "drop-no");
      col.title = a.ok ? `${a.label} T-${t.number}` : a.why;
    }
  }
  function endDrag() {
    if (!dragging) return;
    dragging = dragFrom = dragOver = null;
    for (const col of board.querySelectorAll(".col")) { col.classList.remove("drop-ok", "drop-no"); col.removeAttribute("title"); }
    if (boardStale) renderBoard();
  }

  // dropTargets: the board's columns that accept cards ({ target, title }), in on-screen order
  function dropTargets() {
    return [...board.querySelectorAll(".col")]
      .filter((c) => c.dataset.target)
      .map((c) => ({ target: c.dataset.target, title: c.dataset.title }));
  }

  // cardWrap: the card plus the "⋯" button (a button cannot sit inside another button, so they sit side by side)
  function cardWrap(t, card) {
    const btn = el("button", {
      type: "button", class: "card-menu-btn", "aria-label": "Task actions", title: "Task actions",
      "aria-haspopup": "menu", "aria-expanded": "false",
      onclick: (e) => { e.stopPropagation(); openCardMenu(t, btn); },
    }, "⋯");
    return el("div", { class: "card-wrap" }, card, btn);
  }

  // stopItem: "Stop" on a task in progress (or queued, not yet started), "Resume" on a stopped one; otherwise nothing.
  function stopItem(t, pick) {
    if (t.status === "queued" && t.stopped) {
      return el("button", { type: "button", role: "menuitem", onclick: pick(() => taskAction(t, "resume")) }, t.held ? "Approve" : "Resume");
    }
    const working = (state.project.agents || []).some((a) => a.workingTaskId === t.id);
    if (working || t.command || t.status === "queued") {
      return el("button", { type: "button", role: "menuitem", onclick: pick(() => taskAction(t, "stop")) }, "Stop");
    }
    return null;
  }

  // openCardMenu: the card's menu (Move to… / Delete); closes on Esc, click outside, scroll and after a choice.
  // It sits on document.body with position: fixed, so it is not clipped by the scrolling board.
  function openCardMenu(t, btn) {
    const again = cardMenu?.btn === btn;
    closeCardMenu();
    if (again) return; // a second click on the same ⋯ only closes
    const pick = (fn) => async () => { closeCardMenu(); await fn(); };
    const cols = dropTargets();
    const targets = cols.map((c) => ({ ...c, a: moveAction(t, c.target) })).filter((c) => c.a.ok);
    const sub = el("div", { class: "card-menu-sub", role: "group", "aria-label": "Move to", hidden: true },
      targets.length
        ? targets.map((c) => el("button", {
          type: "button", role: "menuitem",
          onclick: pick(async () => { if (await moveTask(t, c.target, askReason, { confirmUnblock: true })) reload(); }),
        }, `${c.a.label} → ${c.title}`))
        : el("span", { class: "card-menu-note" }, moveAction(t, cols[0]?.target || null).why));
    const moveBtn = el("button", {
      type: "button", role: "menuitem", "aria-expanded": "false",
      onclick: () => {
        sub.hidden = !sub.hidden;
        moveBtn.setAttribute("aria-expanded", String(!sub.hidden));
        place(); // the open list may no longer fit under the button
        if (!sub.hidden) sub.querySelector("button")?.focus();
      },
    }, "Move to…");
    const menu = el("div", { class: "card-menu", role: "menu", "aria-label": `Actions for T-${t.number}` },
      stopItem(t, pick),
      moveBtn, sub,
      el("button", { type: "button", role: "menuitem", class: "danger", onclick: pick(() => deleteTask(t)) }, "Delete"));
    document.body.append(menu);
    // place: under the button, aligned to its right; if it does not fit below it opens above.
    // It stays on screen (8px margin); taller than the screen -> it scrolls inside.
    function place() {
      const m = 8, gap = 4;
      const r = btn.getBoundingClientRect();
      const vh = window.innerHeight;
      menu.style.maxHeight = "";
      menu.style.overflowY = "";
      menu.style.top = "0px";
      const w = menu.offsetWidth;
      menu.style.left = `${Math.max(m, Math.min(r.right - w, window.innerWidth - w - m))}px`;
      let h = menu.offsetHeight;
      if (h > vh - 2 * m) {
        menu.style.maxHeight = `${vh - 2 * m}px`;
        menu.style.overflowY = "auto";
        h = vh - 2 * m;
      }
      let top = r.bottom + gap;
      if (top + h > vh - m) {
        // above: the menu's bottom edge 4px above the button
        const above = r.top - gap - h;
        top = above >= m ? above : Math.max(m, vh - m - h);
      }
      menu.style.top = `${top}px`;
    }
    place();
    btn.setAttribute("aria-expanded", "true");
    const onDown = (e) => { if (!menu.contains(e.target) && e.target !== btn) closeCardMenu(); };
    const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); closeCardMenu(); btn.focus(); } };
    const onScroll = (e) => { if (!menu.contains(e.target)) closeCardMenu(); };
    document.addEventListener("mousedown", onDown, true);
    document.addEventListener("keydown", onKey);
    window.addEventListener("scroll", onScroll, true);
    window.addEventListener("resize", closeCardMenu);
    cardMenu = {
      btn,
      close() {
        document.removeEventListener("mousedown", onDown, true);
        document.removeEventListener("keydown", onKey);
        window.removeEventListener("scroll", onScroll, true);
        window.removeEventListener("resize", closeCardMenu);
        menu.remove();
        btn.setAttribute("aria-expanded", "false");
      },
    };
    moveBtn.focus();
  }
  function closeCardMenu() {
    if (!cardMenu) return;
    const m = cardMenu;
    cardMenu = null;
    m.close();
    if (boardStale) renderBoard();
  }

  // askReason: the window for Send back / Reopen; returns the (non-empty) text or null on Cancel.
  // opts.optional (the confirmation at Unblock): the note may be missing, then it returns "".
  function askReason(label, t, opts = {}) {
    return new Promise((resolve) => {
      const text = el("textarea", {
        rows: 4, "aria-label": opts.optional ? "Note (optional)" : "Reason",
        placeholder: opts.optional ? "Optional: anything the agent should know before it resumes." : "What should change? The agent reads this.",
      });
      const ok = el("button", { type: "submit", class: "btn primary" }, label);
      const titleId = `reason-${t.id}`;
      const form = el("form", {
        class: "reason-form",
        onsubmit: (e) => {
          e.preventDefault();
          const v = text.value.trim();
          if (!v && !opts.optional) { text.focus(); return; }
          done(v);
        },
      },
        el("h2", { id: titleId }, `${label} T-${t.number}`),
        el("p", { class: "hint" }, t.title),
        opts.optional ? el("p", { class: "hint" }, "The task goes back to work. A note is optional; it becomes the agent's feedback.") : null,
        text,
        el("div", { class: "actions" }, el("span", { class: "grow" }),
          el("button", { type: "button", class: "btn ghost", onclick: () => done(null) }, "Cancel"), ok));
      const dialog = el("div", { class: "modal reason-modal", role: "dialog", "aria-modal": "true", "aria-labelledby": titleId }, form);
      const overlay = el("div", { class: "modal-overlay" }, dialog);
      let downOnOverlay = false;
      overlay.addEventListener("mousedown", (e) => { downOnOverlay = e.target === overlay; });
      overlay.addEventListener("click", (e) => { if (downOnOverlay && e.target === overlay) done(null); });
      const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); done(null); } };
      document.addEventListener("keydown", onKey);
      document.body.append(overlay);
      text.focus();
      function done(v) {
        document.removeEventListener("keydown", onKey);
        overlay.remove();
        resolve(v);
      }
    });
  }



  // openTaskForm: the New task window (a modal). Assignee: an agent (standard path) or a stage
  // ("stage:<id>", the first free agent in the stage takes it); stageId / agentId preselect it.
  // Already open: only the preselection changes. Esc / a click outside close it, after asking when
  // something was already filled in. title / description prefill a new form (Brainstorm: "Make a task from the selection").
  function openTaskForm({ stageId = null, agentId = null, title: title0 = "", description: desc0 = "" } = {}) {
    if (taskForm) { taskForm.pick(stageId, agentId); return; }
    const p = state.project;
    const stages = p.stages || [];
    const title = el("input", { type: "text", maxlength: 200, placeholder: "e.g. Login page", required: true, value: title0.slice(0, 200) });
    const description = el("textarea", { rows: desc0 ? 8 : 3, placeholder: "What needs to be done, acceptance criteria (optional)", value: desc0 });
    // Done when: the checklist shown at the top of the task (optional, one item per line, max 5)
    const doneWhen = el("textarea", { rows: 3, placeholder: "Optional: one checkable item per line (max 5)" });
    const doneLines = () => doneWhen.value.split("\n").map((x) => x.trim()).filter(Boolean);
    const agentOptions = assignable(null).map((a) => el("option", { value: a.id }, a.name + (a.role ? " \u00b7 " + a.role : "")));
    const who = el("select", { onchange: () => { whoHint.textContent = assignHint(); } },
      stages.length ? el("optgroup", { label: "Agent" }, agentOptions) : agentOptions,
      stages.length ? el("optgroup", { label: "Column (first free agent)" },
        stages.map((s) => el("option", { value: "stage:" + s.id }, s.name + (s.agentIds.length ? "" : " \u00b7 no agents")))) : null);
    const pickedStage = () => (who.value.startsWith("stage:") ? Number(who.value.slice(6)) : 0);
    const end = p.autonomy ? "the root lead decides at the end (full autonomy)." : "you decide at the end.";
    const hold = el("input", { type: "checkbox", onchange: () => { whoHint.textContent = assignHint(); } });
    const assignHint = () => {
      const st = stages.find((s) => s.id === pickedStage());
      return (st ? `The task enters ${st.name} and moves through the next columns; ` : hold.checked ? "The agent picks it up after your OK; " : "The agent picks it up automatically; ") + end;
    };
    const whoHint = el("span", {}, assignHint());
    // the files for the agent: picked with the button or dragged onto the form, sent multipart on Add
    const files = [];
    const fileList = el("ul", { class: "tf-files" });
    const picker = el("input", { type: "file", multiple: true, hidden: true, class: "tf-picker",
      onchange: () => { addFiles(picker.files); picker.value = ""; } });
    const attach = el("div", { class: "tf-attach" },
      el("button", { type: "button", id: "tf-attach-btn", class: "btn small", onclick: () => picker.click() }, "\u{1F4CE} Attach files"),
      el("span", { class: "hint" }, "or drop or paste them on this form. The agent reads them with the task."), picker);
    const addBtn = el("button", { type: "submit", class: "btn primary" }, "Add");
    const form = el("form", { class: "task-form", onsubmit: submit },
      el("h2", { id: "tf-heading" }, "New task"),
      field("Title", title), field("Description", description), field("Done when", doneWhen),
      el("div", { class: "field" }, el("label", { for: "tf-attach-btn" }, "Files"), attach, fileList),
      field("Assignee", who, whoHint),
      el("label", { class: "tf-hold" }, hold, el("span", {}, "Wait for my OK", el("small", {}, "It stays in Queued and no agent starts it until you press Approve."))),
      el("div", { class: "actions" }, el("span", { class: "grow" }),
        el("button", { type: "button", class: "btn", onclick: () => close() }, "Cancel"), addBtn));
    setupDrop(form, addFiles);
    onPasteFiles(form, addFiles);
    const dialog = el("div", { class: "modal task-form-modal", role: "dialog", "aria-modal": "true", "aria-labelledby": "tf-heading" }, form);
    const overlay = el("div", { class: "modal-overlay" }, dialog);
    // a click outside closes it only when the press also started outside (not a text selection that ended there)
    let downOnOverlay = false;
    overlay.addEventListener("mousedown", (e) => { downOnOverlay = e.target === overlay; });
    overlay.addEventListener("click", (e) => { if (downOnOverlay && e.target === overlay) close(true); });
    const onKey = (e) => { if (e.key === "Escape") { e.preventDefault(); close(true); } };
    document.addEventListener("keydown", onKey);
    document.body.append(overlay);
    taskForm = { pick, close };
    pick(stageId, agentId);

    // pick: preselects a stage or an agent at Assignee (when they are in the list) and focuses the title
    function pick(stageId, agentId) {
      const has = (v) => [...who.options].some((o) => o.value === v);
      if (stageId && has("stage:" + stageId)) who.value = "stage:" + stageId;
      else if (agentId && has(String(agentId))) who.value = String(agentId);
      whoHint.textContent = assignHint();
      title.focus();
    }
    // close: ask is set by Esc / a click outside, where filled-in work is not dropped without asking
    function close(ask = false) {
      const dirty = title.value.trim() || description.value.trim() || doneWhen.value.trim() || files.length;
      if (ask && dirty) { // asked in the dialog; close again without asking on Discard
        confirmDialog("Discard this new task?", { ok: "Discard", danger: true }).then((yes) => { if (yes) close(); });
        return;
      }
      document.removeEventListener("keydown", onKey);
      overlay.remove();
      files.forEach(releaseThumb);
      if (taskForm?.close === close) taskForm = null;
    }

    function addFiles(list) {
      for (const f of Array.from(list)) {
        if (!files.some((x) => x.name === f.name && x.size === f.size)) files.push(f);
      }
      drawFiles();
    }
    function drawFiles() {
      fileList.replaceChildren(...files.map((f, i) => el("li", { class: "tf-file" },
        f.type.startsWith("image/") ? el("button", { type: "button", class: "pic-open", title: "See it", "aria-label": `See ${f.name}`, onclick: () => openPicture(files, f) }, fileThumb(f)) : null,
        el("span", { class: "tf-file-name", title: f.name }, f.name),
        el("span", { class: "hint" }, fileSize(f.size)),
        el("button", { type: "button", class: "tf-remove", "aria-label": `Remove ${f.name}`, title: "Remove",
          onclick: () => { releaseThumb(f); files.splice(i, 1); drawFiles(); } }, "\u00d7"))));
    }

    async function submit(e) {
      e.preventDefault();
      if (!title.value.trim()) return;
      // Done when: the same limits as the server (5 items, 120 characters each), checked before sending
      const items = doneLines();
      const long = items.find((x) => [...x].length > 120);
      if (items.length > 5 || long) {
        toast(items.length > 5 ? `Done when has ${items.length} items; the limit is 5` : `A Done when item is ${[...long].length} characters; the limit is 120`);
        doneWhen.focus();
        return;
      }
      addBtn.disabled = true;
      const path = `/api/projects/${projectId}/tasks`;
      try {
        if (files.length) {
          const fd = new FormData();
          fd.append("title", title.value.trim());
          fd.append("description", description.value.trim());
          fd.append("assigneeId", String(Number(who.value) || 0));
          fd.append("stageId", String(pickedStage()));
          fd.append("doneWhen", doneLines().join("\n"));
          fd.append("hold", String(hold.checked));
          for (const f of files) fd.append("files", f);
          await upload(path, fd);
        } else {
          await api(path, { method: "POST", body: {
            title: title.value.trim(), description: description.value.trim(), assigneeId: Number(who.value) || 0,
            stageId: pickedStage(), doneWhen: doneLines(), hold: hold.checked,
          } });
        }
        close();
        await reload();
      } catch (err) {
        toast(err.message);
        addBtn.disabled = false;
      }
    }
  }

  function fileSize(n) {
    if (n < 1024) return `${n} B`;
    if (n < 1 << 20) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / (1 << 20)).toFixed(1)} MB`;
  }




  // taskCard: the compact card on the board; click / Enter / Space opens the modal
  // (through the address, so refresh and Back work). On top the labels (linked project,
  // recurring), the title, a status line (who is working, who it waits on), at the bottom
  // T-<nr>, who and the files, with the assignee's avatar on the right.
  // relationTag: on an open card, whom the task belongs to (sub-task of T-3 / follow-up of T-3);
  // in Done the labels appear only when the parent / thread is not in the group (members = ids from the group)
  function relationTag(t, members) {
    const of = (id) => state.project.tasks.find((x) => x.id === id && !(t.status === "done" && members?.has(id)));
    const parent = t.parentTaskId && t.parentTaskId !== t.id ? of(t.parentTaskId) : null;
    if (parent) return el("span", { class: "label-tag", title: `Subtask of ${ref(parent)}: ${parent.title}` }, `\u21b3 ${ref(parent)}`);
    const start = t.threadId && t.threadId !== t.id ? of(t.threadId) : null;
    if (start) return el("span", { class: "label-tag", title: `Follow-up of ${ref(start)}: ${start.title}` }, `follow-up of ${ref(start)}`);
    return null;
  }

  // idleReason: why nobody is working now on an In progress task (the first reason that applies)
  function idleReason(t, who, byId, kids, stuck) {
    const p = state.project;
    const line = (cls, text) => el("span", { class: "task-line " + cls }, text);
    if ((p.questions || []).some((q) => q.taskId === t.id)) return line("warn", "Waiting for your answer");
    if ((p.access || []).some((r) => r.taskId === t.id)) return line("warn", "Waiting for your permission");
    const open = kids.filter((x) => x.status !== "done").sort((a, b) => a.number - b.number);
    if (open.length > 1) return line("idle", `Waiting on ${open.length} subtasks`);
    if (open.length === 1) {
      const sub = open[0], subWho = byId.get(sub.assigneeId);
      return line("idle", `Waiting on ${ref(sub)}` + (subWho ? ` \u00b7 ${subWho.name}` : ""));
    }
    if (p.paused) return line("idle", "Team paused");
    if (who && who.workingTaskId && who.workingTaskId !== t.id) {
      const other = p.tasks.find((x) => x.id === who.workingTaskId);
      return line("idle", other ? `${who.name} is busy on ${ref(other)}` : `${who.name} is busy`);
    }
    if (stuck) return line("idle", "No one is working on it");
    return line("idle", who ? `Waiting for ${who.name}` : "Waiting for an agent");
  }

  // hookTag: the card label of a running / waiting project hook (a spinner) or of the hook that failed on the task
  // waitingOnTag: one linked project this task waits on; a click opens the task there (or that project's board while
  // the request waits for approval). The card is a draggable <button>: a span with role=link that stops the click.
  function waitingOnTag(w) {
    const v = waitingTag(w);
    const open = (e) => { e.preventDefault(); e.stopPropagation(); location.hash = v.href; };
    return el("span", { class: "label-tag waiting-on" + (v.pending ? " pending" : ""), role: "link", tabindex: "0", title: v.title,
      onclick: open, onkeydown: (e) => { if (e.key === "Enter") open(e); }, onmousedown: (e) => e.stopPropagation() }, v.text);
  }

  function hookTag(t) {
    const h = hookLabel(t, state.project?.claudeHooks);
    if (!h) return null;
    const title = h.kind === "failed" ? "A hook command failed on this task. It clears on the next move."
      : h.kind === "running" ? "A project hook is running on this task" : "A project hook is queued for this task";
    // the text sits in its own span: a bare text node in the flex chip cannot shrink, so a long name is cut with
    // an ellipsis (CSS .hook-chip-text; not .hook-text, that one styles the command line on the Hooks page)
    return el("span", { class: "label-tag hook " + h.kind, title: `${h.text}. ${title}` },
      h.kind === "failed" ? null : el("span", { class: "hook-spin", "aria-hidden": "true" }),
      el("span", { class: "hook-chip-text" }, h.text),
      h.kind === "running" && h.runId ? hookStopControl(h) : null);
  }

  // hookStopControl: the "Stop" on a running hook's card label. The card is a draggable <button>, so this is a
  // span with role=button: its click must not open the modal, and pressing on it must not start a drag.
  function hookStopControl(h) { return stopControl(`Stop hook "${h.name}"?`, "Stop hook", `/api/hook-runs/${h.runId}/stop`); }
  function stopControl(ask, ok, path) {
    const stop = async (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (!(await confirmDialog(ask, { ok, danger: true }))) return;
      try { await api(path, { method: "POST" }); } catch (err) { toast(err.message); }
    };
    // the card would start a drag from this press: turn it off until the press ends
    const noDrag = (e) => {
      e.stopPropagation();
      const card = e.currentTarget.closest(".task");
      if (!card) return;
      card.draggable = false;
      const back = () => { card.draggable = true; window.removeEventListener("pointerup", back, true); };
      window.addEventListener("pointerup", back, true);
    };
    return el("span", {
      class: "hook-stop", role: "button", tabindex: "0", title: ok,
      onclick: stop, onpointerdown: noDrag,
      onkeydown: (e) => { if (e.key === "Enter" || e.key === " ") stop(e); },
    }, "Stop");
  }

  function taskCard(t, who, byId, members) {
    const blocked = t.status === "blocked";
    const stage = t.status === "review" ? stageName(t, who, byId) : null;
    const waiting = t.stageId && t.status === "queued"; // in a stage, the first free agent takes it
    const stuck = (state.project.stuck || []).some((s) => s.taskId === t.id);
    const decides = t.status === "review" && (state.project.userDecides || []).includes(t.id);
    // what the task waits for from the user: a band at the card's top, instead of the status line
    const yours = yourTurn(t, state.project, stage);
    // workingTaskId = the active run's task; any agent works, not only the assignee
    const worker = (state.project.agents || []).find((a) => a.workingTaskId === t.id);
    const working = !!worker;
    // progress on an open task with sub-tasks (the direct children)
    const kids = t.status === "done" ? [] : state.project.tasks.filter((x) => x.parentTaskId === t.id && x.id !== t.id);
    const kidsDone = kids.filter((x) => x.status === "done").length;
    let line = null;
    if (yours) line = null;
    else if (blocked) line = el("span", { class: "task-line bad" }, "Blocked");
    else if (t.status === "queued" && t.held) line = el("span", { class: "task-line warn", title: "No agent starts it before you approve it: Approve in ⋯ or in the task" }, "Waits for your OK");
    else if (t.status === "queued" && t.stopped) line = el("span", { class: "task-line warn", title: "You stopped it. Resume it from ⋯ or drag it to Queued." }, "Stopped by you");
    else if (afterLine(t, state.project.tasks))
      line = el("span", { class: "task-line waiting-projects", title: "It starts by itself once they are Done" }, el("span", { class: "dot waiting-projects" }), afterLine(t, state.project.tasks));
    else if (working) line = el("span", { class: "task-line working" }, el("span", { class: "dot working" }), `${worker.name} \u00b7 working`);
    else if ((state.project.fillIns || []).some((f) => f.taskId === t.id)) line = el("span", { class: "task-line warn" }, "Waiting on you");
    // says what there is to do: Accept / Send back are in the modal (with the questions from Decide, if any)
    else if (decides) line = el("span", { class: "task-line warn", title: "Open the task to read the report and decide" }, "Your call: accept or send back");
    else if (stage) line = el("span", { class: "task-line warn" }, `With ${stage}`);
    else if (t.status === "in_progress" && waitingLine(t.waitingOn))
      line = el("span", { class: "task-line waiting-projects", title: "It asked linked projects for work and continues when they deliver" },
        el("span", { class: "dot waiting-projects" }), waitingLine(t.waitingOn));
    else if (t.status === "in_progress" && t.command)
      line = el("span", { class: "task-line waiting-projects", title: t.command.command },
        el("span", { class: "dot waiting-projects" }), el("span", {}, `Waiting: ${t.command.label} \u00b7 `, el("span", { class: "stuck-age", "data-since": t.command.startedAt }, stuckAge(t.command.startedAt))),
        stopControl(`Stop ${t.command.label}? The task waits until you resume it.`, "Stop the command", `/api/tasks/${t.id}/stop`));
    else if (t.status === "in_progress") line = idleReason(t, who, byId, kids, stuck);
    const labels = [
      t.fromProject ? el("span", { class: "label-tag linked", title: `Requested by ${t.fromProject}` }, `\u2194 ${t.fromProject}`) : null,
      ...(t.waitingOn || []).map(waitingOnTag),
      relationTag(t, members),
      t.recurringId ? el("span", { class: "label-tag recurring", title: "From a recurring task" }, "\u21bb recurring") : null,
      stuck ? el("span", { class: "label-tag stuck", title: "No one is moving this task" }, "stuck") : null,
      hookTag(t),
    ].filter(Boolean);
    const files = t.filesChanged > 0 ? `${t.filesChanged} ${t.filesChanged === 1 ? "file" : "files"}` : null;
    return el("button", {
      type: "button", class: "task" + (blocked ? " is-blocked" : "") + (yours ? " is-yours" : ""), "data-task-id": t.id,
      onclick: () => { location.hash = `#/p/${projectId}/tasks/${t.id}`; },
      draggable: "true",
      ondragstart: (e) => {
        e.dataTransfer.effectAllowed = "move";
        // own type (not text/plain): dropped on the chat or on a field it does not paste the id; the board reads only `dragging`
        e.dataTransfer.setData("application/x-hobstack-task", String(t.id));
        startDrag(t, e.currentTarget.closest(".col"));
      },
      // dragend without a drop (the drop does endDrag first): dropped on a column that does not accept it -> the reason
      ondragend: () => {
        const why = dragging && dragOver && dragOver !== dragFrom ? moveAction(dragging, dragOver.dataset.target || null).why : null;
        endDrag();
        if (why) toast(why);
      },
    },
      yours ? el("span", { class: `task-you you-${yours.kind}` }, el("span", { class: "task-you-dot", "aria-hidden": "true" }), yours.text) : null,
      labels.length ? el("span", { class: "task-labels" }, labels) : null,
      el("span", { class: "task-title" }, agentText(t.title)),
      line,
      el("span", { class: "task-foot" },
        el("span", { class: "task-id" }, ref(t)),
        kids.length ? el("span", { class: "task-meta", title: "Subtasks done" }, `${kidsDone}/${kids.length} subtasks`) : null,
        t.attachments > 0 ? el("span", { class: "task-meta", title: `${t.attachments} attached ${t.attachments === 1 ? "file" : "files"}` }, `📎 ${t.attachments}`) : null,
        waiting ? el("span", { class: "task-meta" }, "queued in stage")
          : files ? el("span", { class: "task-meta" }, files)
          : who && !working ? el("span", { class: "task-meta" }, who.name) : null,
        el("span", { class: "grow" }),
        waiting || !who
          ? el("span", { class: "avatar empty", style: "--size:24px", title: "Unassigned" })
          : el("span", { title: who.name, class: "task-avatar" }, agentAvatar(who, 24))));
  }

  // syncModal: opens / closes the modal by the taskId from the address
  function syncModal(taskId) {
    if (modal && modal.taskId === taskId) return;
    const closed = modal?.taskId ?? null;
    // a link from Flow moves the modal to another task: we stay on Flow, with the steps expanded
    const keepFlow = taskId && modal?.tab() === "flow" ? { initialTab: "flow", flowOpen: modal.flowOpen } : {};
    modal?.destroy();
    modal = null;
    if (taskId && !gone()) {
      const closeTask = () => { location.hash = splitTaskParam(location.hash).taskId ? splitTaskParam(location.hash).rest : `#/p/${projectId}/tasks`; };
      modal = taskModal({
        projectId, taskId, project: state.project, info, ...keepFlow,
        // a modal over another tab ("?task=N") closes back to that tab
        onClose: closeTask,
        actions: {
          onDecided: () => { if (inChat()) closeTask(); }, // on the board the window stays
          taskAction, decide, assign, assignable, deleteTask, waitingOn,
          // "Watch live": closes the modal and opens only the agent's chat, on the current page (not on Team)
          watchAgent: (agentId) => {
            if (inChat()) { location.hash = `#/p/${projectId}/chat/${agentId}`; return; }
            window.addEventListener("hashchange", () => {
              state.panel = "chat";
              setDrawer(true);
              select(agentId, "chat");
              renderHeader();
            }, { once: true });
            location.hash = `#/p/${projectId}/tasks`;
          },
          // closes the modal (through the address) and opens the Recurring panel
          openRecurring: () => {
            if (boardPanel !== "recurring") toggleRecurring();
            // after the modal closes (focus returns to the card), we move focus to the panel
            window.addEventListener("hashchange", () => recurring?.el.querySelector("button:not([hidden])")?.focus(), { once: true });
            location.hash = `#/p/${projectId}/tasks`;
          },
        },
      });
      return;
    }
    // focus returns to the closed task's card
    if (closed && inChat()) workCol?.focusRow("t" + closed);
    else if (closed) board.querySelector(`[data-task-id="${closed}"]`)?.focus();
  }

  // syncHistory: opens / closes Run history by the recurringId from the address
  function syncHistory(recurringId) {
    if (runHistory && runHistory.recurringId === recurringId) return;
    runHistory?.destroy();
    runHistory = null;
    if (!recurringId || gone()) return;
    runHistory = recurringHistory({
      projectId, recurringId,
      onClose: () => { location.hash = `#/p/${projectId}/tasks`; },
      // Edit: closes the modal (through the address), then opens the Recurring panel with the task's form
      onEdit: (rec) => {
        window.addEventListener("hashchange", () => {
          if (boardPanel !== "recurring") toggleRecurring();
          recurring?.edit(rec);
        }, { once: true });
        location.hash = `#/p/${projectId}/tasks`;
      },
    });
  }

  function firstRootId() {
    return state.project.agents.find((a) => a.isRoot)?.id ?? state.project.agents[0]?.id ?? null;
  }

  // canTalk: the user talks to the root leads; the other agents get their work from their lead, and their chat is only watched
  function canTalk(a) { return !!a?.isRoot; }

  // leadOf: the root lead above an agent (itself when it is one)
  function leadOf(id) {
    let a = state.project.agents.find((x) => x.id === id);
    while (a?.parentId) a = state.project.agents.find((x) => x.id === a.parentId);
    return canTalk(a) ? a.id : firstRootId();
  }

  function selectedAgent() {
    return state.project.agents.find((a) => a.id === state.selected);
  }

  function renderConsoleHead() {
    const a = selectedAgent();
    if (!a) return;
    const isLead = kindOf(a) === "lead";
    const boss = state.project.agents.find((x) => x.id === a.parentId);
    const model = (info.models || []).find((m) => m.id === a.model)?.label.replace(/ \(latest\)$/, "") || a.model;
    const status = (a.status || "Idle").toLowerCase();
    const cur = a.currentTask;
    const sub = el("div", { class: "member-sub" }, [inChat() ? state.project.name : "", a.role, a.detached ? "detached" : boss ? `reports to ${boss.name}` : "reports to you",
      a.effort ? `${model} (${effortLabel(a.effort).toLowerCase()} effort)` : model]
      .filter(Boolean).join(" \u00b7 "));
    const doing = el("span", { class: "agent-status " + status },
      el("span", { class: "dot " + status }),
      a.status || "Idle", cur ? ` \u00b7 T-${cur.number}` : null);
    const fresh = !canTalk(a) ? null : el("button", {
      type: "button", class: "btn ghost small new-chat", title: "Start a fresh session; earlier messages stay saved",
      onclick: () => { leadWho.open = false; newChat(a); },
    }, "New chat");
    const change = () => { leadWho.open = false; pickAgentAvatar(a, () => reload()); };
    if (inChat()) {
      leadName.setAttribute("aria-label", `${a.name}: new chat, context, team`);
      leadName.replaceChildren(agentAvatar(a, 34, "head"), el("span", { class: "member-name" }, a.name), el("span", { class: "agent-pick-caret", "aria-hidden": "true" }, "\u25be"));
      consoleHead.replaceChildren(sub, el("div", { class: "chat-who-facts" }, doing, contextCounter(a)),
        el("div", { class: "chat-who-actions" }, fresh, el("button", { type: "button", class: "btn ghost small", onclick: change }, "Change avatar\u2026")));
    } else consoleHead.replaceChildren(
      el("button", { type: "button", class: "avatar-edit", title: "Change the avatar", "aria-label": `Change the avatar of ${a.name}`, onclick: change }, agentAvatar(a, 52, "head")),
      el("div", { class: "console-who" }, el("div", { class: "member-name" }, a.name), sub, contextCounter(a)),
      doing, fresh ?? "");
    threadHint.textContent = inChat() && !a.detached ? "" : a.detached
      ? "Detached: not working. Link it to You or to a lead in Settings \u2192 Team."
      : !boss ? "Direct thread. Give it goals here and it delegates to its team." : "";
    const top = state.project.agents.find((x) => x.id === leadOf(a.id));
    writeBox.hidden = !canTalk(a) && !a.detached;
    watchOnly.hidden = !writeBox.hidden;
    if (!watchOnly.hidden) watchOnly.replaceChildren(el("span", { class: "grow" }, `${a.name} gets its work from ${boss?.name || "its lead"}.`),
      top && top.id !== a.id ? el("button", { type: "button", class: "btn small", onclick: () => select(top.id, "chat") }, `Write to ${top.name}`) : null);
    input.placeholder = a.detached ? "Link the agent to message it" : isLead ? `Write to ${a.name}...` : `Message ${a.name}...`;
    quick.replaceChildren(...(cur && !a.detached ? [el("button", { type: "button", class: "quick", title: cur.title,
      onclick: () => { location.hash = `#/p/${projectId}/tasks/${cur.id}`; } }, `Open T-${cur.number}`)] : []));
    input.disabled = sendBtn.disabled = clip.disabled = !!a.detached;
    note.textContent = state.project.paused ? "The team is paused: agents answer your messages but don't pick up tasks until you start it." : "";
  }

  // contextCounter: the context chip of the agent's chat session (hidden while we know nothing)
  function contextCounter(a) {
    return contextChip(a.contextTokens, a.contextWindow, state.project.contextLimit || 0,
      "Tokens the agent's chat session carries into every turn.");
  }

  // ---------- thread ----------
  // select: switches the agent in the panel; panel ("details"/"chat") also picks the panel's tab
  async function select(id, panel) {
    if (id !== state.selected) {
      const leave = leaveEditor();
      if (leave !== true && !(await leave)) { renderStrip(); return; }
      clearPending();
      clearReply();
    }
    const changed = id !== state.selected;
    state.selected = id;
    if (changed) { input.value = drafts.get(id) || ""; grow(); }
    if (panel) state.panel = panel;
    renderTabs();
    renderStrip();
    renderConsoleHead();
    renderChatShare();
    renderChatAsks();
    renderDetails();
    syncHash();
    viewingChanged(); // its chat is before the user's eyes now
    if (!changed) return;
    await loadThread();
    syncLive();
  }

  async function loadThread() {
    const id = state.selected;
    if (!id) return;
    // the last messages of the current chat (since the last "New chat"); the older ones come as the user reads up
    // (chat-pages.js), and at its start "Earlier messages" goes on into the chats before it
    let all = false;
    const part = (before) => api(`/api/agents/${id}/messages?limit=${PAGE}${all ? "" : "&chat=1"}${before ? `&before=${before}` : ""}`);
    const data = await part(0);
    if (gone() || id !== state.selected) return; // the selection changed in the meantime
    stopLive();
    state.seen = new Set();
    paths.reset(); // another agent or reloaded chat: the files may have changed
    pager?.close();
    for (const n of [...thread.children]) if (n !== chatAsks) n.remove(); // the questions stay, with what is typed in them
    const earlier = data.earlier > 0 && el("button", { type: "button", class: "btn small earlier",
      onclick: () => {
        all = true;
        earlier.remove();
        // a message of an earlier chat still waiting for the agent is shown in this one: it goes back to its place
        for (const n of thread.querySelectorAll(":scope > [data-id]")) if (Number(n.dataset.id) < data.from) { state.seen.delete(Number(n.dataset.id)); n.remove(); }
        mine.widen(data.from);
        mine.older();
      } }, `Earlier messages (${data.earlier})`);
    const atStart = () => { if (earlier && !all && mine.done()) thread.prepend(earlier); };
    const mine = pager = chatPager({ fetch: part, show: (list) => {
      if (gone()) return;
      chatEnd.prepend(() => {
        const nodes = list.filter((m) => !state.seen.has(m.id)).map(newNode);
        thread.prepend(...nodes);
        atStart();
      });
      checkTop(); // still near the top (short messages): the next part too
    } });
    if (!data.messages.length) chatAsks.before(el("div", { class: "empty" }, "No messages yet."));
    data.messages.forEach(addMessage);
    mine.start(data);
    atStart();
    scrollDown(true);
    checkTop();
  }

  // newChat: a new Claude session with the agent; the history stays saved (Earlier messages)
  async function newChat(a) {
    if (!(await confirmDialog(`Start a new chat with ${a.name}? ${a.name} starts a fresh session and forgets this conversation. Earlier messages stay saved.`, { ok: "New chat" }))) return;
    try {
      await api(`/api/agents/${a.id}/new-chat`, { method: "POST" });
      if (state.selected !== a.id) return;
      state.panel = "chat"; // the new chat is seen immediately, even if Details was open
      renderTabs();
      syncHash();
      await loadThread();
      syncLive();
    } catch (err) { toast(err.message); }
  }

  function addMessage(m) {
    // the answers and approvals that belong to a task (reply with a task) stay on the task: its Conversation has them
    // what a lead wrote for a linked project (a reply with a request) stays between the two projects
    if (m.reply && (m.taskId || m.requestId)) return;
    // the "delivered" event may arrive over SSE before the POST's answer (free agent): the delivery is not lost
    if (m.delivered) state.delivered.add(m.id);
    else if (state.delivered.has(m.id)) m = { ...m, delivered: true };
    if (pager?.isOlder(m)) return; // not drawn yet: it comes with its part
    if (state.seen.has(m.id)) {
      // the same message, new state (e.g. delivered): we redraw it in place
      const fresh = messageNode(m);
      if (m.kind !== "event") paths.link(fresh);
      thread.querySelector(`[data-id="${m.id}"]`)?.replaceWith(fresh);
      return;
    }
    thread.querySelector(".empty")?.remove();
    const node = newNode(m);
    (thread.querySelector(":scope > .live") || chatAsks).before(node); // the live block and the questions stay last
    scrollDown();
  }

  // newNode: a message drawn for the first time
  function newNode(m) {
    if (m.delivered) state.delivered.add(m.id);
    else if (state.delivered.has(m.id)) m = { ...m, delivered: true };
    state.seen.add(m.id);
    const node = messageNode(m);
    if (m.kind !== "event") paths.link(node); // the paths in the message: click = Show in Finder
    return node;
  }

  // eventNode: the team's notifications (approvals, reports, send-backs) enter the chat only as a short row;
  // the full report is on the task (Conversation). The T-N in the row opens the task.
  function eventNode(m) {
    const text = m.text || "";
    let head = text;
    const long = text.length > 160 || text.includes("\n");
    if (long) {
      const i = text.indexOf(": ");
      head = i > 0 && i <= 200 ? text.slice(0, i) : text.split("\n")[0].slice(0, 140).trimEnd() + "…";
    }
    const parts = [];
    let last = 0;
    for (const mt of head.matchAll(/\bT-(\d+)\b/g)) {
      parts.push(...agentText(head.slice(last, mt.index)));
      const t = (state.project.tasks || []).find((x) => x.number === Number(mt[1]));
      parts.push(t ? el("a", { class: "event-task", href: `#/p/${projectId}/tasks/${t.id}` }, mt[0]) : mt[0]);
      last = mt.index + mt[0].length;
    }
    parts.push(...agentText(head.slice(last)));
    if (!long) return el("div", { class: "event", "data-id": m.id }, parts);
    // a long row keeps a "more" toggle: the cut-off part can be the reason that matters
    // (e.g. "Cannot start <agent>: <why>"), so the full text is one click away here too
    const full = el("div", { class: "event-full", hidden: true }, agentText(text));
    const more = el("button", { type: "button", class: "event-more", "aria-expanded": "false" }, "more");
    more.addEventListener("click", () => {
      full.hidden = !full.hidden;
      more.textContent = full.hidden ? "more" : "less";
      more.setAttribute("aria-expanded", String(!full.hidden));
    });
    return el("div", { class: "event", "data-id": m.id }, parts, " ", more, full);
  }

  function messageNode(m) {
    if (m.kind === "event") return eventNode(m);
    const mine = m.author === "user";
    // an agent's message has Reply (shown on hover / focus); a reply shows the quoted excerpt above its text
    const reply = !mine && m.text && canTalk(selectedAgent()) && el("button", { type: "button", class: "msg-reply", title: "Reply to this message",
      "aria-label": `Reply to ${m.author}'s message`, onclick: () => startReply(m) }, "\u21A9 Reply");
    return el("div", { class: "msg" + (mine ? " me" : ""), "data-id": m.id },
      el("span", { class: "msg-meta" }, `${mine ? "You" : m.author}${m.via ? ` (via ${m.via})` : ""} · ${clock(m.createdAt)}`, reply),
      m.replyQuote ? quoteNode(m) : null,
      m.text ? messageBody(m.text, mine) : null,
      m.attachments && m.attachments.length > 0 && el("div", { class: "attachments" }, m.attachments.map(attachmentNode)),
      !mine && canTalk(selectedAgent()) && choicesNode(m.choices, sendChoice),
      mine && !m.delivered && el("span", { class: "pending" }, "queued"));
  }

  // quoteNode: the excerpt a reply quotes; a click scrolls to the quoted message, loading the chat up to it if needed
  function quoteNode(m) {
    const go = async () => {
      await pager?.reach(m.replyToId);
      const target = thread.querySelector(`.msg[data-id="${m.replyToId}"]`);
      if (!target) { toast("That message is no longer shown in this chat."); return; }
      target.scrollIntoView({ block: "center", behavior: "smooth" });
      target.classList.remove("msg-flash");
      void target.offsetWidth; // restart the highlight animation
      target.classList.add("msg-flash");
    };
    return el("button", { type: "button", class: "msg-quote", title: "Show the message this replies to", onclick: go },
      el("span", { class: "msg-quote-text" }, plainQuote(m.replyQuote)));
  }

  // plainQuote: the excerpt without the common markdown marks (headings, bold, code fences, list bullets), on few lines
  function plainQuote(text) {
    return String(text || "").replace(new RegExp(LINK.source, "g"), (all, name, to) => (linkTarget(name, to) ? name : all)).replace(/```[\s\S]*?(```|$)/g, " [code] ").replace(/^#{1,6}\s+/gm, "").replace(/[*_`]+/g, "")
      .replace(/^\s*[-+]\s+/gm, "• ").replace(/\n{2,}/g, "\n").trim();
  }

  // startReply: the next message replies to m (the bar above the field); the field gets the focus
  function startReply(m) {
    state.replyTo = { id: m.id, author: m.author, text: m.text };
    renderReply();
    input.focus();
  }

  function clearReply() {
    state.replyTo = null;
    renderReply();
  }

  function renderReply() {
    const r = state.replyTo;
    replyBar.hidden = !r;
    if (!r) { replyBar.replaceChildren(); return; }
    replyBar.replaceChildren(
      el("div", { class: "reply-bar-main" },
        el("span", { class: "reply-bar-who" }, `Replying to ${r.author}`),
        el("span", { class: "reply-bar-text" }, plainQuote(r.text).slice(0, 300))),
      el("button", { type: "button", class: "reply-bar-close", "aria-label": "Cancel the reply", title: "Cancel the reply (Esc)",
        onclick: () => { clearReply(); input.focus(); } }, "\u00d7"));
  }

  // messageBody: agents' messages come in markdown; the user's stay plain text (only ``` becomes code).
  // A long user message (pasted code) and the agents' long code blocks are shown collapsed.
  function messageBody(text, mine) {
    const lines = text.split("\n").length;
    if (mine) {
      const bubble = el("div", { class: "bubble" }, userText(text));
      const long = lines > USER_LINES + 2 || text.length > 1200;
      return long ? collapsible(bubble, USER_LINES, lines) : bubble;
    }
    const bubble = el("div", { class: "bubble md-bubble" }, renderMarkdown(text));
    for (const pre of bubble.querySelectorAll(".md-pre")) {
      const n = pre.textContent.split("\n").length;
      if (n > CODE_LINES + 4) {
        const at = pre.nextSibling, parent = pre.parentNode;
        parent.insertBefore(collapsible(pre, CODE_LINES, n), at);
      }
    }
    return bubble;
  }

  // scrollDown: scrolls to the end if the user was at the bottom before the new message (chat-end.js).
  // Measured after appending, a long answer would look "far from the bottom" and the chat would no longer scroll down.
  function scrollDown(force) {
    if (force || chatEnd.atEnd()) chatEnd.end();
  }

  // sendChoice: a quick answer pressed under the agent's last message; the draft in the field stays
  async function sendChoice(text) {
    if (!state.selected || sending) return false;
    const agentId = state.selected;
    sending = true;
    try {
      const m = await api(`/api/agents/${agentId}/messages`, { method: "POST", body: { text } });
      if (state.selected === agentId) { addMessage(m); scrollDown(true); }
      return true;
    } catch (err) {
      toast(err.message);
      return false;
    } finally { sending = false; }
  }

  async function send(e) {
    e.preventDefault();
    const text = input.value.trim();
    if ((!text && !state.pending.length) || !state.selected || sending) return;
    const agentId = state.selected; // the agent we send for, remembered while the request lasts
    sending = true;
    sendBtn.disabled = true;
    try {
      let m;
      const path = `/api/agents/${agentId}/messages`;
      const replyTo = state.replyTo?.id || 0;
      if (state.pending.length) {
        const fd = new FormData();
        fd.append("text", text);
        if (replyTo) fd.append("replyTo", String(replyTo));
        for (const f of state.pending) fd.append("files", f, f.name);
        m = await upload(path, fd);
      } else {
        m = await api(path, { method: "POST", body: replyTo ? { text, replyTo } : { text } });
      }
      drafts.delete(agentId);
      // if the user switched the agent in the meantime, we do not touch the other agent's chat and list
      if (state.selected === agentId) {
        input.value = "";
        grow();
        clearPending();
        clearReply();
        addMessage(m);
        scrollDown(true);
      }
    } catch (err) {
      toast(err.message);
    } finally {
      sending = false;
      sendBtn.disabled = false;
    }
  }

  // ---------- attachments in chat ----------
  function addPending(fileList) {
    state.pending.push(...Array.from(fileList));
    renderChips();
  }

  function clearPending() {
    state.pending.forEach(releaseThumb);
    state.pending = [];
    renderChips();
  }

  function renderChips() {
    chips.replaceChildren(...pendingFiles(state.pending, (f) => { state.pending.splice(state.pending.indexOf(f), 1); renderChips(); }));
  }

  // attachmentNode: an image (thumbnail) or a link, plus Open / Show in Finder (the file is on this machine)
  function attachmentNode(a) {
    const url = `/api/files/${a.id}`;
    // a picture opens in a modal (with arrows between the chat's pictures), not in another tab
    const item = a.mime && a.mime.startsWith("image/")
      ? el("a", { href: url, title: a.name, onclick: (e) => { e.preventDefault(); showImage(a.id); } },
        el("img", { src: url, alt: a.name, loading: "lazy", "data-file": a.id, "data-name": a.name }))
      : el("a", { class: "file-link", href: url, target: "_blank", rel: "noopener" }, a.name);
    return el("div", { class: "attachment" }, item,
      el("div", { class: "attachment-actions" }, ...openButtons(url, a.name, "link-btn")));
  }

  // showImage: the modal with the open chat's pictures, starting from the one pressed
  function showImage(id) {
    const list = [...thread.querySelectorAll("img[data-file]")].map((img) => ({
      src: `/api/files/${img.dataset.file}`, name: img.dataset.name, base: `/api/files/${img.dataset.file}`, id: img.dataset.file }));
    openImage(list, Math.max(0, list.findIndex((x) => x.id === String(id))));
  }

  // ---------- project files ----------
  function fmtSize(n) {
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / 1024 / 1024).toFixed(1)} MB`;
  }

  async function loadFiles() {
    let files;
    try {
      files = await api(`/api/projects/${projectId}/files`);
    } catch (err) {
      toast(err.message);
      return;
    }
    if (gone()) return;
    if (!files.length) {
      filesList.replaceChildren(el("p", { class: "hint" }, "No files. Drag files here or click Upload."));
      return;
    }
    filesList.replaceChildren(...files.map((f) =>
      el("div", { class: "file-row" },
        el("a", { href: `/api/files/${f.id}`, target: "_blank", rel: "noopener" }, f.name),
        el("span", { class: "hint" }, fmtSize(f.size)),
        el("button", {
          type: "button", class: "btn small", "aria-label": `Delete ${f.name}`,
          onclick: () => removeFile(f),
        }, "x"))));
  }

  async function uploadProjectFiles(fileList) {
    const list = Array.from(fileList);
    if (!list.length) return;
    const fd = new FormData();
    for (const f of list) fd.append("files", f, f.name);
    try {
      await upload(`/api/projects/${projectId}/files`, fd);
    } catch (err) {
      toast(err.message);
    }
    await loadFiles();
  }

  async function removeFile(f) {
    if (!(await confirmDialog(`Delete file ${f.name}?`, { ok: "Delete", danger: true }))) return;
    try {
      await api(`/api/files/${f.id}`, { method: "DELETE" });
    } catch (err) {
      toast(err.message);
    }
    await loadFiles();
  }

  // drag & drop: dragover with preventDefault, otherwise the browser does not accept the drop
  function setupDrop(node, onFiles) {
    let depth = 0; // dragenter/dragleave also fire on children
    dropResets.push(() => { depth = 0; node.classList.remove("dropping"); });
    node.addEventListener("dragenter", (e) => { if (hasFiles(e)) { depth++; node.classList.add("dropping"); } });
    node.addEventListener("dragover", (e) => { if (hasFiles(e)) e.preventDefault(); });
    node.addEventListener("dragleave", () => { if (--depth <= 0) { depth = 0; node.classList.remove("dropping"); } });
    node.addEventListener("drop", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      depth = 0;
      node.classList.remove("dropping");
      onFiles(e.dataTransfer.files);
    });
  }

  // window-level guard: a file dropped beside the zones would navigate the browser
  const guardOver = (e) => { if (hasFiles(e)) e.preventDefault(); };
  const guardDrop = (e) => {
    if (hasFiles(e)) e.preventDefault();
    dropResets.forEach((fn) => fn());
  };
  const guardEnd = () => dropResets.forEach((fn) => fn());
  window.addEventListener("dragover", guardOver);
  window.addEventListener("drop", guardDrop);
  window.addEventListener("dragend", guardEnd);

  // ---------- the selected agent's live run ----------
  function syncLive() {
    if (gone()) return;
    const a = selectedAgent();
    const runId = a?.activeRunId || null;
    if (runId === state.liveRunId) return;
    if (runId && runId === state.doneRunId) return; // run finished, activeRunId is still stale
    stopLive();
    if (!runId) return;
    state.liveRunId = runId;
    // Stop stops only this agent's run (the team goes on); on a task, the task waits for Resume
    const label = el("span", {}, `${a.name} is working now`);
    const stopBtn = el("button", {
      type: "button", class: "btn small live-stop", title: `Stop ${a.name} (the team keeps working)`,
      onclick: async () => {
        stopBtn.disabled = true;
        try {
          await api(`/api/agents/${a.id}/stop`, { method: "POST" });
        } catch (err) {
          stopBtn.disabled = false;
          toast(err.message);
        }
      },
    }, "Stop");
    const head = el("div", { class: "live-head" }, el("span", { class: "typing-dots", "aria-hidden": "true" }, el("i"), el("i"), el("i")), label, el("span", { class: "live-hook", hidden: true }), stopBtn);
    const box = el("div", { class: "live" }, head);
    chatAsks.before(box);
    renderLiveHook();
    scrollDown();
    // a run that answers the user's comment on a task: its answer goes on the task, so the chat shows only this line
    const replyTask = a.replyTaskId ? (state.project.tasks || []).find((t) => t.id === a.replyTaskId) : null;
    if (a.replyTaskId) {
      label.replaceChildren(`${a.name} is answering your comment on `,
        replyTask ? el("a", { href: `#/p/${projectId}/tasks/${replyTask.id}` }, ref(replyTask)) : "a task",
        " (the answer goes on the task)");
      return;
    }
    // a question or work of a linked project: it is answered there, so the chat shows only this line
    if (a.between) {
      label.replaceChildren(`${a.name} is busy with a request from ${a.between} (it stays between the two projects)`);
      return;
    }
    const render = liveNow(box, label, stopBtn);
    const es = new EventSource(`/api/runs/${runId}/events`);
    state.liveStream = es;
    es.onmessage = (msg) => {
      let ev;
      try { ev = JSON.parse(msg.data); } catch { return; }
      if (ev.type === "app_done") {
        state.doneRunId = runId;
        stopLive(); // the final answer comes as a normal message in the thread
        return;
      }
      render(ev);
      scrollDown();
    };
    es.onerror = () => {
      if (es.readyState === EventSource.CLOSED) stopLive();
    };
  }

  // renderLiveHook: "Hook Lint running after Edit" in the selected agent's "is working" block while its project
  // Claude Code hooks run (the hook_live event); hidden otherwise
  function renderLiveHook() {
    const span = thread.querySelector(".live .live-hook");
    if (!span) return;
    const text = liveHookText(state.project?.claudeHooks, state.selected);
    span.hidden = !text;
    span.replaceChildren(...(text ? [el("span", { class: "hook-spin", "aria-hidden": "true" }), text] : []));
  }

  function stopLive() {
    state.liveStream?.close();
    state.liveStream = null;
    state.liveRunId = null;
    thread.querySelector(".live")?.remove();
  }

  // ---------- actions ----------
  async function projectAction(what) {
    try {
      await api(`/api/projects/${projectId}/${what}`, { method: "POST" });
      await reload();
    } catch (err) {
      toast(err.message);
    }
  }


  // ---------- live sync with the server ----------
  let reloadTimer;
  async function reload() {
    try {
      state.project = await api(`/api/projects/${projectId}`);
    } catch (err) {
      toast(err.message);
      return;
    }
    if (gone()) return;
    const lost = !selectedAgent(); // agent deleted: the lead takes over, with its own messages and field
    if (lost) {
      clearPending();
      clearReply();
      state.selected = firstRootId();
      input.value = drafts.get(state.selected) || "";
      grow();
      if (inChat() && !state.selected) location.hash = `#/p/${projectId}/tasks`; // nobody left to talk to
      else syncHash();
    }
    renderAll();
    if (lost && state.selected) await loadThread();
    if (gone()) return;
    if (boardPanel === "recurring") recurring?.update(state.project); // the open form is not redrawn
    modal?.refresh(state.project); // the open modal reloads its task
    syncLive();
  }
  const scheduleReload = () => {
    clearTimeout(reloadTimer);
    reloadTimer = setTimeout(reload, 150);
  };

  renderAll();
  syncModal(route.taskId); // refresh on a task's address: the modal reopens
  syncHistory(route.recurringId);
  loadFiles();
  await loadThread();
  syncLive();

  // the project's stream opens only now: until here there was nothing to close
  syncHash();
  if (gone()) {
    stopLive();
    modal?.destroy();
    closeImage();
    runHistory?.destroy();
    brainstorm.destroy();
    memory.destroy();
    map.destroy();
    modTab.destroy();
    modNeeds.destroy();
    window.removeEventListener("dragover", guardOver);
    window.removeEventListener("drop", guardDrop);
    window.removeEventListener("dragend", guardEnd);
    document.removeEventListener("pointerdown", closeMenus);
    document.removeEventListener("keydown", onShortcut);
    explorer?.close();
    workCol?.destroy();
    return () => {};
  }
  // The project's stream (sse.js: a ping every 15 s; silent for 45 s = reopened and everything reloaded, otherwise
  // the chat stays with "queued").
  // resync: after a reconnect we may have lost events, we reload everything
  async function resync() {
    await reload();
    loadFiles();
    brainstorm.refresh(0);
    hooks?.refresh();
    await loadThread();
    syncLive();
  }
  const events = openStream(`/api/projects/${projectId}/events`, {
    onResync: resync,
    onEvent: (ev) => {
      // the mods get the project's events too (hs.on); "appearance" reaches them from the app stream
      if (ev.type !== "appearance") modsEvent(ev.type, ev.data);
      if (ev.type === "message" && ev.data.agentId === state.selected) addMessage(ev.data);
      if (ev.type === "files") loadFiles();
      // Brainstorm: the open topic reloads, for the others only the list (badge); it does not touch the rest of the page
      if (ev.type === "brainstorm") { brainstorm.refresh(ev.data?.topicId || 0); return; }
      if (ev.type === "memory") { memory.refresh(); return; }
      if (ev.type === "hooks") { hooks?.refresh(); return; }
      if (ev.type === "hook_run") { hooks?.runChanged?.(ev.data?.hookId); return; }
      if (ev.type === "map") { map.refresh(); return; }
      // a git / Docker action or a background fetch changed a folder's state
      if (ev.type === "devstate") { devbar.refresh(); return; }
      // a run started or ended: the bar's guard (actions allowed or not) follows
      if (ev.type === "agent") devbar.refresh();
      // the theme or the layout changed (Settings > Appearance, here or in another window)
      if (ev.type === "appearance") { loadAppearance(); return; }
      // an MCP server was connected / disconnected: its sign-in cards in Needs you close or come back
      if (ev.type === "mcp_auth") { scheduleReload(); return; }
      // Run history: only on task changes (a new run, a status, attached files), not on every message
      if (ev.type === "task") runHistory?.refresh();
      // a hook run's output chunk only touches the open task's Hooks tab, not the whole board
      // (the modal re-reads the runs list, which carries the live output, throttled); other tasks' events skip it
      // a project Claude Code hook started / ended in an agent's run: the cards' labels and the chat's working block
      // follow the list it carries, without reloading the project
      if (ev.type === "hook_live") {
        if (state.project && Number(ev.data?.projectId) === Number(projectId)) {
          state.project.claudeHooks = ev.data.live || [];
          renderBoard();
          renderLiveHook();
        }
        return;
      }
      if (ev.type === "hook") {
        if (modal && Number(ev.data?.taskId) === Number(modal.taskId)) modal.refreshHooks?.();
        if (ev.data?.chunk) return;
      }
      scheduleReload();
    },
  });

  // a mod loaded / reloaded / unloaded: its tabs come and go
  const offMods = onPlacesChange(() => { if (!gone()) renderTabs(); });
  const offLayout = onWorkLayout(() => { if (!gone()) renderTabs(); }); // the Chat section comes or goes

  const cleanup = () => {
    disposed = true;
    devbar.destroy();
    terminal.destroy();
    fitObserver.disconnect();
    window.removeEventListener("resize", refitDone);
    clearTimeout(fitTimer);
    taskForm?.close();
    offMods();
    offLayout();
    workCol?.destroy();
    modTab.destroy();
    modNeeds.destroy();
    editor?.destroy();
    modal?.destroy();
    runHistory?.destroy();
    brainstorm.destroy();
    memory.destroy();
    map.destroy();
    window.removeEventListener("dragover", guardOver);
    window.removeEventListener("drop", guardDrop);
    window.removeEventListener("dragend", guardEnd);
    events.close();
    document.removeEventListener("pointerdown", closeMenus);
    document.removeEventListener("keydown", onShortcut);
    explorer?.close();
    stopLive();
    clearTimeout(reloadTimer);
    clearInterval(agesTimer);
  };
  if (state.tab === "stats") stats.load(); // page opened directly on #/p/3/stats
  if (state.tab === "brainstorm") brainstorm.open(route.topicId, route.topicView); // or directly on #/p/3/brainstorm/4
  else brainstorm.refresh(0); // only for the badge
  if (state.tab === "memory") memory.enter(route.memoryId); // or directly on #/p/3/memory/5
  if (state.tab === "map") map.enter(route.mapKey); // or directly on #/p/3/map/overview
  if (state.tab === "hooks") enterHooks(); // or directly on #/p/3/hooks
  if (state.tab === "mod") modTab.show(route.mod); // or directly on a mod's tab
  return { cleanup, update };
}

// homePath: the user's home folder as "~" (/Users/ana/x, /home/ana/x, C:\Users\ana\x -> ~/x), to keep the paths short
function homePath(p) {
  return String(p || "").replace(/^(\/Users\/[^/]+|\/home\/[^/]+|[A-Za-z]:\\Users\\[^\\]+)(?=$|[\\/])/, "~");
}
