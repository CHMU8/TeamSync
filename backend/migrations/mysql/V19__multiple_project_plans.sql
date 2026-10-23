ALTER TABLE ts_gantt_plan ADD COLUMN id VARCHAR(36);
ALTER TABLE ts_gantt_plan ADD COLUMN name VARCHAR(200) NOT NULL DEFAULT '项目计划';
ALTER TABLE ts_gantt_plan ADD COLUMN active_slot INTEGER;
ALTER TABLE ts_gantt_plan ADD COLUMN creation_actor_id VARCHAR(36);
ALTER TABLE ts_gantt_plan ADD COLUMN creation_hash VARCHAR(64);
ALTER TABLE ts_gantt_plan ADD CONSTRAINT fk_gantt_plan_creator FOREIGN KEY(creation_actor_id) REFERENCES ts_user(id);
UPDATE ts_gantt_plan SET id=project_id,active_slot=1;
ALTER TABLE ts_gantt_plan MODIFY id VARCHAR(36) NOT NULL;
ALTER TABLE ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_project_id UNIQUE(project_id,id);
ALTER TABLE ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_name UNIQUE(project_id,name);
ALTER TABLE ts_gantt_plan ADD CONSTRAINT uq_gantt_plan_active UNIQUE(project_id,active_slot);
ALTER TABLE ts_gantt_plan ADD CONSTRAINT ck_gantt_plan_active CHECK(active_slot IS NULL OR active_slot=1);

ALTER TABLE ts_gantt_task ADD COLUMN plan_id VARCHAR(36);
UPDATE ts_gantt_task SET plan_id=project_id;
ALTER TABLE ts_gantt_task MODIFY plan_id VARCHAR(36) NOT NULL;
ALTER TABLE ts_gantt_dependency ADD COLUMN plan_id VARCHAR(36);
UPDATE ts_gantt_dependency SET plan_id=project_id;
ALTER TABLE ts_gantt_dependency MODIFY plan_id VARCHAR(36) NOT NULL;

ALTER TABLE ts_gantt_task DROP FOREIGN KEY ts_gantt_task_ibfk_1;
ALTER TABLE ts_gantt_task DROP FOREIGN KEY ts_gantt_task_ibfk_2;
ALTER TABLE ts_gantt_dependency DROP FOREIGN KEY ts_gantt_dependency_ibfk_1;
ALTER TABLE ts_gantt_dependency DROP FOREIGN KEY ts_gantt_dependency_ibfk_2;
ALTER TABLE ts_gantt_plan DROP PRIMARY KEY, ADD PRIMARY KEY(id);

ALTER TABLE ts_gantt_task ADD CONSTRAINT uq_gantt_task_plan UNIQUE(project_id,plan_id,id);
ALTER TABLE ts_gantt_task ADD CONSTRAINT fk_gantt_task_plan FOREIGN KEY(project_id,plan_id) REFERENCES ts_gantt_plan(project_id,id) ON DELETE CASCADE;
ALTER TABLE ts_gantt_task ADD CONSTRAINT fk_gantt_task_parent_plan FOREIGN KEY(project_id,plan_id,parent_id) REFERENCES ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
ALTER TABLE ts_gantt_dependency ADD CONSTRAINT fk_gantt_predecessor_plan FOREIGN KEY(project_id,plan_id,predecessor_id) REFERENCES ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
ALTER TABLE ts_gantt_dependency ADD CONSTRAINT fk_gantt_successor_plan FOREIGN KEY(project_id,plan_id,successor_id) REFERENCES ts_gantt_task(project_id,plan_id,id) ON DELETE CASCADE;
CREATE INDEX idx_gantt_plan_task_order ON ts_gantt_task(project_id,plan_id,sort_order);
CREATE INDEX idx_gantt_plan_dependencies ON ts_gantt_dependency(project_id,plan_id);
