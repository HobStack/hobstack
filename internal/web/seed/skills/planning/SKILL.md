---
name: planning
description: Use before splitting work into tasks, before a change that touches several parts, or when the user asks for a plan. Turns a request into the fewest clear tasks that together do all of it.
---

# Planning

A plan is the set of decisions the one who does the work cannot make alone. It is good when each task can be done by
someone who sees only that task, and all of them together do everything that was asked, with nothing on top.

## 1. Know what is asked

- Say to yourself in one sentence what will be different for the user when it is done.
- Read the project memory and the code the change touches until you can say how it works today and which files change.
  Never plan on a guess about the code.
- If something is open and its answer would change what gets built, ask it before creating tasks (ask_user, with options
  and the one you would pick). Everything else you decide yourself and write down. With Full autonomy you decide all of it.

## 2. Choose the size

Start from one task. Split only for one of these reasons:

- the parts are independent and can really run at the same time;
- they need different agents;
- a part must be decided or accepted before the rest makes sense.

The steps of one change (the code, its tests, its docs) are one task, however large. Two tasks that change the same files
are usually one task. If several separate features were asked for, plan them apart.

## 3. Settle what the tasks share

Agents do not see each other's tasks. Before you write them, decide what two or more of them need: names of routes,
fields, functions, events; the shape of the data; who owns which file. Write the same exact values in each task that
uses them.

## 4. Write each task

- **title** and **goal**: the result, not the activity.
- **done_when**: checks someone can run or see ("the export has one row per invoice"), never "works well" or "is tested".
- **description**: how it works today and where (files), what to change, the shared values from step 3, the decisions
  taken, the cases that are easy to miss (empty, wrong input, no permission, already done), and what is not part of it.
  Say what and why; leave the code to the one who writes it.
- **after**: the tasks whose result it needs or whose files it changes. Leave it out when they can run together.

No "TBD", "handle edge cases" or "as discussed": a line that decides nothing is a question left for later.

## 5. Check the plan before creating anything

1. Go through the request point by point: which task does it? A point with no task is a gap.
2. Go through the tasks: which point does it serve? A task with no point goes out.
3. Do names and values match between tasks? Do two tasks without `after` change the same file?
4. Could one agent do two of them in one go just as well? Then make them one.

Then create the tasks, all of them, in order. If the user asked only for a plan, or to see it first, write it in the chat
as a short list (each task: result, who, after what) and create nothing until they agree.

## Planning your own task

When the task you were given is larger than one change, do steps 1 and 5 in your head, then work in small steps that each
leave the project working. Do not write plan files in the project unless they were asked for.

---
Adapted for HobStack from "writing-plans" and "brainstorming" in Superpowers by Jesse Vincent (MIT, see LICENSE): https://github.com/obra/superpowers
