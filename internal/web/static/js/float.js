// float.js: the page inside the floating button on the desktop (float.html; cmd/hobstack/floating_darwin.go, floating_windows.go): the assistant's
// own icon, alive as on its tab (bot-live.js). The clicks and the drag are the native button's; it tells this page where the
// cursor is, anywhere on the screens (window.hsFloatButton): the avatar looks at it, and rests once it has not moved for REST_MS.
import { api } from "./api.js";
import { openStream } from "./sse.js";
import { personaMark, personaName, setPersona, onPersona } from "./persona.js";
import { loadShapes } from "./bot.js";
import { setBotState, feedCursor, spinned, thrown } from "./bot-live.js";
import { assistantState, spinBy } from "./bot-motion.js";
import { stageAt, nextIn, lineFor, noticeLine, fadeMs, goTo } from "./bubble-logic.js";

const REST_MS = 5000;
let rest = 0;
const who = document.getElementById("who");
const tell = (what) => {
  window.webkit?.messageHandlers?.float?.postMessage(what);
  window.chrome?.webview?.postMessage(JSON.stringify(what)); // Windows (floating_windows.go)
};
const draw = () => who.replaceChildren(personaMark("float-mark", "float"));

let notices = []; // what the leads told the user (notify_user), the newest first: before anything of the assistant's own
let status = {}, bubble = ""; // bubble: Assistant settings ("" ready-made phrases, "ai" its own, "off")
function show(next, stopped = false) {
  status = { ...status, ...next };
  const unread = !!status.unread || notices.length > 0;
  setBotState("kai", assistantState({ ...status, unread }), status.error ? "failed" : stopped ? "stopped" : "done");
  who.classList.toggle("news", unread);
  speak();
}

// The bubble: it stays beside the icon until what is unread is read; said = the message it spoke about and how far it got
// (bubble-logic.js STAGES): each stage has another line. The native side draws it, not while the icon is hidden (HobStack in
// front): then it is told again as the icon comes back.
// A lead's words go by themselves after a few seconds on screen (fadeMs; the native side counts, then calls gone): the icon's
// face and the lead's tab go on showing the unread message.
const GATHER_MS = 1200, GAP_MS = 60_000;
let byLead = false; // of these words, a lead said some: a click opens that lead's chat
let asked = false; // a reminder is among them: said also while the icon is quiet
let told = false; // the bubble holds a lead's words
let shown = []; // the notices in the bubble now
const over = new Set(); // those that had their time in it
const keyOf = (n) => `${n.id} ${n.createdAt} ${n.text}`;
const bubbleNow = () => tell({ bubble: line, asked: told && asked, fade: told && byLead ? fadeMs(line) : 0 });
let said = null, line = "", timer = 0, lastAt = -Infinity;
const recent = [];
function speak() {
  clearTimeout(timer);
  // a reminder of its own that came due is said as it is, like a lead's words
  const say = status.unread && status.nudge?.say, fresh = notices.filter((n) => !over.has(keyOf(n)));
  const news = say ? [...fresh, { agentName: personaName(), text: say, own: true }] : fresh;
  if (news.length && bubble !== "off") {
    told = true;
    said = null;
    const next = noticeLine(news);
    byLead = fresh.length > 0;
    shown = fresh;
    asked = !!say;
    if (next !== line) { line = next; bubbleNow(); }
    return;
  }
  if (told) { told = false; line = ""; tell({ bubble: "" }); } // read, or gone: back to its own
  const n = status.nudge;
  if (!status.unread || !n || bubble === "off") { said = null; line = ""; tell({ bubble: "" }); return; }
  if (status.working) return; // more may come: its end brings a new status
  const age = Math.max(0, Date.now() - Date.parse(n.at));
  if (said?.id !== n.id) said = { id: n.id, stage: -1 };
  const stage = stageAt(age);
  if (stage > said.stage) {
    timer = setTimeout(() => {
      said.stage = stage;
      if (!line || stage > 0 || Date.now() - lastAt >= GAP_MS) { // several things one after another: the line stays
        line = lineFor(n, stage, { own: bubble === "ai", recent });
        recent.push(line);
        if (recent.length > 20) recent.shift();
        lastAt = Date.now();
        tell({ bubble: line });
      }
      speak();
    }, GATHER_MS);
    return;
  }
  const wait = nextIn(age);
  if (wait) timer = setTimeout(speak, wait + 50);
}

// load: who the assistant is and what it does; until then (or without an assistant) the native button shows HobStack's icon
async function load() {
  try {
    const d = await api("/api/assistant");
    setPersona(d.prefs || {});
    bubble = d.prefs?.bubble || "";
    draw();
    tell("ready");
    show(d.status || {});
  } catch {
    who.replaceChildren(Object.assign(new Image(), { src: "favicon.png", className: "float-mark persona-image", alt: "" })); // macOS draws its own
    tell("none");
  }
}

async function loadNotices() {
  try { notices = await api("/api/notices"); show({}); } catch { /* the next event reads them again */ }
}

onPersona(draw);
openStream("/api/events", {
  onEvent: (ev) => {
    if (ev.type === "avatar_shapes") loadShapes(true).then(draw);
    if (ev.type === "notices") loadNotices();
    if (ev.type !== "assistant") return;
    const { kind, data } = ev.data || {};
    if (kind === "status") show(data || {});
    if (kind === "message" && data?.role !== "user" && data?.role !== "aside") load(); // unread, or read as it came
    if (kind === "settings") load();
  },
  onResync: () => { load(); loadNotices(); },
});
load().then(loadNotices);

// open: a click on the icon or on its words, while it has something to say: there (goTo); the native side opens it
function open() {
  const route = goTo({ notices: told && byLead ? shown : notices, status, lead: told && byLead });
  if (route) tell({ open: route });
}

const press = () => who.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
let spin = {};
window.hsFloatButton = {
  move: (x, y) => {
    feedCursor({ x, y });
    clearTimeout(rest);
    rest = setTimeout(() => feedCursor(null), REST_MS);
  },
  rest: () => { clearTimeout(rest); feedCursor(null); }, // its menu is open
  gone: () => { for (const n of shown) over.add(keyOf(n)); shown = []; speak(); }, // the leads' words had their time on screen
  back: () => { if (line) bubbleNow(); }, // the icon is on screen again, or its small window closed
  drag: (x, y) => { if (spinBy(spin, x, y, performance.now())) spinned("kai"); }, // where it is on the screen
  drop: () => { spin = {}; },
  fly: (dir, ms, wall) => { spin = {}; clearTimeout(rest); feedCursor(null); thrown("kai", { dir, ms, wall }); }, // let go in a throw
  press, // a press that caught it in flight
  click: () => { press(); open(); },
  open, // its words were clicked
};
