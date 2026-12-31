-- claude reports the cost of the whole conversation at the end of each run, not of the run: session_costs keeps the last
-- total of each conversation, so a run gets only what it added (Store.SessionCost).
CREATE TABLE session_costs (
  session_id TEXT PRIMARY KEY,
  total_usd  REAL NOT NULL
);

-- The runs so far were saved with that total, without the conversation they belonged to. An agent's runs mostly follow one
-- another in the same one: `before` is the total each goes on from (0 = a new conversation):
--   not under the previous run's total: that one, or, at a jump of over $5, the nearest of its last 10 runs (it went back
--     to an earlier conversation after a short one);
--   a little under it (resumed from before its end): the nearest of its last 10 runs too;
--   far under it: a new conversation.
CREATE TABLE run_costs_071 AS
  SELECT id, agent_id, task_id, cost_usd AS total, ROW_NUMBER() OVER (PARTITION BY agent_id ORDER BY rowid) AS n, 0.0 AS before
  FROM runs WHERE cost_usd > 0;
CREATE UNIQUE INDEX run_costs_071_n ON run_costs_071 (agent_id, n);
CREATE UNIQUE INDEX run_costs_071_id ON run_costs_071 (id);

UPDATE run_costs_071 AS r SET before = (
  SELECT CASE
    WHEN r.total >= p.total AND r.total - p.total <= 5 THEN p.total
    WHEN r.total >= 0.8 * p.total THEN COALESCE((SELECT MAX(q.total) FROM run_costs_071 q
      WHERE q.agent_id = r.agent_id AND q.n BETWEEN r.n - 10 AND r.n - 1 AND q.total <= r.total), 0)
    ELSE 0 END
  FROM run_costs_071 p WHERE p.agent_id = r.agent_id AND p.n = r.n - 1)
WHERE n > 1;

-- the conversations still open go on from their last total
INSERT OR REPLACE INTO session_costs (session_id, total_usd)
  SELECT s.session_id, r.total FROM task_sessions s JOIN run_costs_071 r ON r.agent_id = s.agent_id AND r.task_id = s.task_id
  WHERE s.session_id != '' ORDER BY r.n;
INSERT OR REPLACE INTO session_costs (session_id, total_usd)
  SELECT a.session_id, r.total FROM agents a JOIN run_costs_071 r ON r.agent_id = a.id
  WHERE a.session_id != '' AND r.n = (SELECT MAX(n) FROM run_costs_071 m WHERE m.agent_id = a.id);

UPDATE runs SET cost_usd = cost_usd - (SELECT before FROM run_costs_071 r WHERE r.id = runs.id)
  WHERE id IN (SELECT id FROM run_costs_071 WHERE before > 0);
DROP TABLE run_costs_071;
