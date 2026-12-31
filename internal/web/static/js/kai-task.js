// kai-task.js: a task's window over Kai's page (#/kai/p/<project>/tasks/<task>): the same window as on the board
// (task-modal.js), with its project read and kept fresh here, since the project's page is not open.
import { api } from "./api.js";
import { toast } from "./ui.js";
import { openStream } from "./sse.js";
import { setAgentNames } from "./md.js";
import { taskModal } from "./task-modal.js";
import { taskActions } from "./task-actions.js";
import { openChatNext, agentChat } from "./workspace.js";

// events of the project that change nothing in a task's window
const OTHER = new Set(["brainstorm", "memory", "hooks", "hook_run", "map", "devstate", "appearance", "files"]);

// kaiTask: onClose() = the user closed the window (the caller changes the address).
// Returns { show({ projectId, taskId } | null), destroy() }.
export function kaiTask({ onClose }) {
  let modal = null, project = null, info = null, stream = null, timer = null;
  let seq = 0; // a slow answer does not open a window that is no longer wanted

  async function reload() {
    if (!project) return;
    const my = seq, id = project.id;
    try {
      const p = await api(`/api/projects/${id}`);
      if (project?.id !== id) return;
      setProject(p);
      if (my === seq) modal?.refresh(p);
    } catch (err) { toast(err.message); }
  }
  function setProject(p) {
    project = p;
    setAgentNames(p.agents.map((a) => a.name)); // bold in the window, as on the project's page
  }
  const later = () => { clearTimeout(timer); timer = setTimeout(reload, 150); };

  function leave() { // the project's stream and data
    stream?.close();
    clearTimeout(timer);
    stream = null;
    if (project) setAgentNames([]);
    project = null;
  }

  const actions = {
    ...taskActions({ project: () => project, reload }),
    onDecided: onClose, // back to the chat
    // these two show in the project: its chat, its Run history
    watchAgent: (agentId) => { openChatNext(project.id, agentId); location.hash = agentChat(project.id, agentId); },
    openRecurring: (rec) => { location.hash = `#/p/${project.id}/tasks/recurring/${rec.id}`; },
  };

  async function show(target) {
    if (target && modal && modal.taskId === target.taskId && project?.id === target.projectId) return;
    const my = ++seq;
    // a link from Flow moves the window to another task: it stays on Flow, with the steps expanded
    const keep = target && modal?.tab() === "flow" ? { initialTab: "flow", flowOpen: modal.flowOpen } : {};
    modal?.destroy();
    modal = null;
    if (!target) { leave(); return; }
    if (project?.id !== target.projectId) {
      leave();
      try {
        const [p, i] = await Promise.all([api(`/api/projects/${target.projectId}`), info || api("/api/info")]);
        if (my !== seq) return;
        info = i;
        setProject(p);
      } catch (err) {
        if (my === seq) { toast(err.message); onClose(); }
        return;
      }
      stream = openStream(`/api/projects/${target.projectId}/events`, {
        onResync: later,
        onEvent: (ev) => {
          if (ev.type === "hook") {
            if (Number(ev.data?.taskId) === modal?.taskId) modal.refreshHooks?.();
            if (ev.data?.chunk) return;
          }
          if (!OTHER.has(ev.type)) later();
        },
      });
    }
    modal = taskModal({ projectId: target.projectId, taskId: target.taskId, project, info, onClose, actions, ...keep });
  }

  return { show, destroy: () => show(null) };
}
