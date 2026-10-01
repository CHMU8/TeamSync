-- Keep snapshots and audit rows append-only for the runtime account. Only
-- deleting their owning entity may remove them through these foreign keys.
ALTER TABLE ts_document_version
  DROP FOREIGN KEY ts_document_version_ibfk_1,
  ADD CONSTRAINT fk_document_version_delete_owner FOREIGN KEY (document_id)
    REFERENCES ts_document(id) ON DELETE CASCADE;

ALTER TABLE ts_work_event
  DROP FOREIGN KEY ts_work_event_ibfk_1,
  ADD CONSTRAINT fk_work_event_delete_owner FOREIGN KEY (item_id)
    REFERENCES ts_work_item(id) ON DELETE CASCADE;

ALTER TABLE ts_audit_event
  DROP FOREIGN KEY ts_audit_event_ibfk_1,
  ADD CONSTRAINT fk_audit_event_delete_owner FOREIGN KEY (project_id)
    REFERENCES ts_project(id) ON DELETE CASCADE;

ALTER TABLE ts_schedule_version
  DROP FOREIGN KEY ts_schedule_version_ibfk_1,
  ADD CONSTRAINT fk_schedule_version_delete_owner FOREIGN KEY (project_id)
    REFERENCES ts_schedule_plan(project_id) ON DELETE CASCADE;

ALTER TABLE ts_schedule_allocation
  DROP FOREIGN KEY ts_schedule_allocation_ibfk_1,
  DROP FOREIGN KEY ts_schedule_allocation_ibfk_2,
  ADD CONSTRAINT fk_schedule_allocation_delete_version FOREIGN KEY (project_id,version_no)
    REFERENCES ts_schedule_version(project_id,version_no) ON DELETE CASCADE,
  ADD CONSTRAINT fk_schedule_allocation_delete_item FOREIGN KEY (project_id,item_id)
    REFERENCES ts_work_item(project_id,id) ON DELETE CASCADE;
