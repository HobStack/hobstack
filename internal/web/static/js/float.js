// float.js: the page inside the floating button on the desktop (float.html; cmd/hobstack/floating_darwin.go): the assistant's
// own icon, alive as on its tab (bot-live.js). The clicks and the drag are the native button's; it tells this page where the
// cursor is, anywhere on the screens (window.hsFloatButton): the avatar looks at it, and rests once it has not moved for REST_MS.
import { api } from "./api.js";
import { openStream } from "./sse.js";
import { personaMark, setPersona, onPersona } from "./persona.js";
import { loadShapes } from "./bot.js";
import { setBotState, feedCursor, spinned } from "./bot-live.js";
import { assistantState, spinBy, MAD } from "./bot-motion.js";
import { stageAt, nextIn, lineFor } from "./bubble-logic.js";

const REST_MS = 5000;
let rest = 0;
const who = document.getElementById("who");
const tell = (what) => window.webkit?.messageHandlers?.float?.postMessage(what);
const draw = () => who.replaceChildren(personaMark("float-mark", "float"));

let status = {}, bubble = ""; // bubble: Settings → Assistant ("" ready-made phrases, "ai" its own, "off")
function show(next, stopped = false) {
  status = { ...status, ...next };
  setBotState("kai", assistantState(status), status.error ? "failed" : stopped ? "stopped" : "done");
  who.classList.toggle("news", !!status.unread);
  tell(status.unread ? "news" : "read"); // a click then opens its chat
  speak();
}

// The bubble: said = the message it spoke about and how far it got (bubble-logic.js STAGES); the native side draws it, and says
// when it could not (the icon is hidden while HobStack is in front): then it is said when the icon comes back.
const GATHER_MS = 1200, GAP_MS = 60_000;
let said = null, spoke = false, timer = 0, lastAt = -Infinity;
const recent = [];
function speak() {
  clearTimeout(timer);
  const n = status.nudge;
  if (!status.unread || !n || bubble === "off") { tell({ bubble: "" }); if (!status.unread) said = null; return; }
  if (status.working) return; // more may come: its end brings a new status
  const age = Math.max(0, Date.now() - Date.parse(n.at));
  // a page that starts (HobStack too) does not say again what was said before
  if (said === null) said = { id: n.id, stage: age > GAP_MS && !spoke ? stageAt(age) : -1 };
  if (said.id !== n.id) said = { id: n.id, stage: -1 };
  spoke = true;
  const stage = stageAt(age);
  if (stage > said.stage) {
    timer = setTimeout(() => {
      const quiet = stage === 0 && Date.now() - lastAt < GAP_MS; // several things one after another: said once
      said.stage = stage;
      if (!quiet) {
        const line = lineFor(n, stage, { own: bubble === "ai", recent });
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
  } catch { tell("none"); }
}

onPersona(draw);
openStream("/api/events", {
  onEvent: (ev) => {
    if (ev.type === "avatar_shapes") loadShapes(true).then(draw);
    if (ev.type !== "assistant") return;
    const { kind, data } = ev.data || {};
    if (kind === "status") show(data || {});
    if (kind === "message" && data?.role !== "user" && data?.role !== "aside") load(); // unread, or read as it came
    if (kind === "settings") load();
  },
  onResync: load,
});
load();

// clicked too many times: the native button does not open HobStack until it calms down
document.addEventListener("bot-mad", () => { tell("mad"); setTimeout(() => tell("calm"), MAD); });

let spin = {};
window.hsFloatButton = {
  move: (x, y) => {
    feedCursor({ x, y });
    clearTimeout(rest);
    rest = setTimeout(() => feedCursor(null), REST_MS);
  },
  missed: () => { clearTimeout(timer); lastAt = -Infinity; if (said) said.stage = -1; }, // the icon was not on screen
  back: () => speak(),
  drag: (x, y) => { if (spinBy(spin, x, y, performance.now())) spinned("kai"); }, // where it is on the screen
  drop: () => { spin = {}; },
  press: () => who.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true })),
};
