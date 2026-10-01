ALTER TABLE ts_user ADD COLUMN credential_revision BIGINT NOT NULL DEFAULT 0;

ALTER TABLE ts_project ADD COLUMN status_before_archive VARCHAR(24) NULL;

ALTER TABLE ts_subsystem
  ADD COLUMN description VARCHAR(2000) NOT NULL DEFAULT '',
  ADD COLUMN owner_id VARCHAR(36) NULL;
ALTER TABLE ts_subsystem
  ADD CONSTRAINT fk_subsystem_owner FOREIGN KEY (project_id, owner_id)
  REFERENCES ts_project_member(project_id, user_id);

CREATE TABLE ts_account_audit (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL,
  target_id VARCHAR(36) NOT NULL,
  action VARCHAR(64) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (actor_id) REFERENCES ts_user(id),
  FOREIGN KEY (target_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_account_audit_target_time ON ts_account_audit(target_id, created_at);
