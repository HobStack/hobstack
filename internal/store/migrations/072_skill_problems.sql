-- A root agent tells the user about skills that do not go together or are of no use in the project (report_skill_problem).
-- skills / stopped: library item ids, JSON lists. status: open, kept (the user wants them so), solved.
CREATE TABLE skill_problems (
  id         INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  agent_id   INTEGER REFERENCES agents(id) ON DELETE SET NULL,
  kind       TEXT NOT NULL CHECK (kind IN ('conflict', 'unused')),
  skills     TEXT NOT NULL,
  stopped    TEXT NOT NULL DEFAULT '[]',
  why        TEXT NOT NULL,
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'kept', 'solved')),
  created_at TEXT NOT NULL,
  decided_at TEXT
);
CREATE INDEX skill_problems_project ON skill_problems(project_id, status);

-- The always-on skills (with their versions) a project's root agent has already checked: it is asked once per change of them.
CREATE TABLE skill_checks (
  project_id INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
  skills     TEXT NOT NULL
);
