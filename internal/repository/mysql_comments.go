package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dzensoul/taskservice/internal/domain"
)

type MySQLCommentRepository struct{ db *sql.DB }

func NewMySQLCommentRepository(db *sql.DB) *MySQLCommentRepository {
	return &MySQLCommentRepository{db: db}
}

func scanComment(row interface{ Scan(...any) error }) (domain.TaskComment, error) {
	var comment domain.TaskComment
	err := row.Scan(&comment.ID, &comment.TaskID, &comment.AuthorID, &comment.Body, &comment.CreatedAt)
	return comment, err
}

func taskTeamTx(ctx context.Context, tx *sql.Tx, taskID uint64) (uint64, error) {
	var teamID uint64
	err := tx.QueryRowContext(ctx, `SELECT team_id FROM tasks WHERE id=? FOR SHARE`, taskID).Scan(&teamID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find comment task: %w", err)
	}
	return teamID, nil
}

func (r *MySQLCommentRepository) Create(ctx context.Context, actorID, taskID uint64, body string) (comment domain.TaskComment, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return comment, fmt.Errorf("begin create comment: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	teamID, err := taskTeamTx(ctx, tx, taskID)
	if err != nil {
		return comment, err
	}
	if _, err = memberRoleTx(ctx, tx, teamID, actorID); err != nil {
		return comment, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO task_comments (task_id, author_id, body) VALUES (?, ?, ?)`, taskID, actorID, body)
	if err != nil {
		return comment, fmt.Errorf("create task comment: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return comment, fmt.Errorf("read created comment ID: %w", err)
	}
	comment, err = scanComment(tx.QueryRowContext(ctx, `SELECT id, task_id, author_id, body, created_at FROM task_comments WHERE id=?`, id))
	if err != nil {
		return comment, fmt.Errorf("read created comment: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return comment, fmt.Errorf("commit create comment: %w", err)
	}
	return comment, nil
}

func (r *MySQLCommentRepository) List(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.CommentPage, error) {
	var allowed int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM tasks t JOIN team_members tm ON tm.team_id=t.team_id AND tm.user_id=? WHERE t.id=?`, actorID, taskID).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if checkErr := r.db.QueryRowContext(ctx, `SELECT 1 FROM tasks WHERE id=?`, taskID).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return domain.CommentPage{}, domain.ErrNotFound
		} else if checkErr != nil {
			return domain.CommentPage{}, fmt.Errorf("check comment task: %w", checkErr)
		}
		return domain.CommentPage{}, domain.ErrForbidden
	}
	if err != nil {
		return domain.CommentPage{}, fmt.Errorf("authorize task comments: %w", err)
	}
	var total uint64
	if err = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_comments WHERE task_id=?`, taskID).Scan(&total); err != nil {
		return domain.CommentPage{}, fmt.Errorf("count task comments: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, task_id, author_id, body, created_at FROM task_comments WHERE task_id=? ORDER BY created_at ASC, id ASC LIMIT ? OFFSET ?`, taskID, pageSize, (page-1)*pageSize)
	if err != nil {
		return domain.CommentPage{}, fmt.Errorf("list task comments: %w", err)
	}
	defer rows.Close()
	items := make([]domain.TaskComment, 0)
	for rows.Next() {
		comment, scanErr := scanComment(rows)
		if scanErr != nil {
			return domain.CommentPage{}, fmt.Errorf("scan task comment: %w", scanErr)
		}
		items = append(items, comment)
	}
	if err = rows.Err(); err != nil {
		return domain.CommentPage{}, fmt.Errorf("iterate task comments: %w", err)
	}
	return domain.CommentPage{Items: items, Page: page, PageSize: pageSize, Total: total}, nil
}
