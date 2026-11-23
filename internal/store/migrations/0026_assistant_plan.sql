-- Approved plans and their receipts belong to one transfer, not an automation rule.
-- A legacy version hash is not a valid plan: the runner will stop rather than guess.
ALTER TABLE offline_download_tasks RENAME COLUMN ai_rule_version TO ai_plan;
ALTER TABLE offline_download_tasks DROP COLUMN ai_rule_id;
ALTER TABLE offline_download_tasks ADD COLUMN ai_receipt TEXT NOT NULL DEFAULT '';
