-- What is risky, described in words (store/dangers.go): the built-in descriptions live in code, a row here is a changed
-- mode, or the user's own description (text not empty). project_id 0 = all projects.
CREATE TABLE danger_rules (
  project_id INTEGER NOT NULL,
  key        TEXT NOT NULL,
  text       TEXT NOT NULL DEFAULT '',
  mode       TEXT NOT NULL CHECK (mode IN ('allow', 'ask', 'block')),
  updated_at TEXT NOT NULL,
  PRIMARY KEY (project_id, key)
);
-- the commands the descriptions cover now: only what the user changed stays as an exact command
DELETE FROM command_rules WHERE project_id = 0 AND (
  prefix = 'git push' AND mode = 'allow' OR prefix = 'sudo' AND mode = 'block' OR mode = 'ask' AND prefix IN
  ('git push --force', 'git reset --hard', 'git clean', 'rm -rf', 'docker compose down -v', 'docker volume rm', 'ssh', 'scp', 'rsync', 'brew install'));
-- an access request about a described danger: what the command does, in the agent's words
ALTER TABLE access_requests ADD COLUMN effect TEXT NOT NULL DEFAULT '';
