-- What the assistant has of its own from Library: skills and MCP servers turned on for it. tools = what a server offers
-- (JSON, from tools/list), allowed = the ones that change something and the user let it use.
CREATE TABLE assistant_library (
    item_id     INTEGER PRIMARY KEY REFERENCES library_items(id) ON DELETE CASCADE,
    enabled     INTEGER NOT NULL DEFAULT 1,
    tools       TEXT NOT NULL DEFAULT '[]',
    allowed     TEXT NOT NULL DEFAULT '[]',
    tools_error TEXT NOT NULL DEFAULT '',
    checked_at  TEXT
);
CREATE TABLE assistant_library_secrets (
    item_id INTEGER NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    value   TEXT NOT NULL,
    PRIMARY KEY (item_id, name)
);
-- an item that is only the assistant's: not offered to projects
ALTER TABLE library_items ADD COLUMN assistant_only INTEGER NOT NULL DEFAULT 0;

-- a sign-in may belong to the assistant too (scope 'assistant', scope_id 0); the check needs the table rebuilt
CREATE TABLE mcp_oauth_new (
    item_id        INTEGER NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    scope          TEXT NOT NULL CHECK (scope IN ('project', 'account', 'assistant')),
    scope_id       INTEGER NOT NULL,
    client_id      TEXT NOT NULL DEFAULT '',
    client_secret  TEXT NOT NULL DEFAULT '',
    redirect_uri   TEXT NOT NULL DEFAULT '',
    token_endpoint TEXT NOT NULL DEFAULT '',
    resource       TEXT NOT NULL DEFAULT '',
    oauth_scope    TEXT NOT NULL DEFAULT '',
    access_token   TEXT NOT NULL DEFAULT '',
    refresh_token  TEXT NOT NULL DEFAULT '',
    expires_at     TEXT,
    connected_at   TEXT,
    last_error     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (item_id, scope, scope_id)
);
INSERT INTO mcp_oauth_new (item_id, scope, scope_id, client_id, client_secret, redirect_uri, token_endpoint, resource,
    oauth_scope, access_token, refresh_token, expires_at, connected_at, last_error)
SELECT item_id, scope, scope_id, client_id, client_secret, redirect_uri, token_endpoint, resource,
    oauth_scope, access_token, refresh_token, expires_at, connected_at, last_error
FROM mcp_oauth;
DROP TABLE mcp_oauth;
ALTER TABLE mcp_oauth_new RENAME TO mcp_oauth;
CREATE INDEX mcp_oauth_owner ON mcp_oauth(scope, scope_id);
