---
name: debugging
description: Use for any bug, failing test, failing build or unexpected behavior, before changing code to fix it. Finds the root cause first.
---

# Debugging

**No fix before you know the cause.** A fix that hides the symptom leaves the bug and adds another. This holds for the
simple ones too: they have a cause as well, and finding it is quick.

## 1. Find where it breaks

1. Read the whole error: message, stack trace, file and line. The answer is often in it.
2. Reproduce it with exact steps or a command. If you cannot, gather more facts (logs, input, versions); do not guess.
3. Look at what changed: git log, git diff, dependencies, configuration, environment.
4. With several layers (page, API, service, database), check what goes in and what comes out at each one, once, and see
   which layer breaks it. Remove what you added to look.
5. Follow the wrong value back: where does it come from, who passed it, who passed it to them, until its source.

## 2. Compare

Find similar code in the project that works. Read it whole and list every difference, also the ones that "cannot matter".

## 3. Test one idea

- Say it: "the cause is X, because Y".
- Make the smallest change or check that would show it true or false. One at a time.
- Wrong? Take the change back and form a new idea from what you learned. Do not add another fix on top.

## 4. Fix it

1. Write a test (or a small script) that shows the bug and watch it fail for this reason.
2. Fix the source, not the place where it shows. Only that: no other improvements on the way.
3. Run that test, then the ones around it, then the original steps.
4. Look for the same mistake elsewhere in the project; fix or report it.

**Three fixes that did not work:** stop. The design is probably the problem, not the detail. Write what you tried and what
each try showed, and take it to your lead or the user (ask_user) with the options you see. With Full autonomy, choose the
option yourself and say so in the report.

**Not the code after all** (timing, another service, the machine): say what you checked and how you know, then handle it
properly: a clear error, a retry, a time limit. Wait for a condition, never for a fixed number of seconds.

## Stop when you think

"Just try changing this", "it is probably X", "a quick fix now, the cause later", "one more try" after two failed ones,
"I will change these three things and run the tests". Each means: back to step 1.

In the report: the cause in one sentence, what you changed, and how you know it is fixed.

---
Adapted for HobStack from "systematic-debugging" in Superpowers by Jesse Vincent (MIT, see LICENSE): https://github.com/obra/superpowers
