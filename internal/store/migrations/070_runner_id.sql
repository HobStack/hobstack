-- Multi-provider runners: the project picks Claude Code or OpenCode; an agent may override.
-- Sessions never resume across runners (session_runner).
ALTER TABLE projects ADD COLUMN runner_id TEXT NOT NULL DEFAULT 'claude';
ALTER TABLE agents ADD COLUMN runner_id TEXT;
ALTER TABLE agents ADD COLUMN session_runner TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN runner_id TEXT NOT NULL DEFAULT 'claude';
ALTER TABLE task_sessions ADD COLUMN session_runner TEXT NOT NULL DEFAULT 'claude';
ALTER TABLE brainstorm_sessions ADD COLUMN session_runner TEXT NOT NULL DEFAULT 'claude';
