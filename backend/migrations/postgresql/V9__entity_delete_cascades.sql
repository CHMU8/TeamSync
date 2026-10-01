-- Keep snapshots and audit rows append-only for the runtime account. Only
-- deleting their owning entity may remove them through these foreign keys.
ALTER TABLE teamsync.ts_document_version
  DROP CONSTRAINT ts_document_version_document_id_fkey,
  ADD CONSTRAINT fk_document_version_delete_owner FOREIGN KEY (document_id)
    REFERENCES teamsync.ts_document(id) ON DELETE CASCADE;

ALTER TABLE teamsync.ts_work_event
  DROP CONSTRAINT ts_work_event_item_id_fkey,
  ADD CONSTRAINT fk_work_event_delete_owner FOREIGN KEY (item_id)
    REFERENCES teamsync.ts_work_item(id) ON DELETE CASCADE;

ALTER TABLE teamsync.ts_audit_event
  DROP CONSTRAINT ts_audit_event_project_id_fkey,
  ADD CONSTRAINT fk_audit_event_delete_owner FOREIGN KEY (project_id)
    REFERENCES teamsync.ts_project(id) ON DELETE CASCADE;

ALTER TABLE teamsync.ts_schedule_version
  DROP CONSTRAINT ts_schedule_version_project_id_fkey,
  ADD CONSTRAINT fk_schedule_version_delete_owner FOREIGN KEY (project_id)
    REFERENCES teamsync.ts_schedule_plan(project_id) ON DELETE CASCADE;

ALTER TABLE teamsync.ts_schedule_allocation
  DROP CONSTRAINT ts_schedule_allocation_project_id_version_no_fkey,
  DROP CONSTRAINT ts_schedule_allocation_project_id_item_id_fkey,
  ADD CONSTRAINT fk_schedule_allocation_delete_version FOREIGN KEY (project_id,version_no)
    REFERENCES teamsync.ts_schedule_version(project_id,version_no) ON DELETE CASCADE,
  ADD CONSTRAINT fk_schedule_allocation_delete_item FOREIGN KEY (project_id,item_id)
    REFERENCES teamsync.ts_work_item(project_id,id) ON DELETE CASCADE;
