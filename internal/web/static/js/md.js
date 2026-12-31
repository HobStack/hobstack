import { el } from "./ui.js";
import { highlightInto, languageFor } from "./highlight.js";
import { mentionRegex, splitMentions, projectMentions } from "./agent-mention-logic.js";
import { cachedProjects } from "./project-cache.js";
import { isDiffBlock, tableAt } from "./md-block-logic.js";
import { LINK, linkTarget, openTargets, WEB, webAddress, splitWeb } from "./md-link-logic.js";

// Minimal Markdown for the texts written by agents (reports, messages).
// It knows: paragraphs, lists (- * 1.), headings (#), tables, ``` blocks and diff lines (+/-),
// and inline: `code`, **bold** and [name](address), of which only the name shows. Everything is built with el(), so the text
// stays text: an agent cannot inject HTML.
//
// stats (optional): Map path -> { added, removed, kind } from the Changes tab;
// a `code` that names a modified file gets +N −M next to it.

// fileStat: looks up the file named in a `code` (e.g. "lang/ro/catalog.php" or
// "views/x.blade.php:19"); the paths in Changes are relative to the agent's folder
// (or absolute), so we also accept a suffix match.
function fileStat(code, stats) {
  if (!stats || !stats.size) return null;
  const name = code.trim().replace(/:\d+(-\d+)?$/, "").replace(/^\.\//, "");
  if (!name || /\s/.test(name)) return null;
  if (stats.has(name)) return stats.get(name);
  for (const [path, s] of stats) {
    if (path.endsWith("/" + name) || name.endsWith("/" + path)) return s;
  }
  return null;
}

// statBadge: "+3 −1" (and "new" for created files)
export function statBadge(s) {
  return el("span", { class: "md-stat" },
    s.kind === "create" ? el("span", { class: "change-new" }, "new") : null,
    el("span", { class: s.added ? "change-add" : "change-add zero" }, `+${s.added}`),
    el("span", { class: s.removed ? "change-del" : "change-del zero" }, `−${s.removed}`));
}

// The names of the open project's agents: shown in bold wherever they appear in a text
// (chat, reports, task descriptions). Set by the project page, cleared on the other pages.
let agentRe = null;
export function setAgentNames(names) { agentRe = mentionRegex(names); }

// The other projects' names link to them (#/p/<id>) in every text, on any page; the list comes from the project cache
// (the project tabs keep it loaded), the regex is rebuilt only when the list or the project on screen changes.
let projMemo = { list: undefined, cur: undefined, pm: null };
function projectRe() {
  const list = cachedProjects();
  const m = location.hash.match(/^#\/p\/(\d+)/);
  const cur = m ? Number(m[1]) : null;
  if (list !== projMemo.list || cur !== projMemo.cur) projMemo = { list, cur, pm: projectMentions(list, cur) };
  return projMemo.pm;
}

// agentText: the text with the agents' names as <strong class="agent-mention"> (titles, Needs you lines: no links there).
export function agentText(text) {
  return splitMentions(text, agentRe).map((p) => typeof p === "string" ? p : el("strong", { class: "agent-mention" }, p.agent));
}

// richText: agentText plus the other projects' names as links to them; only in messages and markdown (chat, reports,
// descriptions), never inside a clickable card.
function richText(text) {
  const pm = projectRe();
  if (!pm) return agentText(text);
  return splitMentions(text, pm.re).flatMap((p) => typeof p === "string" ? agentText(p)
    : [el("a", { class: "project-mention", href: `#/p/${pm.byName.get(p.agent)}`, title: `Open ${p.agent}` }, p.agent)]);
}

// plain: plain text; modified-file paths written without `` also get +N −M
function plain(text, stats) {
  if (!stats || !stats.size) return richText(text);
  const out = [];
  const re = /[\w.\-/\\]+\.\w+(:\d+)?/g;
  let last = 0, m;
  while ((m = re.exec(text))) {
    const s = fileStat(m[0], stats);
    if (!s) continue;
    if (m.index > last) out.push(...richText(text.slice(last, m.index)));
    out.push(el("span", { class: "md-file" }, el("span", { class: "md-path" }, m[0]), statBadge(s)));
    last = re.lastIndex;
  }
  if (last < text.length) out.push(...richText(text.slice(last)));
  return out;
}

// linkNode: [name](address): a web page opens in the browser; a file is a path-cand, which paths.js makes clickable where the
// project is known. The address is in the tooltip.
function linkNode(name, to, stats) {
  const kids = inline(name, stats, false);
  return to.url ? el("a", { href: to.url, target: "_blank", rel: "noopener", title: to.url }, kids)
    : el("span", { class: "path-cand", "data-path": to.path, title: to.path }, kids);
}

// openNode: what a command such as open "/a/b.mp4" opens, as a link: the user clicks, no terminal. The path shows whole until
// paths.js knows the file; then only its name (data-name).
const openNode = (t) => t.url ? webNode(t.url) : el("span", { class: "path-cand", "data-path": t.path, "data-name": t.name }, t.path);

// inline: `code`, **bold** and links; the rest stays text
// webNode: an address written as it is; it opens in the browser
const webNode = (url) => el("a", { href: url, target: "_blank", rel: "noopener" }, url);
const userLine = (text) => splitWeb(text).flatMap((p) => typeof p === "string" ? richText(p) : [webNode(p.url)]);

function inline(text, stats, links = true) {
  const out = [];
  const re = new RegExp("`([^`]+)`|\\*\\*([^*]+)\\*\\*|" + LINK.source + "|(" + WEB.source + ")", "gi");
  let last = 0, m;
  while ((m = re.exec(text))) {
    const to = m[3] != null ? linkTarget(m[3], m[4]) : null;
    const web = m[5] && links ? webAddress(m[5]) : "";
    if (m[5] && !web) continue; // also inside a link's name: no link in a link
    if (m[3] != null && !to) { re.lastIndex = m.index + 1; continue; } // not a link: it stays in the text
    if (m.index > last) out.push(...plain(text.slice(last, m.index), stats));
    if (web) {
      out.push(webNode(web));
      re.lastIndex = m.index + web.length;
    } else if (to) {
      out.push(linkNode(m[3], to, stats));
    } else if (m[1] != null) {
      const s = fileStat(m[1], stats), opens = !s && links && openTargets(m[1]);
      out.push(opens ? openNode(opens[0]) : s ? fileLabel(m[1], s) : el("code", {}, m[1]));
    } else {
      out.push(el("strong", {}, ...inline(m[2], stats, links)));
    }
    last = re.lastIndex;
  }
  if (last < text.length) out.push(...plain(text.slice(last), stats));
  return out;
}

// paragraph: simple lines stay on separate rows (agents often write that way)
function para(lines, stats) {
  const kids = [];
  lines.forEach((l, i) => {
    if (i) kids.push(el("br"));
    kids.push(...inline(l, stats));
  });
  return el("p", {}, kids);
}

function diffLine(l) {
  const cls = l[0] === "+" ? "diff-add" : l[0] === "-" ? "diff-del" : "diff-ctx";
  return el("div", { class: `diff-line ${cls}` }, l);
}

const LIST = /^\s*([-*]|\d+[.)])\s+(.*)$/;
const DIFF = /^[+-](\s|$)/;

// renderMarkdown returns a <div class="md"> with the formatted text.
export function renderMarkdown(text, stats) {
  const root = el("div", { class: "md" });
  const lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }

    // ``` ... ``` block
    if (/^\s*```/.test(line)) {
      const tag = (/^\s*```\s*([\w#+.-]*)/.exec(line)[1] || "").toLowerCase(); // ```php -> "php"
      const body = [];
      i++;
      while (i < lines.length && !/^\s*```/.test(lines[i])) body.push(lines[i++]);
      i++; // the closing ``` (or the end of the text)
      const opens = openTargets(body.join("\n"));
      if (opens) {
        root.append(el("p", {}, opens.flatMap((t, n) => (n ? [el("br"), openNode(t)] : [openNode(t)]))));
        continue;
      }
      if (!isDiffBlock(tag, body)) {
        // the code is colored by the label (```php, ```ts); without a label, guessed
        const code = el("code", {});
        highlightInto(code, body.join("\n"), tag ? (languageFor("x." + tag) || tag) : null);
        root.append(codeBlock(el("pre", { class: "md-pre" }, code), body.join("\n")));
        continue;
      }
      root.append(codeBlock(el("pre", { class: "md-pre diff" }, body.map(diffLine)), body.join("\n")));
      continue;
    }

    // diff lines pasted in the text: a run of "+ "/"- " lines in which at least one "+" appears
    // (otherwise it is an ordinary list with "-")
    if (DIFF.test(line)) {
      let j = i;
      while (j < lines.length && DIFF.test(lines[j])) j++;
      const body = lines.slice(i, j);
      if (body.some((l) => l[0] === "+")) {
        root.append(el("div", { class: "md-pre diff" }, body.map(diffLine)));
        i = j;
        continue;
      }
    }

    const h = /^(#{1,6})\s+(.*)$/.exec(line);
    if (h) {
      root.append(el("p", { class: "md-h" }, inline(h[2], stats)));
      i++;
      continue;
    }

    const table = tableAt(lines, i);
    if (table) {
      const cell = (tag) => (c, n) => el(tag, { class: table.align[n] === "left" ? null : `to-${table.align[n]}` }, inline(c, stats));
      root.append(el("div", { class: "md-table" }, el("table", {},
        el("thead", {}, el("tr", {}, table.head.map(cell("th")))),
        el("tbody", {}, table.rows.map((r) => el("tr", {}, r.map(cell("td"))))))));
      i = table.next;
      continue;
    }

    if (LIST.test(line)) {
      const ordered = /^\s*\d/.test(line);
      const start = ordered ? parseInt(line, 10) : null; // "2." stays 2, does not become 1
      const items = [];
      while (i < lines.length && lines[i].trim()) {
        const m = LIST.exec(lines[i]);
        if (m && (/^\d/.test(m[1]) === ordered)) items.push([m[2]]);
        else if (m || tableAt(lines, i)) break; // another kind of list: a new block starts
        else if (items.length) items[items.length - 1].push(lines[i].trim()); // the continuation of the item
        i++;
      }
      root.append(el(ordered ? "ol" : "ul", { start: start > 1 ? start : null }, items.map((it) => el("li", {}, para(it, stats)))));
      continue;
    }

    const body = [];
    while (i < lines.length && lines[i].trim() && !LIST.test(lines[i]) && !/^\s*```/.test(lines[i])
      && !/^#{1,6}\s/.test(lines[i]) && !DIFF.test(lines[i]) && !tableAt(lines, i)) body.push(lines[i++]);
    if (!body.length) body.push(lines[i++]); // line "+ x" without a pair: stays text
    root.append(para(body, stats));
  }
  return root;
}

// changeStats: Map path -> { added, removed, kind, path, open? } from the /changes response
// (the same file from several runs is summed up). onOpen(path), if given, makes the label clickable.
export function changeStats(data, onOpen) {
  const stats = new Map();
  for (const run of data?.runs || []) {
    for (const f of run.files || []) {
      const s = stats.get(f.path) || { added: 0, removed: 0, kind: f.kind, path: f.path, open: onOpen ? () => onOpen(f.path) : null };
      s.added += f.added;
      s.removed += f.removed;
      if (f.kind === "create") s.kind = "create";
      stats.set(f.path, s);
    }
  }
  return stats;
}

// fileLabel: `path` +N −M; with s.open, clickable (opens the file modal)
function fileLabel(code, s) {
  if (!s.open) return el("span", { class: "md-file" }, el("code", {}, code), statBadge(s));
  return el("span", { class: "md-file md-file-link", role: "button", tabindex: "0", title: "View file",
    onclick: () => s.open(), onkeydown: (e) => { if (e.key === "Enter") s.open(); } }, el("code", {}, code), statBadge(s));
}

// codeBlock: the code block with the Copy button (copies the raw text, not the colored one).
export function codeBlock(pre, raw) {
  const btn = el("button", { type: "button", class: "copy-code", "aria-label": "Copy code" }, "Copy");
  btn.addEventListener("click", async (e) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(raw);
    } catch {
      // without the Clipboard API (insecure context): selection + execCommand
      const ta = el("textarea", { class: "copy-buffer", readonly: true });
      ta.value = raw;
      document.body.append(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
    }
    btn.textContent = "Copied";
    btn.classList.add("done");
    setTimeout(() => { btn.textContent = "Copy"; btn.classList.remove("done"); }, 1500);
  });
  return el("div", { class: "code-wrap" }, pre, btn);
}

// userText: the text of a user message. It stays plain text (not markdown), only the ``` blocks
// become colored code, so a pasted snippet reads well.
export function userText(text) {
  const parts = text.split(/^\s*```[^\n]*$/m);
  if (parts.length < 3) { const frag = document.createDocumentFragment(); frag.append(...userLine(text)); return frag; }
  const frag = document.createDocumentFragment();
  const tags = [...text.matchAll(/^\s*```([^\n]*)$/gm)].map((m) => m[1].trim());
  parts.forEach((part, i) => {
    const inCode = i % 2 === 1 && i < parts.length - 1; // an unclosed ``` stays text
    if (!inCode) {
      const t = part.replace(/^\n|\n$/g, "");
      if (t) frag.append(...userLine(t));
      return;
    }
    const tag = tags[i - 1] || "";
    const code = el("code", {});
    const raw = part.replace(/^\n|\n$/g, "");
    highlightInto(code, raw, tag ? (languageFor("x." + tag) || tag) : null);
    frag.append(codeBlock(el("pre", { class: "md-pre" }, code), raw));
  });
  return frag;
}

// collapsible: a long block (pasted code, long message) is shown collapsed to `lines` lines, with "Show all"
// / "Show less" under it. total = how many lines it really has (for the label).
export function collapsible(node, lines, total) {
  node.classList.add("fold");
  node.style.setProperty("--fold-lines", lines);
  const btn = el("button", { type: "button", class: "fold-toggle" });
  const paint = () => {
    const open = node.classList.contains("open");
    btn.textContent = open ? "Show less" : `Show all · ${total} lines`;
    btn.setAttribute("aria-expanded", String(open));
  };
  btn.addEventListener("click", () => { node.classList.toggle("open"); paint(); });
  paint();
  return el("div", { class: "fold-wrap" }, node, btn);
}
