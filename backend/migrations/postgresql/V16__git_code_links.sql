CREATE TABLE teamsync.ts_code_repository (
 id VARCHAR(36) PRIMARY KEY,
 name VARCHAR(120) NOT NULL,
 base_url VARCHAR(512) NOT NULL,
 gitlab_project_id VARCHAR(32) NOT NULL,
 project_path VARCHAR(512) NOT NULL,
 token_encrypted TEXT NOT NULL,
 webhook_secret_hash CHAR(64) NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_by VARCHAR(36) REFERENCES teamsync.ts_user(id),
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(base_url,gitlab_project_id)
);
CREATE TABLE teamsync.ts_code_repository_access (
 repository_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_repository(id) ON DELETE CASCADE,
 project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 PRIMARY KEY(repository_id,project_id)
);
CREATE TABLE teamsync.ts_code_binding (
 id VARCHAR(36) PRIMARY KEY,
 project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 subsystem_id VARCHAR(36) REFERENCES teamsync.ts_subsystem(id) ON DELETE CASCADE,
 repository_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_repository(id) ON DELETE CASCADE,
 name VARCHAR(120) NOT NULL,
 branch_pattern VARCHAR(255) NOT NULL,
 directories_json TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 FOREIGN KEY(repository_id,project_id) REFERENCES teamsync.ts_code_repository_access(repository_id,project_id) ON DELETE CASCADE
);
CREATE INDEX idx_code_binding_project ON teamsync.ts_code_binding(project_id,subsystem_id);
CREATE TABLE teamsync.ts_code_change (
 id VARCHAR(36) PRIMARY KEY,
 repository_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_repository(id) ON DELETE CASCADE,
 kind VARCHAR(12) NOT NULL,
 external_id VARCHAR(64) NOT NULL,
 sha VARCHAR(64) NOT NULL,
 merge_sha VARCHAR(64) NOT NULL,
 squash_sha VARCHAR(64) NOT NULL,
 title VARCHAR(500) NOT NULL,
 message TEXT NOT NULL,
 author_name VARCHAR(200) NOT NULL,
 source_time VARCHAR(64) NOT NULL,
 source_branch VARCHAR(255) NOT NULL,
 target_branch VARCHAR(255) NOT NULL,
 state VARCHAR(24) NOT NULL,
 files_json TEXT NOT NULL,
 metadata_json TEXT NOT NULL,
 fetched_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(repository_id,kind,external_id)
);
CREATE TABLE teamsync.ts_code_scope (
 id VARCHAR(36) PRIMARY KEY,
 change_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_change(id) ON DELETE CASCADE,
 binding_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_binding(id) ON DELETE CASCADE,
 project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 subsystem_id VARCHAR(36) REFERENCES teamsync.ts_subsystem(id) ON DELETE CASCADE,
 branch_name VARCHAR(255) NOT NULL,
 matched_paths_json TEXT NOT NULL,
 binding_snapshot_json TEXT NOT NULL,
 source VARCHAR(24) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 last_seen_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(binding_id,change_id,branch_name)
);
CREATE INDEX idx_code_scope_project ON teamsync.ts_code_scope(project_id,created_at);
CREATE TABLE teamsync.ts_code_reference (
 id VARCHAR(36) PRIMARY KEY,
 item_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_work_item(id) ON DELETE CASCADE,
 comment_id VARCHAR(36),
 comment_key VARCHAR(36) NOT NULL,
 scope_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_scope(id) ON DELETE CASCADE,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 created_by VARCHAR(36) REFERENCES teamsync.ts_user(id),
 source VARCHAR(24) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(item_id,comment_key,scope_id),
 FOREIGN KEY(item_id,comment_id) REFERENCES teamsync.ts_work_comment(item_id,id) ON DELETE CASCADE
);
CREATE TABLE teamsync.ts_code_link_event (
 id VARCHAR(36) PRIMARY KEY,
 reference_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_reference(id) ON DELETE CASCADE,
 item_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_work_item(id) ON DELETE CASCADE,
 actor_id VARCHAR(36) REFERENCES teamsync.ts_user(id),
 action VARCHAR(24) NOT NULL,
 source VARCHAR(24) NOT NULL,
 note VARCHAR(500) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE TABLE teamsync.ts_code_sync_job (
 id VARCHAR(36) PRIMARY KEY,
 repository_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_code_repository(id) ON DELETE CASCADE,
 event_key VARCHAR(128) NOT NULL,
 event_hash CHAR(64) NOT NULL,
 event_type VARCHAR(32) NOT NULL,
 payload_json TEXT NOT NULL,
 status VARCHAR(24) NOT NULL,
 progress_json TEXT NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 available_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 lease_id VARCHAR(36),
 lease_until TIMESTAMP(6) WITH TIME ZONE,
 last_error VARCHAR(500) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(repository_id,event_key)
);
CREATE INDEX idx_code_sync_due ON teamsync.ts_code_sync_job(status,available_at);
CREATE INDEX idx_code_change_sha ON teamsync.ts_code_change(sha);
CREATE INDEX idx_code_change_merge ON teamsync.ts_code_change(merge_sha);
CREATE INDEX idx_code_change_squash ON teamsync.ts_code_change(squash_sha);
