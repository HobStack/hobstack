-- The tasks that must be Done before this one starts (create_task's after): a JSON list of task ids. It waits in Queued.
ALTER TABLE tasks ADD COLUMN after_ids TEXT NOT NULL DEFAULT '[]';
