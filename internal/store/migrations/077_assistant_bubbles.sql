-- The lines the assistant wrote for the bubble beside its desktop icon, with its answer: JSON [text], '' = none.
ALTER TABLE assistant_messages ADD COLUMN bubbles TEXT NOT NULL DEFAULT '';
