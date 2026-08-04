-- Run on a disposable database after applying migrations 000001 and 000002.
-- The script intentionally assumes that all application tables are empty.
SET SESSION cte_max_recursion_depth = 100001;

INSERT INTO users (email, password_hash, name)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 200
)
SELECT CONCAT('explain-user-', n, '@example.test'), 'not-a-real-hash', CONCAT('User ', n)
FROM seq;

INSERT INTO teams (name, owner_id)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 20
)
SELECT CONCAT('Team ', n), n
FROM seq;

INSERT INTO team_members (team_id, user_id, role)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 2000
)
SELECT
    MOD(n - 1, 20) + 1,
    MOD(FLOOR((n - 1) / 20), 100) + 1,
    CASE WHEN n <= 20 THEN 'owner' WHEN MOD(n, 10) = 0 THEN 'admin' ELSE 'member' END
FROM seq;

INSERT INTO tasks (
    team_id, created_by, assignee_id, title, status, completed_at, created_at
)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 50000
)
SELECT
    MOD(n - 1, 20) + 1,
    MOD(n - 1, 100) + 1,
    CASE WHEN MOD(n, 11) = 0 THEN NULL ELSE MOD(n + 6, 100) + 1 END,
    CONCAT('Task ', n),
    CASE MOD(n, 3) WHEN 0 THEN 'done' WHEN 1 THEN 'todo' ELSE 'in_progress' END,
    CASE WHEN MOD(n, 3) = 0 THEN TIMESTAMP('2026-07-01') + INTERVAL MOD(n, 35) DAY ELSE NULL END,
    TIMESTAMP('2026-06-01') + INTERVAL MOD(n, 65) DAY
FROM seq;

INSERT INTO task_history (task_id, author_id, event_type, old_values, new_values, created_at)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 100000
)
SELECT
    MOD(n - 1, 50000) + 1,
    MOD(n - 1, 100) + 1,
    'status_changed',
    JSON_OBJECT('status', 'todo'),
    JSON_OBJECT('status', 'in_progress'),
    TIMESTAMP('2026-06-01') + INTERVAL MOD(n, 65) DAY
FROM seq;

INSERT INTO task_comments (task_id, author_id, body, created_at)
WITH RECURSIVE seq(n) AS (
    SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 100000
)
SELECT
    MOD(n - 1, 50000) + 1,
    MOD(n + 10, 100) + 1,
    CONCAT('Comment ', n),
    TIMESTAMP('2026-06-01') + INTERVAL MOD(n, 65) DAY
FROM seq;

ANALYZE TABLE users, teams, team_members, tasks, task_history, task_comments;

-- User's team list. A point membership check with both ids can instead use the
-- existing unique (team_id, user_id) index because both columns are equalities.
EXPLAIN ANALYZE
SELECT team_id, role FROM team_members WHERE user_id = 42;

-- Team member list filtered by role.
EXPLAIN ANALYZE
SELECT user_id FROM team_members WHERE team_id = 2 AND role = 'admin';

-- Main task list. The final id ordering makes pagination deterministic; MySQL
-- can use the index for filtering even if it chooses a small filesort for id.
EXPLAIN ANALYZE
SELECT id, title, status, assignee_id, created_at
FROM tasks
WHERE team_id = 2 AND status = 'todo' AND assignee_id = 8
ORDER BY id DESC
LIMIT 50;

-- Team activity window.
EXPLAIN ANALYZE
SELECT id, title, created_at
FROM tasks
WHERE team_id = 2
  AND created_at >= '2026-07-01' AND created_at < '2026-08-01'
ORDER BY created_at DESC
LIMIT 50;

-- Tasks created by one user in one team during a calendar month.
EXPLAIN ANALYZE
SELECT COUNT(*)
FROM tasks
WHERE created_by = 42 AND team_id = 2
  AND created_at >= '2026-07-01' AND created_at < '2026-08-01';

-- Completion report. No function is applied to completed_at, preserving the
-- range scan on the second index column.
EXPLAIN ANALYZE
SELECT team_id, COUNT(*)
FROM tasks
WHERE status = 'done'
  AND completed_at >= '2026-07-25' AND completed_at < '2026-08-01'
GROUP BY team_id;

EXPLAIN ANALYZE
SELECT id, event_type, created_at
FROM task_history
WHERE task_id = 100
ORDER BY created_at DESC;

EXPLAIN ANALYZE
SELECT id, author_id, body, created_at
FROM task_comments
WHERE task_id = 100
ORDER BY created_at DESC;
