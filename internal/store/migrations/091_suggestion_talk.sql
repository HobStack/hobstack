-- what a row of the assistant's chat is about: a suggestion's card (assistant_batches.id). On the user's message = their
-- reply to it; on the rows of the run that does an accepted one = the chat shows only its summary. 0 = the conversation.
ALTER TABLE assistant_messages ADD COLUMN about INTEGER NOT NULL DEFAULT 0;
