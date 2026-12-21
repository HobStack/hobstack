// embed.js: this HobStack shown inside another HobStack's window (?embed=1, a project tab of a remote machine; the parent side
// is remote-view.js). The first row of the top bar (logo, project tabs, bell) is hidden, since the parent draws its own, and
// every route change and title is posted to the parent, so its address and its tab follow what happens in here.

const params = new URLSearchParams(location.search);

// parentOrigin: the window that frames us, only when it is a HobStack on this computer's loopback (127.0.0.1 / localhost)
function parentOrigin() {
  const o = location.ancestorOrigins?.[0] || (document.referrer ? new URL(document.referrer).origin : "");
  return /^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/.test(o) ? o : "";
}

const ORIGIN = window.parent !== window && params.get("embed") === "1" ? parentOrigin() : "";

// EMBEDDED: shown inside another HobStack (theme.js keeps the navigation on top, app.css hides the first row)
export const EMBEDDED = !!ORIGIN;

function post() {
  window.parent.postMessage({ type: "hobstack-embed", hash: location.hash || "#/", title: document.title }, ORIGIN);
}

export function startEmbed() {
  if (!EMBEDDED) return;
  document.documentElement.setAttribute("data-embed", "1");
  window.addEventListener("hashchange", post);
  // the title changes after the route (app.js updateTitle reads the project's name)
  new MutationObserver(post).observe(document.querySelector("title") || document.head, { childList: true, subtree: true, characterData: true });
  post();
}
