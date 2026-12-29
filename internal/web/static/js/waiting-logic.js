// waiting-logic.js: the texts for a task that waits on linked projects (task.waitingOn from GET /api/projects/{id}:
// the work requests it sent with request_project_work and still waits for). Tested in scripts/jstest/waiting-logic.test.mjs.

// waitingLine: the card's status line ("Waiting on Backend", "Waiting on Backend, Billing"); "" = waits on nothing.
// afterLine: a queued task that waits for others of its project (task.after: ids); tasks = the project's list, without the deleted ones
export function afterLine(t, tasks) {
  if (t.status !== "queued" || !t.after?.length) return "";
  const open = (tasks || []).filter((x) => x.status !== "done" && t.after.includes(x.id)).map((x) => `T-${x.number}`);
  return open.length ? `Starts after ${open.join(", ")}` : "";
}

export function waitingLine(waitingOn) {
  const names = [...new Set((waitingOn || []).map((w) => w.projectName).filter(Boolean))];
  return names.length ? `Waiting on ${names.join(", ")}` : "";
}

// waitingTag: one request as a card tag. text: "⇢ Backend · T-12"; title: the details; href: the task there
// ("" while the request waits for the user's approval in that project, which then opens its board).
export function waitingTag(w) {
  const pending = w.status === "pending";
  const where = w.taskRef ? ` · ${w.taskRef}` : "";
  const text = `⇢ ${w.projectName}${pending ? " · approval" : where}`;
  const state = pending
    ? `waiting for the user's approval in ${w.projectName}`
    : `${w.taskRef || "a task"} in ${w.projectName}${w.agentName ? `, with ${w.agentName}` : ""}${w.taskStatus ? ` (${statusLabel(w.taskStatus)})` : ""}`;
  const href = w.taskId ? `#/p/${w.projectId}/tasks/${w.taskId}` : `#/p/${w.projectId}`;
  return { text, title: `${w.ref}: ${state}. This task continues when it is delivered.`, href, pending };
}

const LABELS = { queued: "Queued", in_progress: "In progress", review: "Review", blocked: "Blocked", done: "Done" };
function statusLabel(s) { return LABELS[s] || s; }
