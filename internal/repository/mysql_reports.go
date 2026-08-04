package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

type MySQLReportRepository struct{ db *sql.DB }

func NewMySQLReportRepository(db *sql.DB) *MySQLReportRepository {
	return &MySQLReportRepository{db: db}
}

const teamActivitySQL = `
SELECT t.id, t.name, COALESCE(m.member_count, 0), COALESCE(c.completed_count, 0)
FROM teams t
JOIN team_members access ON access.team_id = t.id AND access.user_id = ?
LEFT JOIN (
    SELECT team_id, COUNT(*) AS member_count
    FROM team_members
    GROUP BY team_id
) m ON m.team_id = t.id
LEFT JOIN (
    SELECT team_id, COUNT(*) AS completed_count
    FROM tasks
    WHERE status = 'done' AND completed_at >= ? AND completed_at < ?
    GROUP BY team_id
) c ON c.team_id = t.id
ORDER BY t.name ASC, t.id ASC`

func (r *MySQLReportRepository) TeamActivity(ctx context.Context, actorID uint64, from, to time.Time) ([]domain.TeamActivityReport, error) {
	rows, err := r.db.QueryContext(ctx, teamActivitySQL, actorID, from, to)
	if err != nil {
		return nil, fmt.Errorf("query team activity report: %w", err)
	}
	defer rows.Close()
	result := make([]domain.TeamActivityReport, 0)
	for rows.Next() {
		var item domain.TeamActivityReport
		if err = rows.Scan(&item.TeamID, &item.TeamName, &item.MemberCount, &item.CompletedTasks); err != nil {
			return nil, fmt.Errorf("scan team activity report: %w", err)
		}
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate team activity report: %w", err)
	}
	return result, nil
}

const topCreatorsSQL = `
WITH accessible_teams AS (
    SELECT team_id
    FROM team_members
    WHERE user_id = ?
), creator_counts AS (
    SELECT tm.team_id, tm.user_id, COUNT(t.id) AS task_count
    FROM team_members tm
    JOIN accessible_teams access ON access.team_id = tm.team_id
    LEFT JOIN tasks t ON t.team_id = tm.team_id
                     AND t.created_by = tm.user_id
                     AND t.created_at >= ? AND t.created_at < ?
    GROUP BY tm.team_id, tm.user_id
), ranked AS (
    SELECT team_id, user_id, task_count,
           ROW_NUMBER() OVER (PARTITION BY team_id ORDER BY task_count DESC, user_id ASC) AS row_num
    FROM creator_counts
)
SELECT r.team_id, tm.name, r.user_id, u.name, r.task_count, r.row_num
FROM ranked r
JOIN teams tm ON tm.id = r.team_id
JOIN users u ON u.id = r.user_id
WHERE r.row_num <= 3
ORDER BY tm.name ASC, r.team_id ASC, r.row_num ASC, r.user_id ASC`

func (r *MySQLReportRepository) TopCreators(ctx context.Context, actorID uint64, from, to time.Time) ([]domain.TopCreatorReport, error) {
	rows, err := r.db.QueryContext(ctx, topCreatorsSQL, actorID, from, to)
	if err != nil {
		return nil, fmt.Errorf("query top creators report: %w", err)
	}
	defer rows.Close()
	result := make([]domain.TopCreatorReport, 0)
	for rows.Next() {
		var item domain.TopCreatorReport
		if err = rows.Scan(&item.TeamID, &item.TeamName, &item.UserID, &item.UserName, &item.TaskCount, &item.Rank); err != nil {
			return nil, fmt.Errorf("scan top creators report: %w", err)
		}
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate top creators report: %w", err)
	}
	return result, nil
}

const assigneeIntegritySQL = `
SELECT t.id, t.team_id, t.assignee_id, t.title
FROM tasks t
WHERE t.team_id = ?
  AND EXISTS (
      SELECT 1
      FROM team_members access
      WHERE access.team_id = t.team_id AND access.user_id = ? AND access.role IN ('owner', 'admin')
  )
  AND t.assignee_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1
      FROM team_members tm
      WHERE tm.team_id = t.team_id AND tm.user_id = t.assignee_id
  )
ORDER BY t.id ASC`

func (r *MySQLReportRepository) AssigneeIntegrity(ctx context.Context, actorID, teamID uint64) ([]domain.AssigneeIntegrityReport, error) {
	var role domain.Role
	err := r.db.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id = ? AND user_id = ?`, teamID, actorID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrForbidden
	}
	if err != nil {
		return nil, fmt.Errorf("authorize assignee integrity report: %w", err)
	}
	if role != domain.RoleOwner && role != domain.RoleAdmin {
		return nil, domain.ErrForbidden
	}
	rows, err := r.db.QueryContext(ctx, assigneeIntegritySQL, teamID, actorID)
	if err != nil {
		return nil, fmt.Errorf("query assignee integrity report: %w", err)
	}
	defer rows.Close()
	result := make([]domain.AssigneeIntegrityReport, 0)
	for rows.Next() {
		var item domain.AssigneeIntegrityReport
		if err = rows.Scan(&item.TaskID, &item.TeamID, &item.AssigneeID, &item.Title); err != nil {
			return nil, fmt.Errorf("scan assignee integrity report: %w", err)
		}
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assignee integrity report: %w", err)
	}
	return result, nil
}
