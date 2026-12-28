-- The agent's avatar: '' = its initial, else "bot:<shape>:<body color>:<eyes color>" (web/api_agent_avatar.go).
ALTER TABLE agents ADD COLUMN avatar TEXT NOT NULL DEFAULT '';
