// chat-pages.js: a conversation loads in parts. The last PAGE messages show first and the PAGE before them wait here, already
// loaded; when the user reads up to them they are drawn at once and the next ones are asked for. Used by the agents' chat and
// the assistant's. chatPager has no DOM (tested); watchTop asks it for more as the user comes near the top.

export const PAGE = 20;
const NEAR_TOP = 400; // px from the top at which the older ones are drawn

// chatPager({ fetch(before) -> Promise<{messages, more}>, show(messages) }) -> the pager of one open conversation
export function chatPager({ fetch, show }) {
  let oldest = 0;     // the oldest message known here (shown or held)
  let shown = 0;      // the oldest one drawn
  let more = false;   // the server has older ones
  let held = null;    // the next part, loaded and not drawn yet
  let loading = null, wanted = false, closed = false;

  const load = () => {
    if (loading || held || !more || closed) return;
    loading = fetch(oldest).then((p) => {
      loading = null;
      if (closed) return;
      more = !!p.more && p.messages.length > 0;
      if (!p.messages.length) { wanted = false; return; }
      oldest = p.messages[0].id;
      held = p.messages;
      if (wanted) older();
    }, () => { loading = null; wanted = false; }); // asked again the next time the user comes near the top
  };
  // older: draws the part that waits and loads the next; with none loaded yet, it is drawn when it comes
  const older = () => {
    if (closed) return;
    if (!held) { wanted = more; load(); return; }
    const list = held;
    held = null;
    wanted = false;
    shown = list[0].id;
    load();
    show(list);
  };
  return {
    older,
    // start: the first part, drawn by the caller
    start(p) { more = !!p.more; oldest = shown = p.messages[0]?.id || 0; load(); },
    // widen: the messages before `from` count too (the chats before "New chat"); older() brings them
    widen(from) { more = true; oldest = from; },
    done: () => !more && !held,
    // isOlder: a change of a message that is not drawn yet; the part that waits gets it
    isOlder(m) {
      if (!shown || m.id >= shown || (more === false && !held)) return false;
      const i = held ? held.findIndex((x) => x.id === m.id) : -1;
      if (i >= 0) held[i] = m;
      return true;
    },
    // reach: draws the older ones up to the message id -> Promise<whether it was reached>
    async reach(id) {
      while (!closed && shown > id && (held || more)) {
        const before = shown;
        older();
        if (shown === before) { await loading; if (shown === before) break; }
      }
      return shown > 0 && shown <= id;
    },
    close() { closed = true; held = null; },
  };
}

// watchTop: calls older() while the user is near the top of the list, also when the messages do not fill it.
// -> check(), to be called after each part is drawn
export function watchTop(box, older) {
  const check = () => { if (box.clientHeight && box.scrollTop < NEAR_TOP) older(); };
  box.addEventListener("scroll", check, { passive: true });
  new ResizeObserver(check).observe(box);
  return check;
}
