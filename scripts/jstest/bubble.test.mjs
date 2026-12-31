// Tests for the desktop icon's speech bubble (bubble-logic.js). Run: node --test scripts/jstest/*.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { PHRASES, STAGES, MAX_LINE, stageAt, nextIn, phrasesFor, lineFor, noticeLine, fadeMs, goTo } from "../../internal/web/static/js/bubble-logic.js";

const noon = new Date(2026, 11, 28, 12), night = new Date(2026, 11, 28, 23), saturday = new Date(2026, 11, 26, 12);

test("the phrases: all different, all short enough for the bubble", () => {
  const all = Object.values(PHRASES).flat();
  assert.equal(new Set(all).size, all.length);
  assert.equal(all.length, 83);
  for (const p of all) assert.ok(p && p.length <= MAX_LINE, p);
});

test("a reminder of the assistant is said as it is", () => {
  assert.equal(noticeLine([{ agentName: "Kai", text: "Call Ana", own: true }]), "Call Ana");
  assert.equal(noticeLine([{ agentName: "Mara", text: "x" }, { agentName: "Kai", text: "Call Ana", own: true }]), "2 messages: Mara, Kai");
});

test("three moments: at once, after 10 minutes, after an hour", () => {
  assert.deepEqual([0, STAGES[1] - 1, STAGES[1], STAGES[2], 9e9].map(stageAt), [0, 0, 1, 2, 2]);
  assert.equal(nextIn(1000), STAGES[1] - 1000);
  assert.equal(nextIn(STAGES[2]), 0);
});

test("the phrases fit the moment", () => {
  assert.equal(phrasesFor({}, 0, noon), PHRASES.fresh);
  assert.equal(phrasesFor({}, 1, noon), PHRASES.wait);
  assert.equal(phrasesFor({}, 2, noon), PHRASES.long);
  assert.equal(phrasesFor({ ask: true }, 1, noon), PHRASES.ask);
  assert.equal(phrasesFor({ bad: true }, 0, noon), PHRASES.bad);
  assert.ok(phrasesFor({}, 1, night).includes("Still up? Me too"));
  assert.ok(!phrasesFor({}, 1, night).includes("It's the weekend. I'll be brief"));
  assert.ok(phrasesFor({}, 1, saturday).includes("It's the weekend. I'll be brief"));
});

test("its own lines first when the user wants them, the ready-made ones when it has none", () => {
  const nudge = { lines: ["Labels: squashed", "Hello?"] };
  assert.equal(lineFor(nudge, 0, { own: true, now: noon }), "Labels: squashed");
  assert.equal(lineFor(nudge, 1, { own: true, now: noon }), "Hello?");
  assert.ok(PHRASES.long.includes(lineFor(nudge, 2, { own: true, now: noon })));
  assert.ok(PHRASES.fresh.includes(lineFor(nudge, 0, { now: noon })));
});

test("it does not repeat itself while it has something else to say", () => {
  const recent = PHRASES.fresh.slice(1);
  assert.equal(lineFor({}, 0, { now: noon, recent }), PHRASES.fresh[0]);
  assert.ok(lineFor({}, 0, { now: noon, recent: PHRASES.fresh }));
});

test("what the leads told: the news itself, or who has some", () => {
  const n = (agentName, text) => ({ agentName, text });
  assert.equal(noticeLine([n("Lead", "The image is ready")]), "Lead: The image is ready");
  assert.equal(noticeLine([n("Lead", "a"), n("Quill", "b")]), "2 messages: Lead, Quill");
});

test("a lead's words go by themselves after 5 to 10 seconds, the longer ones later", () => {
  const short = fadeMs("Lead: done"), long = fadeMs("x".repeat(100));
  assert.ok(short >= 5000 && short < long && long <= 10000, `${short} ${long}`);
  assert.equal(fadeMs("x".repeat(500)), 10000);
});

test("a click on the desktop icon goes where it needs you", () => {
  const notices = [{ projectId: 3, agentId: 7 }, { projectId: 4, agentId: 9 }];
  const own = (nudge) => ({ unread: true, nudge });
  assert.equal(goTo({ notices, status: {} }), "#/p/3/chat/7", "the newest lead's words");
  assert.equal(goTo({ notices, status: own({ ask: true, card: 12 }), lead: true }), "#/p/3/chat/7", "what the bubble says now");
  assert.equal(goTo({ notices, status: own({ ask: true, card: 12 }) }), "#/kai/ideas/12", "a lead's words have gone, its own stand");
  assert.equal(goTo({ status: own({ ask: true }) }), "#/kai", "a change that waits for Apply");
  assert.equal(goTo({ status: own({}) }), "#/quick", "only a message: the small window");
  assert.equal(goTo({ status: own({ say: "Call Ana", ask: true, card: 12 }) }), "#/quick", "a reminder is what it says");
  assert.equal(goTo({ status: { error: "no sign-in" } }), "#/kai");
  assert.equal(goTo({ status: {} }), "", "nothing to say: the click is only a click");
});
