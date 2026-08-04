package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

type MySQLTaskRepository struct{ db *sql.DB }

func NewMySQLTaskRepository(db *sql.DB) *MySQLTaskRepository { return &MySQLTaskRepository{db: db} }

const taskColumns = `id, team_id, created_by, assignee_id, title, description, status, completed_at, created_at, updated_at`

func scanTask(row interface{ Scan(...any) error }) (domain.Task, error) {
	var task domain.Task
	var assignee sql.NullInt64
	var description sql.NullString
	var completed sql.NullTime
	err := row.Scan(&task.ID, &task.TeamID, &task.CreatedBy, &assignee, &task.Title, &description, &task.Status, &completed, &task.CreatedAt, &task.UpdatedAt)
	if assignee.Valid {
		v := uint64(assignee.Int64)
		task.AssigneeID = &v
	}
	if description.Valid {
		v := description.String
		task.Description = &v
	}
	if completed.Valid {
		v := completed.Time
		task.CompletedAt = &v
	}
	return task, err
}

func memberRoleTx(ctx context.Context, tx *sql.Tx, teamID, userID uint64) (domain.Role, error) {
	var role domain.Role
	err := tx.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id=? AND user_id=? FOR SHARE`, teamID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrForbidden
	}
	if err != nil {
		return "", fmt.Errorf("find task team membership: %w", err)
	}
	return role, nil
}

func (r *MySQLTaskRepository) Create(ctx context.Context, actorID uint64, input domain.CreateTask) (task domain.Task, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return task, fmt.Errorf("begin create task: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = memberRoleTx(ctx, tx, input.TeamID, actorID); err != nil {
		return task, err
	}
	if input.AssigneeID != nil {
		if _, err = memberRoleTx(ctx, tx, input.TeamID, *input.AssigneeID); err != nil {
			if errors.Is(err, domain.ErrForbidden) {
				return task, fmt.Errorf("%w: assignee is not a team member", domain.ErrValidation)
			}
			return task, err
		}
	}
	var completed any
	if input.Status == domain.TaskStatusDone {
		completed = time.Now().UTC()
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO tasks (team_id, created_by, assignee_id, title, description, status, completed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, input.TeamID, actorID, input.AssigneeID, input.Title, input.Description, input.Status, completed)
	if err != nil {
		return task, fmt.Errorf("create task: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return task, fmt.Errorf("read created task ID: %w", err)
	}
	task, err = scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=?`, id))
	if err != nil {
		return task, fmt.Errorf("read created task: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return task, fmt.Errorf("commit create task: %w", err)
	}
	return task, nil
}

func (r *MySQLTaskRepository) List(ctx context.Context, actorID uint64, filter domain.TaskFilter) (domain.TaskPage, error) {
	if err := r.AuthorizeList(ctx, actorID, filter.TeamID); err != nil {
		return domain.TaskPage{}, err
	}
	where := []string{"t.team_id=?", "tm.user_id=?"}
	args := []any{filter.TeamID, actorID}
	if filter.Status != nil {
		where = append(where, "t.status=?")
		args = append(args, *filter.Status)
	}
	if filter.AssigneeID != nil {
		where = append(where, "t.assignee_id=?")
		args = append(args, *filter.AssigneeID)
	}
	clause := strings.Join(where, " AND ")
	var total uint64
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks t JOIN team_members tm ON tm.team_id=t.team_id WHERE `+clause, args...).Scan(&total)
	if err != nil {
		return domain.TaskPage{}, fmt.Errorf("count tasks: %w", err)
	}
	args = append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)
	rows, err := r.db.QueryContext(ctx, `SELECT t.`+strings.ReplaceAll(taskColumns, ", ", ", t.")+` FROM tasks t JOIN team_members tm ON tm.team_id=t.team_id WHERE `+clause+` ORDER BY t.created_at DESC, t.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return domain.TaskPage{}, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()
	items := make([]domain.Task, 0)
	for rows.Next() {
		task, scanErr := scanTask(rows)
		if scanErr != nil {
			return domain.TaskPage{}, fmt.Errorf("scan task: %w", scanErr)
		}
		items = append(items, task)
	}
	if err = rows.Err(); err != nil {
		return domain.TaskPage{}, fmt.Errorf("iterate tasks: %w", err)
	}
	return domain.TaskPage{Items: items, Page: filter.Page, PageSize: filter.PageSize, Total: total}, nil
}

// AuthorizeList is deliberately separate so the service can validate access
// before consulting Redis.
func (r *MySQLTaskRepository) AuthorizeList(ctx context.Context, actorID, teamID uint64) error {
	var member int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM team_members WHERE team_id=? AND user_id=?`, teamID, actorID).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("authorize task list: %w", err)
	}
	return nil
}

func changedValues(old, next domain.Task) (map[string]any, map[string]any) {
	before, after := map[string]any{}, map[string]any{}
	add := func(name string, a, b any) { before[name], after[name] = a, b }
	if old.Title != next.Title {
		add("title", old.Title, next.Title)
	}
	if !equalStringPtr(old.Description, next.Description) {
		add("description", old.Description, next.Description)
	}
	if !equalUintPtr(old.AssigneeID, next.AssigneeID) {
		add("assignee_id", old.AssigneeID, next.AssigneeID)
	}
	if old.Status != next.Status {
		add("status", old.Status, next.Status)
	}
	if !equalTimePtr(old.CompletedAt, next.CompletedAt) {
		add("completed_at", old.CompletedAt, next.CompletedAt)
	}
	return before, after
}

func equalStringPtr(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
func equalUintPtr(a, b *uint64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func equalTimePtr(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

func canEditTask(role domain.Role, actorID uint64, task domain.Task) bool {
	return role == domain.RoleOwner || role == domain.RoleAdmin || actorID == task.CreatedBy || task.AssigneeID != nil && actorID == *task.AssigneeID
}

func (r *MySQLTaskRepository) Update(ctx context.Context, actorID, taskID uint64, input domain.UpdateTask) (task domain.Task, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return task, fmt.Errorf("begin update task: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	current, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=? FOR UPDATE`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return task, domain.ErrNotFound
	}
	if err != nil {
		return task, fmt.Errorf("lock task: %w", err)
	}
	role, err := memberRoleTx(ctx, tx, current.TeamID, actorID)
	if err != nil {
		return task, err
	}
	if !canEditTask(role, actorID, current) {
		return task, domain.ErrForbidden
	}
	next := current
	if input.Title != nil {
		next.Title = *input.Title
	}
	if input.SetDescription {
		next.Description = input.Description
	}
	if input.SetAssignee {
		if input.AssigneeID != nil {
			if _, err = memberRoleTx(ctx, tx, current.TeamID, *input.AssigneeID); err != nil {
				if errors.Is(err, domain.ErrForbidden) {
					return task, fmt.Errorf("%w: assignee is not a team member", domain.ErrValidation)
				}
				return task, err
			}
		}
		next.AssigneeID = input.AssigneeID
	}
	if input.Status != nil {
		if !current.Status.CanTransitionTo(*input.Status) {
			return task, fmt.Errorf("%w: invalid status transition", domain.ErrValidation)
		}
		next.Status = *input.Status
		if next.Status == domain.TaskStatusDone && current.Status != domain.TaskStatusDone {
			now := time.Now().UTC()
			next.CompletedAt = &now
		}
		if next.Status != domain.TaskStatusDone {
			next.CompletedAt = nil
		}
	}
	oldValues, newValues := changedValues(current, next)
	if len(oldValues) == 0 {
		if err = tx.Commit(); err != nil {
			return task, fmt.Errorf("commit unchanged task: %w", err)
		}
		return current, nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE tasks SET title=?, description=?, assignee_id=?, status=?, completed_at=? WHERE id=?`, next.Title, next.Description, next.AssigneeID, next.Status, next.CompletedAt, taskID)
	if err != nil {
		return task, fmt.Errorf("update task: %w", err)
	}
	oldJSON, _ := json.Marshal(oldValues)
	newJSON, _ := json.Marshal(newValues)
	_, err = tx.ExecContext(ctx, `INSERT INTO task_history (task_id, changed_by, event_type, old_values, new_values) VALUES (?, ?, 'updated', ?, ?)`, taskID, actorID, oldJSON, newJSON)
	if err != nil {
		return task, fmt.Errorf("write task history: %w", err)
	}
	task, err = scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id=?`, taskID))
	if err != nil {
		return task, fmt.Errorf("read updated task: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return task, fmt.Errorf("commit update task: %w", err)
	}
	return task, nil
}

func (r *MySQLTaskRepository) History(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.HistoryPage, error) {
	var allowed int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM tasks t JOIN team_members tm ON tm.team_id=t.team_id AND tm.user_id=? WHERE t.id=?`, actorID, taskID).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if e := r.db.QueryRowContext(ctx, `SELECT 1 FROM tasks WHERE id=?`, taskID).Scan(&exists); errors.Is(e, sql.ErrNoRows) {
			return domain.HistoryPage{}, domain.ErrNotFound
		} else if e != nil {
			return domain.HistoryPage{}, fmt.Errorf("check task: %w", e)
		}
		return domain.HistoryPage{}, domain.ErrForbidden
	}
	if err != nil {
		return domain.HistoryPage{}, fmt.Errorf("authorize task history: %w", err)
	}
	var total uint64
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_history WHERE task_id=?`, taskID).Scan(&total); err != nil {
		return domain.HistoryPage{}, fmt.Errorf("count task history: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, task_id, changed_by, event_type, old_values, new_values, created_at FROM task_history WHERE task_id=? ORDER BY created_at ASC, id ASC LIMIT ? OFFSET ?`, taskID, pageSize, (page-1)*pageSize)
	if err != nil {
		return domain.HistoryPage{}, fmt.Errorf("list task history: %w", err)
	}
	defer rows.Close()
	items := make([]domain.TaskHistory, 0)
	for rows.Next() {
		var h domain.TaskHistory
		if err = rows.Scan(&h.ID, &h.TaskID, &h.ChangedBy, &h.EventType, &h.OldValues, &h.NewValues, &h.CreatedAt); err != nil {
			return domain.HistoryPage{}, fmt.Errorf("scan task history: %w", err)
		}
		items = append(items, h)
	}
	if err = rows.Err(); err != nil {
		return domain.HistoryPage{}, fmt.Errorf("iterate task history: %w", err)
	}
	return domain.HistoryPage{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}
