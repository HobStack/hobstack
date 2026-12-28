// chat-end.js: keeps a conversation at its last message while its content changes size after it was drawn (pictures load late,
// an answer grows, the window gets shorter), unless the user moved up to read. Used by the agents' chat and the assistant's.

const NEAR = 120; // px from the end that still count as being there

// afterScroll: is the conversation at its end after a scroll event? was = before it; from / to = {top, height, view}. Only a
// move up leaves the end: a content that grew or a window that shrank also leave a gap, but the position did not go up. Tested.
export function afterScroll(was, from, to) {
  if (to.height - to.top - to.view < NEAR) return true;
  return was && to.top >= from.top;
}

// keepAtEnd(box) -> { end(), atEnd() }: box = the scrolling list, whose children are the messages
export function keepAtEnd(box) {
  const now = () => ({ top: box.scrollTop, height: box.scrollHeight, view: box.clientHeight });
  let at = true, last = { top: 0, height: 0, view: 0 }, held = false;
  const end = () => { box.scrollTop = box.scrollHeight; at = true; last = now(); };
  box.addEventListener("scroll", () => { const to = now(); at = afterScroll(at, last, to); last = to; });
  // what the user opens in a message ("Show all", a <details>) grows under their eyes: the page stays where it is
  box.addEventListener("click", (e) => {
    if (!e.target.closest("button, summary")) return;
    held = true;
    requestAnimationFrame(() => requestAnimationFrame(() => { held = false; last = now(); at = last.height - last.top - last.view < NEAR; }));
  }, true);
  const sizes = new ResizeObserver(() => { if (at && !held && box.clientHeight) end(); });
  sizes.observe(box);
  for (const n of box.children) sizes.observe(n);
  new MutationObserver((list) => {
    for (const m of list) {
      for (const n of m.removedNodes) if (n.nodeType === 1 && n.parentNode !== box) sizes.unobserve(n);
      for (const n of m.addedNodes) if (n.nodeType === 1) sizes.observe(n);
    }
  }).observe(box, { childList: true });
  return { end, atEnd: () => at };
}
