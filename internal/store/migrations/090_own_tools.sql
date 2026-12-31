-- Tools the agents make and repair by themselves.
-- A project whose work is a tool in the Library: the other projects' problems with it come to its team as tasks.
ALTER TABLE projects ADD COLUMN is_tool INTEGER NOT NULL DEFAULT 0;
-- What the user should know before publishing a proposed tool (a JSON list of sentences); empty = its test passed, nothing risky.
ALTER TABLE library_items ADD COLUMN review TEXT NOT NULL DEFAULT '["Not tested"]';
-- A new version of a published tool that waits for the user, because it asks for more than the last one (reasons).
-- A safe one is published at once and has no row here. dir = its files.
CREATE TABLE library_updates (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id     INTEGER NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
  project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  agent_id    INTEGER REFERENCES agents(id) ON DELETE SET NULL,
  task_id     INTEGER REFERENCES tasks(id) ON DELETE SET NULL,
  base        INTEGER NOT NULL,                  -- the version it was made from (library_versions.id)
  description TEXT NOT NULL,
  needs       TEXT NOT NULL DEFAULT '[]',
  secrets     TEXT NOT NULL DEFAULT '[]',
  note        TEXT NOT NULL DEFAULT '',
  reasons     TEXT NOT NULL DEFAULT '[]',
  dir         TEXT NOT NULL,
  created_at  TEXT NOT NULL
);
CREATE UNIQUE INDEX library_updates_item ON library_updates(item_id);
CREATE INDEX library_updates_project ON library_updates(project_id);
