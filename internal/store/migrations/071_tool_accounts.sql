-- More accounts of the AI providers that are signed in with a login of their own (Grok, Codex), chosen per project like
-- the Claude ones. The sign-in is not here: the tool keeps it in the account's own folder (store.ToolAccount.Dir).
CREATE TABLE tool_accounts (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  provider    TEXT NOT NULL,
  name        TEXT NOT NULL COLLATE NOCASE,
  created_at  TEXT NOT NULL,
  UNIQUE (provider, name)
);
-- the project's account of each provider, {"grok": 3}; a provider that is missing = Default, the login on the machine
ALTER TABLE projects ADD COLUMN tool_accounts TEXT NOT NULL DEFAULT '{}';
