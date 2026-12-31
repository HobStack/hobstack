-- The assistant also follows messages it sent to a lead on another computer (machine_id = the machine in app.json; project_id
-- and agent_id are then that computer's). So project_id can no longer reference projects: the three tables are rebuilt (their
-- rows kept) and DeleteProject deletes its follows itself. remote: JSON, the names and how it stood at the last look
-- (assistant/far.go).
CREATE TABLE assistant_follows_new (
  id         INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  machine_id TEXT NOT NULL DEFAULT '',
  remote     TEXT NOT NULL DEFAULT '',
  kind       TEXT NOT NULL CHECK (kind IN ('task', 'message', 'project')),
  agent_id   INTEGER NOT NULL DEFAULT 0,
  about      TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'ended')),
  seen       TEXT NOT NULL DEFAULT '',
  exchanges  INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  ended_at   TEXT
);
INSERT INTO assistant_follows_new (id, project_id, kind, agent_id, about, status, seen, exchanges, created_at, ended_at)
  SELECT id, project_id, kind, agent_id, about, status, seen, exchanges, created_at, ended_at FROM assistant_follows;
CREATE TABLE assistant_follow_items_new (
  follow_id INTEGER NOT NULL REFERENCES assistant_follows_new(id) ON DELETE CASCADE,
  kind      TEXT NOT NULL CHECK (kind IN ('task', 'message')),
  item_id   INTEGER NOT NULL,
  PRIMARY KEY (follow_id, kind, item_id)
);
INSERT INTO assistant_follow_items_new SELECT follow_id, kind, item_id FROM assistant_follow_items;
CREATE TABLE assistant_events_new (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  follow_id    INTEGER NOT NULL REFERENCES assistant_follows_new(id) ON DELETE CASCADE,
  key          TEXT NOT NULL,
  text         TEXT NOT NULL,
  shown        INTEGER NOT NULL DEFAULT 0,
  created_at   TEXT NOT NULL,
  delivered_at TEXT
);
INSERT INTO assistant_events_new (id, follow_id, key, text, shown, created_at, delivered_at)
  SELECT id, follow_id, key, text, shown, created_at, delivered_at FROM assistant_events;
DROP TABLE assistant_events;
DROP TABLE assistant_follow_items;
DROP TABLE assistant_follows;
ALTER TABLE assistant_follows_new RENAME TO assistant_follows;
ALTER TABLE assistant_follow_items_new RENAME TO assistant_follow_items;
ALTER TABLE assistant_events_new RENAME TO assistant_events;
CREATE INDEX assistant_events_waiting ON assistant_events(follow_id) WHERE delivered_at IS NULL;
