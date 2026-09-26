ALTER TABLE teamsync.ts_user ADD COLUMN credential_revision BIGINT NOT NULL DEFAULT 0;

ALTER TABLE teamsync.ts_project ADD COLUMN status_before_archive VARCHAR(24);

ALTER TABLE teamsync.ts_subsystem
  ADD COLUMN description VARCHAR(2000) NOT NULL DEFAULT '',
  ADD COLUMN owner_id VARCHAR(36);
ALTER TABLE teamsync.ts_subsystem
  ADD CONSTRAINT fk_subsystem_owner FOREIGN KEY (project_id, owner_id)
  REFERENCES teamsync.ts_project_member(project_id, user_id);

CREATE TABLE teamsync.ts_account_audit (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  target_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  action VARCHAR(64) NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_account_audit_target_time ON teamsync.ts_account_audit(target_id, created_at);
