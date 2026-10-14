CREATE TABLE ts_code_repository (
 id VARCHAR(36) PRIMARY KEY,
 name VARCHAR(120) NOT NULL,
 base_url VARCHAR(512) NOT NULL,
 gitlab_project_id VARCHAR(32) NOT NULL,
 project_path VARCHAR(512) NOT NULL,
 token_encrypted MEDIUMTEXT NOT NULL,
 webhook_secret_hash CHAR(64) NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_by VARCHAR(36),
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE(base_url,gitlab_project_id),
 FOREIGN KEY(created_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_code_repository_access (
 repository_id VARCHAR(36) NOT NULL,
 project_id VARCHAR(36) NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 PRIMARY KEY(repository_id,project_id),
 FOREIGN KEY(repository_id) REFERENCES ts_code_repository(id) ON DELETE CASCADE,
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_code_binding (
 id VARCHAR(36) PRIMARY KEY,
 project_id VARCHAR(36) NOT NULL,
 subsystem_id VARCHAR(36),
 repository_id VARCHAR(36) NOT NULL,
 name VARCHAR(120) NOT NULL,
 branch_pattern VARCHAR(255) NOT NULL,
 directories_json MEDIUMTEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 FOREIGN KEY(repository_id,project_id) REFERENCES ts_code_repository_access(repository_id,project_id) ON DELETE CASCADE,
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(subsystem_id) REFERENCES ts_subsystem(id) ON DELETE CASCADE,
 FOREIGN KEY(repository_id) REFERENCES ts_code_repository(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_code_binding_project ON ts_code_binding(project_id,subsystem_id);
CREATE TABLE ts_code_change (
 id VARCHAR(36) PRIMARY KEY,
 repository_id VARCHAR(36) NOT NULL,
 kind VARCHAR(12) NOT NULL,
 external_id VARCHAR(64) NOT NULL,
 sha VARCHAR(64) NOT NULL,
 merge_sha VARCHAR(64) NOT NULL,
 squash_sha VARCHAR(64) NOT NULL,
 title VARCHAR(500) NOT NULL,
 message MEDIUMTEXT NOT NULL,
 author_name VARCHAR(200) NOT NULL,
 source_time VARCHAR(64) NOT NULL,
 source_branch VARCHAR(255) NOT NULL,
 target_branch VARCHAR(255) NOT NULL,
 state VARCHAR(24) NOT NULL,
 files_json MEDIUMTEXT NOT NULL,
 metadata_json MEDIUMTEXT NOT NULL,
 fetched_at DATETIME(6) NOT NULL,
 UNIQUE(repository_id,kind,external_id),
 FOREIGN KEY(repository_id) REFERENCES ts_code_repository(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_code_scope (
 id VARCHAR(36) PRIMARY KEY,
 change_id VARCHAR(36) NOT NULL,
 binding_id VARCHAR(36) NOT NULL,
 project_id VARCHAR(36) NOT NULL,
 subsystem_id VARCHAR(36),
 branch_name VARCHAR(255) NOT NULL,
 matched_paths_json MEDIUMTEXT NOT NULL,
 binding_snapshot_json MEDIUMTEXT NOT NULL,
 source VARCHAR(24) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 last_seen_at DATETIME(6) NOT NULL,
 UNIQUE(binding_id,change_id,branch_name),
 FOREIGN KEY(change_id) REFERENCES ts_code_change(id) ON DELETE CASCADE,
 FOREIGN KEY(binding_id) REFERENCES ts_code_binding(id) ON DELETE CASCADE,
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(subsystem_id) REFERENCES ts_subsystem(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_code_scope_project ON ts_code_scope(project_id,created_at);
CREATE TABLE ts_code_reference (
 id VARCHAR(36) PRIMARY KEY,
 item_id VARCHAR(36) NOT NULL,
 comment_id VARCHAR(36),
 comment_key VARCHAR(36) NOT NULL,
 scope_id VARCHAR(36) NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 created_by VARCHAR(36),
 source VARCHAR(24) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE(item_id,comment_key,scope_id),
 FOREIGN KEY(item_id,comment_id) REFERENCES ts_work_comment(item_id,id) ON DELETE CASCADE,
 FOREIGN KEY(item_id) REFERENCES ts_work_item(id) ON DELETE CASCADE,
 FOREIGN KEY(scope_id) REFERENCES ts_code_scope(id) ON DELETE CASCADE,
 FOREIGN KEY(created_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_code_link_event (
 id VARCHAR(36) PRIMARY KEY,
 reference_id VARCHAR(36) NOT NULL,
 item_id VARCHAR(36) NOT NULL,
 actor_id VARCHAR(36),
 action VARCHAR(24) NOT NULL,
 source VARCHAR(24) NOT NULL,
 note VARCHAR(500) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 FOREIGN KEY(reference_id) REFERENCES ts_code_reference(id) ON DELETE CASCADE,
 FOREIGN KEY(item_id) REFERENCES ts_work_item(id) ON DELETE CASCADE,
 FOREIGN KEY(actor_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_code_sync_job (
 id VARCHAR(36) PRIMARY KEY,
 repository_id VARCHAR(36) NOT NULL,
 event_key VARCHAR(128) NOT NULL,
 event_hash CHAR(64) NOT NULL,
 event_type VARCHAR(32) NOT NULL,
 payload_json MEDIUMTEXT NOT NULL,
 status VARCHAR(24) NOT NULL,
 progress_json MEDIUMTEXT NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 available_at DATETIME(6) NOT NULL,
 lease_id VARCHAR(36),
 lease_until DATETIME(6),
 last_error VARCHAR(500) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE(repository_id,event_key),
 FOREIGN KEY(repository_id) REFERENCES ts_code_repository(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_code_sync_due ON ts_code_sync_job(status,available_at);
CREATE INDEX idx_code_change_sha ON ts_code_change(sha);
CREATE INDEX idx_code_change_merge ON ts_code_change(merge_sha);
CREATE INDEX idx_code_change_squash ON ts_code_change(squash_sha);
