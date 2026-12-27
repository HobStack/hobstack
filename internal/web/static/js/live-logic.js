// Pure helpers for the live run view (Claude stream-json and OpenCode JSON).

export function toolName(name) {
  return String(name || "").replace(/^mcp__team__/, "team: ").replace(/^team_/, "team: ");
}

// liveTool: the last tool of a live event, for the "is working · Edit file" label.
export function liveTool(ev) {
  if (ev?.type === "assistant") {
    return (ev.message?.content || []).filter((b) => b.type === "tool_use").pop() || null;
  }
  if (ev?.type === "tool_use" && ev.part) {
    return { name: ev.part.tool || ev.part.name, input: ev.part.state?.input || ev.part.input || {} };
  }
  return null;
}
