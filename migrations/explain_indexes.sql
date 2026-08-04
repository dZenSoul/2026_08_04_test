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

-- Full team report: participant and task aggregates are calculated separately,
-- so joining them cannot multiply either counter.
EXPLAIN ANALYZE
SELECT t.id, t.name, COALESCE(m.member_count, 0), COALESCE(c.completed_count, 0)
FROM teams t
JOIN team_members access ON access.team_id = t.id AND access.user_id = 42
LEFT JOIN (
    SELECT team_id, COUNT(*) AS member_count
    FROM team_members
    GROUP BY team_id
) m ON m.team_id = t.id
LEFT JOIN (
    SELECT team_id, COUNT(*) AS completed_count
    FROM tasks
    WHERE status = 'done'
      AND completed_at >= '2026-07-25' AND completed_at < '2026-08-01'
    GROUP BY team_id
) c ON c.team_id = t.id
ORDER BY t.name, t.id;

-- Top three includes current members with zero tasks. user_id is the stable
-- tie-breaker for equal counters.
EXPLAIN ANALYZE
WITH accessible_teams AS (
    SELECT team_id FROM team_members WHERE user_id = 42
), creator_counts AS (
    SELECT tm.team_id, tm.user_id, COUNT(t.id) AS task_count
    FROM team_members tm
    JOIN accessible_teams access ON access.team_id = tm.team_id
    LEFT JOIN tasks t ON t.team_id = tm.team_id
                     AND t.created_by = tm.user_id
                     AND t.created_at >= '2026-07-01' AND t.created_at < '2026-08-01'
    GROUP BY tm.team_id, tm.user_id
), ranked AS (
    SELECT team_id, user_id, task_count,
           ROW_NUMBER() OVER (PARTITION BY team_id ORDER BY task_count DESC, user_id ASC) AS row_num
    FROM creator_counts
)
SELECT team_id, user_id, task_count, row_num
FROM ranked
WHERE row_num <= 3
ORDER BY team_id, row_num, user_id;

-- Integrity diagnostic uses the unique membership index for NOT EXISTS.
EXPLAIN ANALYZE
SELECT t.id, t.team_id, t.assignee_id, t.title
FROM tasks t
WHERE t.team_id = 2
  AND t.assignee_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM team_members tm
      WHERE tm.team_id = t.team_id AND tm.user_id = t.assignee_id
  )
ORDER BY t.id;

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
