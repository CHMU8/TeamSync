ALTER TABLE teamsync.ts_gantt_task
  ADD COLUMN priority INTEGER CHECK (priority BETWEEN 1 AND 3),
  ADD COLUMN actual_start_date DATE CHECK (actual_start_date BETWEEN DATE '2000-01-01' AND DATE '2099-12-31'),
  ADD COLUMN actual_end_date DATE CHECK (actual_end_date BETWEEN DATE '2000-01-01' AND DATE '2099-12-31'),
  ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'NOT_STARTED'
    CHECK (status IN ('NOT_STARTED', 'IN_PROGRESS', 'PAUSED', 'DONE')),
  ADD CONSTRAINT chk_gantt_actual_date_order CHECK (
    actual_start_date IS NULL OR actual_end_date IS NULL OR actual_end_date >= actual_start_date
  );

UPDATE teamsync.ts_gantt_task
SET status = CASE
  WHEN progress = 100 THEN 'DONE'
  WHEN progress > 0 THEN 'IN_PROGRESS'
  ELSE 'NOT_STARTED'
END;
