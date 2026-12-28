// float.js: the page inside the floating button on the desktop (float.html; cmd/hobstack/floating_darwin.go): the assistant's
// own icon, alive as on its tab (bot-live.js). The clicks and the drag are the native button's; it tells this page where the
// cursor is, anywhere on the screens (window.hsFloatButton): the avatar looks at it, and rests once it has not moved for REST_MS.
import { api } from "./api.js";
import { openStream } from "./sse.js";
import { personaMark, setPersona, onPersona } from "./persona.js";
import { loadShapes } from "./bot.js";
import { setBotState, feedCursor } from "./bot-live.js";
import { assistantState } from "./bot-motion.js";

const REST_MS = 5000;
let rest = 0;
const who = document.getElementById("who");
const tell = (what) => window.webkit?.messageHandlers?.float?.postMessage(what);
const draw = () => who.replaceChildren(personaMark("float-mark", "float"));

let status = {};
function show(next, stopped = false) {
  status = { ...status, ...next };
  setBotState("kai", assistantState(status), status.error ? "failed" : stopped ? "stopped" : "done");
  who.classList.toggle("news", !!status.unread);
  tell(status.unread ? "news" : "read"); // a click then opens its chat
}

// load: who the assistant is and what it does; until then (or without an assistant) the native button shows HobStack's icon
async function load() {
  try {
    const d = await api("/api/assistant");
    setPersona(d.prefs || {});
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

window.hsFloatButton = {
  move: (x, y) => {
    feedCursor({ x, y });
    clearTimeout(rest);
    rest = setTimeout(() => feedCursor(null), REST_MS);
  },
  press: () => who.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true })),
};
