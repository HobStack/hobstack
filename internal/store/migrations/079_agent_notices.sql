-- What a lead tells the user now (notify_user): one per agent, the newest; the row goes when the user opens its chat.
CREATE TABLE IF NOT EXISTS agent_notices (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  agent_id   INTEGER NOT NULL UNIQUE REFERENCES agents(id) ON DELETE CASCADE,
  text       TEXT NOT NULL,
  created_at TEXT NOT NULL
);
