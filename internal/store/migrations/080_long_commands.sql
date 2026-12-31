-- Commands HobStack runs for an agent on a task (run_long_command): the task waits, and the agent is woken at the end.
CREATE TABLE IF NOT EXISTS long_commands (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  task_id    INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  agent_id   INTEGER NOT NULL,
  run_id     TEXT NOT NULL DEFAULT '',             -- the run that asked for it
  command    TEXT NOT NULL,
  label      TEXT NOT NULL,
  plan       TEXT NOT NULL DEFAULT '',             -- what the agent does at the end
  workdir    TEXT NOT NULL,
  status     TEXT NOT NULL DEFAULT 'running',      -- running | ended | stopped | interrupted
  exit_code  INTEGER NOT NULL DEFAULT 0,
  long_ask   TEXT NOT NULL DEFAULT '',             -- after two hours: '' | asked | leave
  started_at TEXT NOT NULL,
  ended_at   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS long_commands_task ON long_commands(task_id);
CREATE INDEX IF NOT EXISTS long_commands_running ON long_commands(project_id) WHERE status = 'running';
