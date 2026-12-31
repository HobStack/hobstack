// Pure logic of the Memory tab (memory.js): the Rules | Code split and the code notes' labels.
// Tested in scripts/jstest/memory.test.mjs.

// byKind: the rows of one kind ("rule" or "code"); a row with no kind is a rule
export function byKind(rows, kind) {
  return (rows || []).filter((m) => (m.kind || "rule") === kind);
}

export function kindCounts(rows) {
  return { rule: byKind(rows, "rule").length, code: byKind(rows, "code").length };
}

// pathSummary: "a/b.go +2" (the first path and how many more); "" for none
export function pathSummary(labels) {
  const l = labels || [];
  if (!l.length) return "";
  return l.length === 1 ? l[0] : `${l[0]} +${l.length - 1}`;
}

// staleText: the amber badge of a code note ("3 changes since", "path missing"); "" when it is up to date
export function staleText(stale) {
  if (!stale) return "";
  if ((stale.missingLabels || stale.missing || []).length) return "path missing";
  const n = (stale.tasks || []).length;
  return n ? `${n} ${n === 1 ? "change" : "changes"} since` : "";
}

// mapSummary: the tail of "Last mapped <ago> · ..." from the last init run
export function mapSummary(last) {
  return `$${Number(last.costUsd || 0).toFixed(2)} · ${last.added} added, ${last.updated} updated, ${last.forgotten} removed`;
}

// tidyText: what "Tidy up" asks the root lead, in its chat: total rules, of which fits are in the agents' list.
export function tidyText(total, fits) {
  return `Tidy up the project memory. It has ${total} rules and only about ${fits} fit in the list every agent gets.\n` +
    `Get them all with mcp__team__search_memory and the query "*". Then merge the ones that say the same thing, make long ` +
    `summaries one short line (details go in the text), and forget what is outdated or was true only for a task that is done. ` +
    `Read an entry in full before you change it. Keep every rule that still holds, and any you are not sure about. ` +
    `Leave locked entries and code notes alone.\n` +
    `At the end tell me in a few lines what you merged, shortened and removed.`;
}
