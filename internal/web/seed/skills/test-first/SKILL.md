---
name: test-first
description: Use when writing or changing behavior in code of a project that has tests (a feature, a bug fix, a refactoring). The test comes first and is seen failing.
---

# Test first

Write the test, watch it fail, write the code that makes it pass. **A test you never saw fail proves nothing:** it may
check the wrong thing, or nothing at all.

## When

For new behavior, bug fixes and changes of behavior. Not for configuration, texts, styling, generated code or a throwaway
trial. If the project has no tests at all, do not bring in a test framework on your own: check your work with a small
script or by running it, and say in the report that there are no tests.

## The steps

1. **Red.** One small test for one behavior, with a name that says it. Use the project's framework, helpers and style: look
   at the tests next to it first.
2. **See it fail.** Run it. It must fail because the behavior is missing, not because of a typo or a missing import. If it
   passes, the behavior already exists or the test is wrong.
3. **Green.** The simplest code that makes it pass. Nothing the test does not ask for.
4. **See it pass**, together with the tests around it.
5. **Clean up** names and repetition with the tests still green. Then the next behavior.

For a bug, the first test reproduces it. For a refactoring, the tests that pin today's behavior come first; add them if
they are missing.

Wrote the code first by mistake? Take it out, write the test, see it fail, put the code back.

## A good test

- **Names the break it catches.** Which mistake in the code would make it fail? No answer, no test.
- **Its expected value is worked out by hand**, never computed with the code it tests.
- **Runs the real code.** Replace only what is slow or outside (network, clock, payment), and never assert on the
  replacement itself.
- **Checks behavior**, not private details, exact wording or a constant's value.
- Covers the cases that hurt: empty, zero, missing, wrong, not allowed, twice.
- Code only tests use stays with the tests.

Trivial code (getters, plain forwarding) and the framework itself need no tests of yours.

Before you finish, imagine a wrong condition, a missing save, an empty return: would a test fail? Then run the project's
whole suite, not only your file. A failure you did not cause goes in the report by name.

---
Adapted for HobStack from "test-driven-development" in Superpowers by Jesse Vincent (MIT, see LICENSE): https://github.com/obra/superpowers
