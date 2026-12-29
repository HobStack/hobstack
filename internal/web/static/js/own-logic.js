// own-logic.js: what the assistant's settings say about one of its skills or MCP servers (GET /api/assistant/library).
// Pure, tested in scripts/jstest/own.test.mjs.

// missingKeys: the keys the server cannot work without
export const missingKeys = (it) => (it.secrets || []).filter((s) => !s.set && !s.global).map((s) => s.name);

// changingTools: the tools that change something (or do not say), the ones the user can allow
export const changingTools = (it) => (it.tools || []).filter((t) => !t.reads);

// ownState: the line under an item that is on: {text, tone: "" | "wait" | "bad"}, null = nothing to say
export function ownState(it) {
  if (!it.on || it.kind !== "mcp") return null;
  const missing = missingKeys(it);
  if (missing.length) return { text: missing.length > 1 ? "Needs its keys" : "Needs its key", tone: "wait" };
  if (it.signIn && !it.signIn.connected) return { text: "Needs a sign-in", tone: "wait" };
  if (it.toolsError) return { text: it.toolsError, tone: "bad" };
  if (!it.checked) return { text: "Reading its tools…", tone: "" };
  const all = it.tools || [], usable = all.filter((t) => t.reads || t.allowed).length;
  if (!all.length) return { text: "It has no tools", tone: "wait" };
  const only = all.some((t) => t.allowed) ? "" : "Only reads · ";
  return { text: `${only}${usable} of ${all.length} ${all.length === 1 ? "tool" : "tools"}`, tone: "" };
}

// ownSections: the servers, then the skills; its own first, then what is on, then by name
export function ownSections(items) {
  const rank = (it) => (it.own ? 0 : it.on ? 1 : 2);
  const of = (kind) => items.filter((it) => it.kind === kind).sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
  return { mcp: of("mcp"), skill: of("skill") };
}
