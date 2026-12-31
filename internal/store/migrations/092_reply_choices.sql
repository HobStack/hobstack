-- The short answers an agent proposes at the end of its message, drawn as buttons under it (internal/replies). JSON list, '' = none.
ALTER TABLE messages ADD COLUMN choices TEXT NOT NULL DEFAULT '';
ALTER TABLE assistant_messages ADD COLUMN choices TEXT NOT NULL DEFAULT '';
