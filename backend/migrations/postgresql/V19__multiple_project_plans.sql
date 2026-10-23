ALTER TABLE teamsync.ts_gantt_plan ADD COLUMN id VARCHAR(36);
ALTER TABLE teamsync.ts_gantt_plan ADD COLUMN name VARCHAR(200) NOT NULL DEFAULT '项目计划';
ALTER TABLE teamsync.ts_gantt_plan ADD COLUMN active_slot INTEGER;
ALTER TABLE teamsync.ts_gantt_plan ADD COLUMN creation_actor_id VARCHAR(36) REFERENCES teamsync.ts_user(id);
ALTER TABLE teamsync.ts_gantt_plan ADD COLUMN creation_hash VARCHAR(64);
UPDATE teamsync.ts_gantt_plan SET id=project_id,active_slot=1;
ALTER TABLE teamsync.ts_gantt_plan ALTER COLUMN id SET NOT NULL;
ALTER TABLE teamsync.ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_project_id UNIQUE(project_id,id);
ALTER TABLE teamsync.ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_name UNIQUE(project_id,name);
ALTER TABLE teamsync.ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_active UNIQUE(project_id,active_slot);
ALTER TABLE teamsync.ts_gantt_plan ADD CONSTRAINT ck_gantt_plan_active CHECK(active_slot IS NULL OR active_slot=1);

ALTER TABLE teamsync.ts_gantt_task ADD COLUMN plan_id VARCHAR(36);
UPDATE teamsync.ts_gantt_task SET plan_id=project_id;
ALTER TABLE teamsync.ts_gantt_task ALTER COLUMN plan_id SET NOT NULL;
ALTER TABLE teamsync.ts_gantt_dependency ADD COLUMN plan_id VARCHAR(36);
UPDATE teamsync.ts_gantt_dependency SET plan_id=project_id;
ALTER TABLE teamsync.ts_gantt_dependency ALTER COLUMN plan_id SET NOT NULL;

ALTER TABLE teamsync.ts_gantt_task DROP CONSTRAINT ts_gantt_task_project_id_fkey;
ALTER TABLE teamsync.ts_gantt_task DROP CONSTRAINT ts_gantt_task_project_id_parent_id_fkey;
ALTER TABLE teamsync.ts_gantt_dependency DROP CONSTRAINT ts_gantt_dependency_project_id_predecessor_id_fkey;
ALTER TABLE teamsync.ts_gantt_dependency DROP CONSTRAINT ts_gantt_dependency_project_id_successor_id_fkey;
ALTER TABLE teamsync.ts_gantt_plan DROP CONSTRAINT ts_gantt_plan_pkey;
ALTER TABLE teamsync.ts_gantt_plan ADD PRIMARY KEY(id);

ALTER TABLE teamsync.ts_gantt_task ADD CONSTRAINT uq_gantt_task_plan UNIQUE(project_id,plan_id,id);
ALTER TABLE teamsync.ts_gantt_task ADD CONSTRAINT fk_gantt_task_plan FOREIGN KEY(project_id,plan_id) REFERENCES teamsync.ts_gantt_plan(project_id,id) ON DELETE CASCADE;
ALTER TABLE teamsync.ts_gantt_task ADD CONSTRAINT fk_gantt_task_parent_plan FOREIGN KEY(project_id,plan_id,parent_id) REFERENCES teamsync.ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
ALTER TABLE teamsync.ts_gantt_dependency ADD CONSTRAINT fk_gantt_predecessor_plan FOREIGN KEY(project_id,plan_id,predecessor_id) REFERENCES teamsync.ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
ALTER TABLE teamsync.ts_gantt_dependency ADD CONSTRAINT fk_gantt_successor_plan FOREIGN KEY(project_id,plan_id,successor_id) REFERENCES teamsync.ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
CREATE INDEX idx_gantt_plan_task_order ON teamsync.ts_gantt_task(project_id,plan_id,sort_order);
CREATE INDEX idx_gantt_plan_dependencies ON teamsync.ts_gantt_dependency(project_id,plan_id);
