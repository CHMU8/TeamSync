-- Recover creators only from actual creation events; never infer from ownership.
ALTER TABLE ts_project
  ADD COLUMN creator_id VARCHAR(36),
  ADD CONSTRAINT fk_project_creator FOREIGN KEY (creator_id) REFERENCES ts_user(id);
UPDATE ts_project p
SET creator_id = (
  SELECT a.actor_id FROM ts_audit_event a
  WHERE a.project_id=p.id AND a.target_id=p.id AND a.action='PROJECT_CREATED'
  ORDER BY a.created_at,a.id LIMIT 1
);

ALTER TABLE ts_subsystem
  ADD COLUMN creator_id VARCHAR(36),
  ADD COLUMN created_at TIMESTAMP(6) NULL,
  ADD CONSTRAINT fk_subsystem_creator FOREIGN KEY (creator_id) REFERENCES ts_user(id);
UPDATE ts_subsystem s
SET creator_id = (
      SELECT a.actor_id FROM ts_audit_event a
      WHERE a.project_id=s.project_id AND a.target_id=s.id AND a.action='SUBSYSTEM_CREATED'
      ORDER BY a.created_at,a.id LIMIT 1
    ),
    created_at = (
      SELECT a.created_at FROM ts_audit_event a
      WHERE a.project_id=s.project_id AND a.target_id=s.id AND a.action='SUBSYSTEM_CREATED'
      ORDER BY a.created_at,a.id LIMIT 1
    );

UPDATE ts_work_item
SET status=CASE WHEN status IN ('TRIAGE','REOPENED') THEN 'NEW' ELSE 'CLOSED' END,
    revision=revision+1
WHERE type='BUG' AND status IN ('TRIAGE','REOPENED','WONT_FIX','CANCELLED');
