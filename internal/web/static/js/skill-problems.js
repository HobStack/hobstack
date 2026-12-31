import { el, toast, avatar, kindOf } from "./ui.js";
import { api } from "./api.js";
import { skillActions, skillHint } from "./needs-bell-logic.js";

// skillProblemBox: skills an agent found at odds, or of no use in the project, in "Needs you" (report_skill_problem).
export function skillProblemBox(r, { agent, onDone }) {
  const buttons = skillActions(r).map((a) => el("button", { type: "button", class: `btn small${a.primary ? " primary" : ""}`, onclick: () => act(a) }, a.label));
  async function act(a) {
    for (const b of buttons) b.disabled = true;
    try {
      await api(a.path, { method: "POST", body: a.body });
      await onDone?.();
    } catch (err) {
      for (const b of buttons) b.disabled = false;
      toast(err.message);
    }
  }
  return el("div", { class: "question skill-problem" },
    el("div", { class: "question-head" }, agent ? avatar(agent.name, kindOf(agent), 20) : null, el("strong", {}, r.title)),
    el("p", { class: "question-text" }, r.why),
    el("p", { class: "question-text hint" }, skillHint(r)),
    el("div", { class: "actions" }, ...buttons));
}
