-- Git events in project hooks: a branch (or tag) pattern and a folder per rule; hook runs without a task
-- (the git bar's push, new commits / tags on the remote); the refs last seen on each checkout's remote.
ALTER TABLE project_hooks ADD COLUMN branch TEXT NOT NULL DEFAULT '';
-- no FK: a folder removed from the project leaves the id, and the rule then matches nothing
ALTER TABLE project_hooks ADD COLUMN folder_id INTEGER;
-- an agent's request for a git rule carries the same filters (the user approves exactly them)
ALTER TABLE hook_requests ADD COLUMN branch TEXT NOT NULL DEFAULT '';
ALTER TABLE hook_requests ADD COLUMN folder_id INTEGER;

CREATE TABLE hook_runs_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  task_id INTEGER REFERENCES tasks(id) ON DELETE CASCADE,
  hook_id INTEGER NOT NULL,
  hook_name TEXT NOT NULL,
  event TEXT NOT NULL,
  from_col TEXT NOT NULL DEFAULT '',
  to_col TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  exit_code INTEGER,
  output TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL,
  ended_at TEXT,
  folder TEXT NOT NULL DEFAULT '',
  branch TEXT NOT NULL DEFAULT '');
INSERT INTO hook_runs_new (id, project_id, task_id, hook_id, hook_name, event, from_col, to_col, status, exit_code, output, started_at, ended_at)
  SELECT id, project_id, task_id, hook_id, hook_name, event, from_col, to_col, status, exit_code, output, started_at, ended_at FROM hook_runs;
DROP TABLE hook_runs;
ALTER TABLE hook_runs_new RENAME TO hook_runs;
CREATE INDEX hook_runs_task ON hook_runs(task_id, id);
CREATE INDEX hook_runs_hook ON hook_runs(hook_id, id);

CREATE TABLE git_seen (
  checkout TEXT NOT NULL,
  ref TEXT NOT NULL,
  sha TEXT NOT NULL,
  PRIMARY KEY (checkout, ref));
-- a row per checkout that was recorded at least once (recorded and empty differs from never recorded)
CREATE TABLE git_seen_checkouts (checkout TEXT PRIMARY KEY);
