// task-actions.js: what the user does to a task from its window or its card, for the pages that show tasks: the project page
// (workspace.js) and Kai's page (kai-task.js).
import { api } from "./api.js";
import { toast } from "./ui.js";
import { confirmDialog } from "./dialog.js";

// taskActions: project() = the project as last read; reload() reads it again; onDeleted() = the deleted tasks changed.
export function taskActions({ project, reload, onDeleted }) {
  // taskAction: accept / unblock / nudge on a task. Returns true if it succeeded.
  async function taskAction(t, what) {
    try {
      await api(`/api/tasks/${t.id}/${what}`, { method: "POST" });
      await reload();
      return true;
    } catch (err) {
      toast(err.message);
      return false;
    }
  }

  // assign: the user moves a waiting or blocked task to another agent
  async function assign(t, agentId) {
    try {
      await api(`/api/tasks/${t.id}/assign`, { method: "POST", body: { agentId } });
      await reload();
      return true;
    } catch (err) { toast(err.message); await reload(); return false; }
  }

  // decide: the user decides a task they created, that arrived after the last stage.
  // feedback is required for send_back (written in the modal). Returns true if it succeeded.
  // answers: the answers to the task's questions ([{ id, choices, other }], from decide.js); Send back
  // needs text or at least one answer.
  async function decide(t, action, feedback = "", answers = []) {
    if (action === "send_back" && !feedback.trim() && !answers.length) {
      toast(`Write what needs to change in T-${t.number}.`);
      return false;
    }
    try {
      await api(`/api/tasks/${t.id}/decide`, { method: "POST", body: { action, feedback, answers } });
      await reload();
      return true;
    } catch (err) { toast(err.message); return false; }
  }

  // deleteTask: deletes (archives) the task with its sub-tasks, after confirmation; toast with Undo.
  // Used by the card menu and by the modal (actions.deleteTask). Returns true if it was deleted.
  async function deleteTask(t) {
    const tasks = project().tasks || [];
    // the sub-tasks in the group, at any depth (the server archives the whole tree)
    const subs = new Set();
    for (let grew = true; grew;) {
      grew = false;
      for (const x of tasks) {
        if (x.id !== t.id && !subs.has(x.id) && (x.parentTaskId === t.id || subs.has(x.parentTaskId))) { subs.add(x.id); grew = true; }
      }
    }
    const ids = new Set([t.id, ...subs]);
    const busy = (project().agents || []).find((a) => ids.has(a.workingTaskId));
    const n = subs.size;
    let msg = `Delete T-${t.number}` + (n ? ` and its ${n} ${n === 1 ? "subtask" : "subtasks"}` : "") +
      `? You can restore ${n ? "them" : "it"} from Deleted.`;
    if (busy) msg += `\n${busy.name} is working on it; the run will be stopped.`;
    if (!(await confirmDialog(msg, { ok: "Delete", danger: true }))) return false;
    try {
      await api(`/api/tasks/${t.id}`, { method: "DELETE" });
    } catch (err) { toast(err.message); return false; }
    toast(`Deleted T-${t.number}`, "ok", { label: "Undo", onClick: async () => {
      try {
        await api(`/api/tasks/${t.id}/restore`, { method: "POST" });
        await reload();
        onDeleted?.();
      } catch (err) { toast(err.message); }
    } });
    await reload();
    onDeleted?.();
    return true;
  }

  // the agents that can take a task: the linked ones; in a stage, only those in the stage
  function assignable(stageId) {
    const p = project();
    const stage = stageId && (p.stages || []).find((s) => s.id === stageId);
    return p.agents.filter((a) => !a.detached && (!stage || stage.agentIds.includes(a.id)));
  }

  // stageName: who a task in review waits on (the assignee's reviewer, otherwise the creator, otherwise the boss)
  // In autonomous mode, a task from the board is decided by the assignee's root (if it is not the assignee itself).
  function stageName(t, who, byId) {
    if (t.byUser && !project().autonomy) return "you";
    if (t.byUser && t.reviewStage !== "reviewer") {
      let root = who;
      for (const seen = new Set(); root?.parentId && !seen.has(root.id);) { seen.add(root.id); root = byId.get(root.parentId) || root; }
      return root && root.id !== who?.id ? root.name : "you";
    }
    const target = t.reviewStage === "reviewer"
      ? byId.get(who?.reviewerId)
      : byId.get(t.creatorId) || byId.get(who?.parentId);
    return target ? target.name : null;
  }

  // waitingOn: the same, for the task's window
  function waitingOn(t) {
    const byId = new Map(project().agents.map((a) => [a.id, a]));
    return stageName(t, byId.get(t.assigneeId), byId);
  }

  return { taskAction, assign, decide, deleteTask, assignable, stageName, waitingOn };
}
