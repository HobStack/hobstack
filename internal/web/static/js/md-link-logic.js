// md-link-logic.js: links written in markdown, [name](address): only the name is shown. A bare web address is
// a link too (webAddress). No DOM; tested in
// scripts/jstest/md-link.test.mjs.

// LINK: [name](address), also ![name](address), <address>, and an address with a pair of ( ) in it
export const LINK = /!?\[([^\]\n]+)\]\(\s*(<[^>\n]+>|(?:[^()\s]|\([^()\s]*\))+)(?:\s+"[^"\n]*")?\s*\)/;

// WEB: a web address written as it is; webAddress takes off what belongs to the sentence around it: the punctuation at its end and
// a ) or ] that it did not open. "" = nothing but https://
export const WEB = /\bhttps?:\/\/[^\s<>"`|]+/i;
export function webAddress(found) {
  let a = found;
  for (;;) {
    const end = a.at(-1), open = { ")": "(", "]": "[", "}": "{" }[end];
    if (/[.,;:!?'*_…”’»]/.test(end) || (open && a.split(end).length > a.split(open).length)) a = a.slice(0, -1);
    else return /^https?:\/\/[^/]/i.test(a) ? a : "";
  }
}

// splitWeb: a plain text in pieces: strings and { url }
export function splitWeb(text) {
  const out = [], re = new RegExp(WEB.source, "gi");
  let last = 0, m;
  while ((m = re.exec(text))) {
    const url = webAddress(m[0]);
    if (!url) continue;
    if (m.index > last) out.push(text.slice(last, m.index));
    out.push({ url });
    last = re.lastIndex = m.index + url.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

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
