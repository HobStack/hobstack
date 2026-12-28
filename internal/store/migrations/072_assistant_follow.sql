-- The run that received a message, and the run that created or took a task: how HobStack's assistant finds the work that
-- came from a message it sent ("" = unknown, from before this version).
ALTER TABLE messages ADD COLUMN taken_run TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN origin_run TEXT NOT NULL DEFAULT '';
CREATE INDEX tasks_origin_run ON tasks(origin_run) WHERE origin_run != '';

-- What the assistant follows for the user: a task, the message it wrote to an agent, or a whole project.
-- seen: JSON of the state at the last look (assistant/follow_state.go); exchanges: what it did by itself since the user's
-- last word.
CREATE TABLE assistant_follows (
  id         INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('task', 'message', 'project')),
  agent_id   INTEGER NOT NULL DEFAULT 0, -- message: who got it
  about      TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'ended')),
  seen       TEXT NOT NULL DEFAULT '',
  exchanges  INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  ended_at   TEXT
);
CREATE TABLE assistant_follow_items (
  follow_id INTEGER NOT NULL REFERENCES assistant_follows(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL CHECK (kind IN ('task', 'message')),
  item_id   INTEGER NOT NULL,
  PRIMARY KEY (follow_id, kind, item_id)
);
-- News about a follow, waiting for the assistant's next run. shown: it is already in the chat as a plain row.
CREATE TABLE assistant_events (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  follow_id    INTEGER NOT NULL REFERENCES assistant_follows(id) ON DELETE CASCADE,
  key          TEXT NOT NULL,
  text         TEXT NOT NULL,
  shown        INTEGER NOT NULL DEFAULT 0,
  created_at   TEXT NOT NULL,
  delivered_at TEXT
);
CREATE INDEX assistant_events_waiting ON assistant_events(follow_id) WHERE delivered_at IS NULL;

-- The runs nobody asked for: the last one, how many on wake_day, and the day the limit was told.
ALTER TABLE assistant_state ADD COLUMN wake_day TEXT NOT NULL DEFAULT '';
ALTER TABLE assistant_state ADD COLUMN wake_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assistant_state ADD COLUMN wake_at TEXT NOT NULL DEFAULT '';
ALTER TABLE assistant_state ADD COLUMN wake_told TEXT NOT NULL DEFAULT '';
