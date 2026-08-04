-- InnoDB may discard an automatically generated foreign-key index after a new
-- composite index becomes available. Recreate the affected foreign keys after
-- dropping the composite indexes so rollback also restores their supporting
-- single-column indexes.
ALTER TABLE team_members
    DROP FOREIGN KEY fk_team_members_user;

ALTER TABLE team_members
    DROP INDEX idx_team_members_user_team,
    DROP INDEX idx_team_members_team_role;

ALTER TABLE team_members
    ADD CONSTRAINT fk_team_members_user
        FOREIGN KEY (user_id) REFERENCES users (id)
        ON UPDATE RESTRICT ON DELETE CASCADE;

ALTER TABLE tasks
    DROP FOREIGN KEY fk_tasks_team,
    DROP FOREIGN KEY fk_tasks_creator,
    DROP FOREIGN KEY fk_tasks_assignee;

ALTER TABLE tasks
    DROP INDEX idx_tasks_team_status_assignee,
    DROP INDEX idx_tasks_team_created_at,
    DROP INDEX idx_tasks_creator_team_created_at,
    DROP INDEX idx_tasks_status_completed_at;

ALTER TABLE tasks
    ADD CONSTRAINT fk_tasks_team
        FOREIGN KEY (team_id) REFERENCES teams (id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    ADD CONSTRAINT fk_tasks_creator
        FOREIGN KEY (created_by) REFERENCES users (id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    ADD CONSTRAINT fk_tasks_assignee
        FOREIGN KEY (assignee_id) REFERENCES users (id)
        ON UPDATE RESTRICT ON DELETE SET NULL;

ALTER TABLE task_history
    DROP FOREIGN KEY fk_task_history_task;

ALTER TABLE task_history
    DROP INDEX idx_task_history_task_created_at;

ALTER TABLE task_history
    ADD CONSTRAINT fk_task_history_task
        FOREIGN KEY (task_id) REFERENCES tasks (id)
        ON UPDATE RESTRICT ON DELETE RESTRICT;

ALTER TABLE task_comments
    DROP FOREIGN KEY fk_task_comments_task;

ALTER TABLE task_comments
    DROP INDEX idx_task_comments_task_created_at;

ALTER TABLE task_comments
    ADD CONSTRAINT fk_task_comments_task
        FOREIGN KEY (task_id) REFERENCES tasks (id)
        ON UPDATE RESTRICT ON DELETE RESTRICT;
