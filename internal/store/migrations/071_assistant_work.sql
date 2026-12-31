-- A message the user had HobStack's assistant write ("Kai"); "" = the user wrote it.
ALTER TABLE messages ADD COLUMN via TEXT NOT NULL DEFAULT '';
-- What the assistant goes on with once the user applies the card ("" = nothing).
ALTER TABLE assistant_batches ADD COLUMN then_text TEXT NOT NULL DEFAULT '';
