ALTER TABLE team_members
    ADD INDEX idx_team_members_user_team (user_id, team_id),
    ADD INDEX idx_team_members_team_role (team_id, role);

ALTER TABLE tasks
    ADD INDEX idx_tasks_team_status_assignee (team_id, status, assignee_id),
    ADD INDEX idx_tasks_team_created_at (team_id, created_at),
    ADD INDEX idx_tasks_creator_team_created_at (created_by, team_id, created_at),
    ADD INDEX idx_tasks_status_completed_at (status, completed_at);

ALTER TABLE task_history
    ADD INDEX idx_task_history_task_created_at (task_id, created_at);

ALTER TABLE task_comments
    ADD INDEX idx_task_comments_task_created_at (task_id, created_at);
