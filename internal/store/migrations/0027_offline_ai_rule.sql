ALTER TABLE offline_download_tasks ADD COLUMN ai_rule_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE offline_download_tasks ADD COLUMN ai_rule_version TEXT NOT NULL DEFAULT '';
