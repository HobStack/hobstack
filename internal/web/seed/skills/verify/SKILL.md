---
name: verify
description: Use before saying that work is done, fixed or passing, before report_done, before a commit, and before accepting someone else's work. Evidence first, then the claim.
---

# Verify

**Say only what you have just seen.** If you did not run the check after your last change, you do not know that it passes.

## Before a claim

1. What would prove it? A command, a page, a file.
2. Run all of it, now, after the last change.
3. Read the whole output: exit code, number of failures, warnings.
4. Does it prove exactly this claim? If not, say what is true instead.

| Claim | Proof | Not enough |
|-------|-------|------------|
| Tests pass | the suite's output, 0 failures | an earlier run, only your file |
| It builds | the build command, exit 0 | the linter passed |
| The bug is fixed | the original steps no longer show it | the code changed |
| The test guards the bug | it fails without the fix | it passes once |
| The page looks right | you opened it or took a screenshot | the CSS looks right |
| Everything asked is done | each point of the task checked, one by one | the tests pass |

## Before report_done

- Go through Done when and the description point by point; look at each one in the result, not in your memory.
- Look at your own diff: leftovers, debug output, files you did not mean to change.
- `met` has only the points you checked. `verified` says what you ran and what came out ("42 tests, 0 failed").
  What you could not check goes in `not_done`, with the reason: that is a good report, not a bad one.

## Before accepting work

A report is a claim, not a proof. Read the changed files, compare them with what you asked for, and run the check that
matters most. Something missing goes back with exactly what and where.

"Should work", "probably", "looks fine", "just this once" mean the check has not been run yet.

---
Adapted for HobStack from "verification-before-completion" in Superpowers by Jesse Vincent (MIT, see LICENSE): https://github.com/obra/superpowers
