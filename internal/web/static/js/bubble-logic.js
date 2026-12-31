// bubble-logic.js: what the speech bubble beside the desktop icon says and when (float.js). Pure, tested in
// scripts/jstest/bubble.test.mjs. While the user has something unread from the assistant it speaks at most three times:
// when it arrives, after 10 minutes, after an hour.
export const STAGES = [0, 10 * 60_000, 60 * 60_000];
export const MAX_LINE = 60; // characters the bubble has room for

export const PHRASES = {
  // it has just written
  fresh: ["I have something for you", "Psst… got a minute?", "Ding! Fresh answer", "Guess who's done?", "You'll want to see this", "Ta-da!",
    "Hot off the press", "Your answer is served", "Special delivery!", "Plot twist: I'm done", "Good news? Come and see", "That was fast, right?",
    "Tiny message, big energy", "Done. High five?", "Beep boop. Human needed", "I cooked. Come taste", "Mission accomplished",
    "Fresh out of the terminal", "Your wish, my commit", "Knock knock. Results", "Nailed it. I think"],
  // some time went by
  wait: ["Not even a \"seen\"?", "Still here. Still smiling", "I'll just… wait here", "It's getting cold, you know", "Was it something I said?",
    "I typed that with love", "Knock knock. It's me", "My answer misses you", "Hello? Is this thing on?", "No rush. Okay, a little rush",
    "I can see your cursor, you know", "You moved the mouse. I saw that", "Just checking you're still there", "Coffee break? Bring me one",
    "I rehearsed this answer", "Three dots. That's all I want", "Buffering… you", "I'm on my best behavior here", "Poke",
    "Your turn. It's been your turn", "I'm cute AND informative"],
  // a long time
  long: ["Left on unread. Classic", "I've named the dust on this message", "Should I send a pigeon?", "I'm not crying, it's a pixel",
    "Blink twice if you're busy", "Fine. I'll talk to the cursor", "I had hopes. And an answer", "So this is how it ends", "I've started a diary",
    "Remember me? Cute, ignored", "I've read it myself. Twice", "Plants get more attention", "Seasons change. I'm still here",
    "Telling the other agents about this", "404: human not found", "git blame says it's you", "I've achieved inner peace. Almost",
    "Even the linter talks to me more"],
  // a change waits for Apply
  ask: ["I need a yes. Or a no. Anything", "One click. That's all I ask", "Your move, boss", "I can't press it myself. I tried",
    "Yes, no, or rock-paper-scissors?", "The button is lonely", "Say the word and I'm on it", "Approve me like one of your PRs", "Heads or tails?",
    "To apply or not to apply", "I'm holding the door here"],
  // something went wrong
  bad: ["So… funny story", "Don't be mad", "It wasn't me. Okay, it was me", "We need to talk", "Well, that didn't compile", "I have news. Sit down first"],
  late: ["It can wait. Go to sleep", "Still up? Me too"],
  weekend: ["It's the weekend. I'll be brief"],
  off: ["Read it tomorrow. I won't tell", "Shouldn't you be on a couch?", "Tomorrow-you can handle this"], // late or on a weekend
};

// noticeLine: what the leads told the user: the news itself, or who has some
export function noticeLine(notices) {
  if (notices.length === 1) return notices[0].own ? notices[0].text : `${notices[0].agentName}: ${notices[0].text}`; // own = the assistant's reminder
  const names = [...new Set(notices.map((n) => n.agentName))];
  return `${notices.length} messages: ${names.slice(0, 3).join(", ")}${names.length > 3 ? "…" : ""}`;
}

// fadeMs: how long a lead's words stay in the bubble, 5 to 10 seconds: time to read them
export const fadeMs = (line) => Math.min(10_000, 5000 + [...line].length * 40);

// goTo: where a click on the desktop icon or on its words leads: to what it says now, so nothing has to be looked for.
// lead = the bubble holds a lead's words. "" = it has nothing to say; "#/quick" = only something to read: the small window.
export function goTo({ notices = [], status = {}, lead = false }) {
  const own = status.unread && status.nudge;
  if (notices.length && (lead || !own)) return `#/p/${notices[0].projectId}/chat/${notices[0].agentId}`;
  if (!own) return status.unread || status.error ? "#/kai" : "";
  if (own.say) return "#/quick";
  return own.card ? `#/kai/ideas/${own.card}` : own.ask || own.bad ? "#/kai" : "#/quick";
}

// stageAt: the last stage an unread message of this age has reached
export const stageAt = (age) => STAGES.findLastIndex((from) => age >= from);
// nextIn: ms until the next stage, 0 = there is none
export const nextIn = (age) => { const next = STAGES.find((from) => from > age); return next ? next - age : 0; };

// phrasesFor: the ready-made lines that fit. nudge = {ask, bad} (assistant Status.nudge), now = a Date in local time
export function phrasesFor(nudge, stage, now) {
  if (nudge.ask) return PHRASES.ask;
  if (stage <= 0) return nudge.bad ? PHRASES.bad : PHRASES.fresh;
  const late = now.getHours() >= 22 || now.getHours() < 6, weekend = now.getDay() === 0 || now.getDay() === 6;
  if (stage === 1 && (late || weekend)) return [...PHRASES.off, ...(late ? PHRASES.late : []), ...(weekend ? PHRASES.weekend : [])];
  return stage === 1 ? PHRASES.wait : PHRASES.long;
}

// lineFor: what it says now. own = the lines the assistant wrote itself come first (Assistant settings); recent = the last
// lines shown, which are not said again while there are others.
export function lineFor(nudge, stage, { own = false, now = new Date(), recent = [], random = Math.random } = {}) {
  const mine = own ? nudge.lines?.[Math.max(0, stage)] : "";
  if (mine) return [...mine].slice(0, MAX_LINE).join("");
  const all = phrasesFor(nudge, stage, now), fresh = all.filter((p) => !recent.includes(p));
  const from = fresh.length ? fresh : all;
  return from[Math.floor(random() * from.length)];
}
