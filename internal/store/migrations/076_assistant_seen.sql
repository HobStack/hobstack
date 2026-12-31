-- The last message of the assistant's chat the user has seen; what came before this column counts as seen.
ALTER TABLE assistant_state ADD COLUMN seen_id INTEGER NOT NULL DEFAULT 0;
UPDATE assistant_state SET seen_id = (SELECT COALESCE(MAX(id), 0) FROM assistant_messages);
