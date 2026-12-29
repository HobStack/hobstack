-- a notice made of a lead's ordinary chat message (not notify_user): the user has not read it yet
ALTER TABLE agent_notices ADD COLUMN message INTEGER NOT NULL DEFAULT 0;
