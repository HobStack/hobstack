// md-link-logic.js: links written in markdown, [name](address): only the name is shown. No DOM; tested in
// scripts/jstest/md-link.test.mjs.

// LINK: [name](address), also ![name](address), <address>, and an address with a pair of ( ) in it
export const LINK = /!?\[([^\]\n]+)\]\(\s*(<[^>\n]+>|(?:[^()\s]|\([^()\s]*\))+)(?:\s+"[^"\n]*")?\s*\)/;

// linkTarget: where a link goes: { url } a web page, { path } a file or folder on this computer; null = not a link we know
// (an app route, code like list[i](x)): the text stays as it was written.
export function linkTarget(name, address) {
  const a = address.replace(/^<|>$/g, "");
  if (/^https?:\/\/[^/]/i.test(a) || /^mailto:.+@/i.test(a)) return { url: a };
  if (/^file:\/\//i.test(a)) {
    // file:///Users/x, file://localhost/Users/x, file:///C:/x; #L42 (GitHub's way) = :42
    const p = decode(a.replace(/^file:\/\/(localhost)?/i, "")).replace(/^\/([A-Za-z]:[\\/])/, "$1");
    return /^([\\/]|[A-Za-z]:)./.test(p) ? { path: lines(p) } : null;
  }
  if (/^[a-z][\w+.-]+:\/\//i.test(a) || a.startsWith("#")) return null;
  const known = /^(~?[\\/]|\.{1,2}[\\/]|[A-Za-z]:\\)./.test(a) || /^[\w.@+-]+[\\/]\S/.test(a);
  if (known || name.replace(/`/g, "") === a) return { path: lines(decode(a)) };
  return null;
}

const lines = (p) => p.replace(/#L(\d+)(?:-L?(\d+))?$/, (_, from, to) => `:${from}${to ? "-" + to : ""}`);
function decode(t) { try { return decodeURIComponent(t); } catch { return t; } }
