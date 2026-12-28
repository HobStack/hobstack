-- The files the user attached to a message to the assistant: JSON [{name, stored, mime, size}], '' = none. The files are in
-- <data>/assistant/files.
ALTER TABLE assistant_messages ADD COLUMN files TEXT NOT NULL DEFAULT '';
