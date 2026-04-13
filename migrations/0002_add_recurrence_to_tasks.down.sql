DROP INDEX IF EXISTS idx_tasks_parent_task_id;
ALTER TABLE tasks DROP COLUMN parent_task_id;
ALTER TABLE tasks DROP COLUMN recurrence_max_occurrences;
ALTER TABLE tasks DROP COLUMN recurrence_end_date;
ALTER TABLE tasks DROP COLUMN recurrence_rule;