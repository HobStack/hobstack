-- What the assistant suggests by itself, and what it knows about the user.
-- A suggestion or a question is a card (assistant_batches); this row remembers its topic after the card is decided, so the
-- same thing does not come back: later = may come back after two weeks, never = refused for good.
CREATE TABLE IF NOT EXISTS assistant_ideas (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE, -- NULL = not about one project
  kind       TEXT NOT NULL CHECK (kind IN ('idea', 'question')),
  topic      TEXT NOT NULL,
  title      TEXT NOT NULL,
  made_by    TEXT NOT NULL DEFAULT '',                          -- the lead who suggested it; '' = the assistant
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'applied', 'answered', 'later', 'never')),
  created_at TEXT NOT NULL,
  decided_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS assistant_ideas_topic ON assistant_ideas(topic);
CREATE TABLE IF NOT EXISTS assistant_facts (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
  text       TEXT NOT NULL,
  question   TEXT NOT NULL DEFAULT '',                          -- the question it answers, if it was asked
  updated_at TEXT NOT NULL
);
ALTER TABLE assistant_state ADD COLUMN ideas_at TEXT NOT NULL DEFAULT ''; -- its last look for something to suggest
