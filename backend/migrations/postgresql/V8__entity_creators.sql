-- Creator identity is independent from the mutable owner. Missing historical
-- creation events remain unknown rather than attributing them to today's owner.
ALTER TABLE teamsync.ts_project
  ADD COLUMN creator_id VARCHAR(36) REFERENCES teamsync.ts_user(id);
UPDATE teamsync.ts_project p
SET creator_id = (
  SELECT a.actor_id FROM teamsync.ts_audit_event a
  WHERE a.project_id=p.id AND a.target_id=p.id AND a.action='PROJECT_CREATED'
  ORDER BY a.created_at,a.id LIMIT 1
);

ALTER TABLE teamsync.ts_subsystem
  ADD COLUMN creator_id VARCHAR(36) REFERENCES teamsync.ts_user(id),
  ADD COLUMN created_at TIMESTAMP(6) WITH TIME ZONE;
UPDATE teamsync.ts_subsystem s
SET creator_id = (
      SELECT a.actor_id FROM teamsync.ts_audit_event a
      WHERE a.project_id=s.project_id AND a.target_id=s.id AND a.action='SUBSYSTEM_CREATED'
      ORDER BY a.created_at,a.id LIMIT 1
    ),
    created_at = (
      SELECT a.created_at FROM teamsync.ts_audit_event a
      WHERE a.project_id=s.project_id AND a.target_id=s.id AND a.action='SUBSYSTEM_CREATED'
      ORDER BY a.created_at,a.id LIMIT 1
    );

-- Normalize retired BUG stages without changing content or historical events.
UPDATE teamsync.ts_work_item
SET status=CASE WHEN status IN ('TRIAGE','REOPENED') THEN 'NEW' ELSE 'CLOSED' END,
    revision=revision+1
WHERE type='BUG' AND status IN ('TRIAGE','REOPENED','WONT_FIX','CANCELLED');
