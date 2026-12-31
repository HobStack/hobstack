-- A short message for the user at a set time: from the assistant (agent_id NULL) or a root lead. The row goes when it is told.
CREATE TABLE IF NOT EXISTS reminders (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  agent_id   INTEGER REFERENCES agents(id) ON DELETE CASCADE,
  text       TEXT NOT NULL,
  due_at     TEXT NOT NULL,
  created_at TEXT NOT NULL
);
