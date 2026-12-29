-- Command rules cover what a command does. A plain push no longer asks (only where it still was on Ask for all projects);
-- what can lose work or reach another computer does. A rule the user already has for the same command stays.
UPDATE command_rules SET mode = 'allow', updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
  WHERE project_id = 0 AND prefix = 'git push' AND mode = 'ask';
INSERT OR IGNORE INTO command_rules (project_id, prefix, mode, updated_at) VALUES
  (0, 'git push --force', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'git reset --hard', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'git clean', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'docker compose down -v', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'docker volume rm', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'php artisan migrate:fresh', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'php artisan db:wipe', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'ssh', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'scp', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  (0, 'rsync', 'ask', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'));
