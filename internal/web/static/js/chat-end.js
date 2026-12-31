// chat-end.js: keeps a conversation at its last message while its content changes size after it was drawn (pictures load late,
// an answer grows, the window gets shorter), unless the user moved up to read. Used by the agents' chat and the assistant's.

const NEAR = 120; // px from the end that still count as being there

// afterScroll: is the conversation at its end after a scroll event? was = before it; from / to = {top, height, view}. Only a
// move up leaves the end: a content that grew or a window that shrank also leave a gap, but the position did not go up. Tested.
export function afterScroll(was, from, to) {
  if (to.height - to.top - to.view < NEAR) return true;
  return was && to.top >= from.top;
}

// showsDown: the button that goes back down shows once the user moved up by more than a glance. Tested.
export function showsDown(at, { top, height, view }) { return !at && view > 0 && height - top - view > 240; }

// downButton(box, go) -> show(on): the round arrow over the end of the list. It sits right after the list, in a line of no
// height, put there the first time it shows (the list may not be on the page before).
function downButton(box, go) {
  let line = null;
  return (on) => {
    if (!line) {
      if (!on) return;
      const b = document.createElement("button");
      b.type = "button";
      b.title = "Go to the last message";
      b.setAttribute("aria-label", b.title);
      b.innerHTML = '<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3v10M3.5 8.5 8 13l4.5-4.5"/></svg>';
      b.addEventListener("click", go);
      line = document.createElement("div");
      line.className = "chat-down";
      line.append(b);
      box.after(line);
      b.offsetWidth; // drawn hidden first, so it fades in
    }
    line.classList.toggle("on", on);
  };
}

// keepAtEnd(box) -> { end(), atEnd(), prepend(f) }: box = the scrolling list, whose children are the messages. prepend: f puts
// older messages above and what is on screen stays where it is. (The browser's own anchoring is off, app.css: Safari has none.)
export function keepAtEnd(box) {
  const now = () => ({ top: box.scrollTop, height: box.scrollHeight, view: box.clientHeight });
  let at = true, last = { top: 0, height: 0, view: 0 }, held = false;
  const down = downButton(box, () => {
    at = true; // from now on, so what arrives on the way down does not leave it short of the end
    last = now();
    down(false);
    box.scrollTo({ top: box.scrollHeight, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  });
  const draw = () => down(showsDown(at, last));
  const end = () => { box.scrollTop = box.scrollHeight; at = true; last = now(); draw(); };
  box.addEventListener("scroll", () => { const to = now(); at = afterScroll(at, last, to); last = to; draw(); });
  // what the user opens in a message ("Show all", a <details>) grows under their eyes: the page stays where it is
  box.addEventListener("click", (e) => {
    if (!e.target.closest("button, summary")) return;
    held = true;
    requestAnimationFrame(() => requestAnimationFrame(() => { held = false; last = now(); at = last.height - last.top - last.view < NEAR; draw(); }));
  }, true);
  const heights = new WeakMap();
  const sizes = new ResizeObserver((list) => {
    // a picture that loads above what the user reads pushes it down: the position follows
    let above = 0;
    const top = box.getBoundingClientRect().top;
    for (const { target } of list) {
      if (target === box) continue;
      const r = target.getBoundingClientRect(), was = heights.get(target);
      heights.set(target, r.height);
      if (was !== undefined && r.height && was !== r.height && r.top + was <= top) above += r.height - was;
    }
    if (held || !box.clientHeight) return;
    if (at) end(); else { if (above) box.scrollTop += above; last = now(); draw(); }
  });
  sizes.observe(box);
  for (const n of box.children) sizes.observe(n);
  new MutationObserver((list) => {
    for (const m of list) {
      for (const n of m.removedNodes) if (n.nodeType === 1 && n.parentNode !== box) sizes.unobserve(n);
      for (const n of m.addedNodes) if (n.nodeType === 1) sizes.observe(n);
    }
  }).observe(box, { childList: true });
  const prepend = (f) => {
    const from = box.scrollHeight, top = box.scrollTop;
    f();
    if (at) { end(); return; }
    box.scrollTop = top + box.scrollHeight - from;
    last = now();
    draw();
  };
  return { end, atEnd: () => at, prepend };
}
