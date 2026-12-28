-- held: a task put in Queued that nobody starts before the user approves it (it is stopped too, so every rule for a
-- stopped task holds for it)
ALTER TABLE tasks ADD COLUMN held INTEGER NOT NULL DEFAULT 0;
