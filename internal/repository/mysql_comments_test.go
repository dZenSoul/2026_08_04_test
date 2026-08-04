package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

func TestMySQLCommentRepositoryIntegration(t *testing.T) {
	rawDSN := os.Getenv("TASKSERVICE_TEST_MYSQL_DSN")
	if rawDSN == "" {
		t.Skip("TASKSERVICE_TEST_MYSQL_DSN is not set")
	}
	config, err := mysqlDriver.ParseDSN(rawDSN)
	if err != nil {
		t.Fatal(err)
	}
	config.ParseTime = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	owner := insertCommentTestUser(t, db, "comment-owner")
	outsider := insertCommentTestUser(t, db, "comment-outsider")
	defer func() {
		_, _ = db.Exec(`DELETE FROM users WHERE id IN (?, ?)`, owner, outsider)
	}()
	teamResult, err := db.Exec(`INSERT INTO teams (name, owner_id) VALUES ('comment integration', ?)`, owner)
	if err != nil {
		t.Fatal(err)
	}
	teamRaw, _ := teamResult.LastInsertId()
	teamID := uint64(teamRaw)
	defer func() { _, _ = db.Exec(`DELETE FROM teams WHERE id=?`, teamID) }()
	if _, err = db.Exec(`INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, 'owner')`, teamID, owner); err != nil {
		t.Fatal(err)
	}
	taskResult, err := db.Exec(`INSERT INTO tasks (team_id, created_by, title) VALUES (?, ?, 'comment integration')`, teamID, owner)
	if err != nil {
		t.Fatal(err)
	}
	taskRaw, _ := taskResult.LastInsertId()
	taskID := uint64(taskRaw)
	defer func() { _, _ = db.Exec(`DELETE FROM tasks WHERE id=?`, taskID) }()

	repository := NewMySQLCommentRepository(db)
	first, err := repository.Create(ctx, owner, taskID, "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := repository.Create(ctx, owner, taskID, "second")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Exec(`DELETE FROM task_comments WHERE task_id=?`, taskID) }()
	page, err := repository.List(ctx, owner, taskID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].ID != first.ID || second.ID <= first.ID {
		t.Fatalf("unexpected stable page: %+v", page)
	}
	if _, err = repository.List(ctx, outsider, taskID, 1, 20); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("outsider error = %v, want forbidden", err)
	}
	if _, err = repository.Create(ctx, outsider, taskID, "forbidden"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("outsider create error = %v, want forbidden", err)
	}
	if _, err = repository.Create(ctx, owner, ^uint64(0), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing task error = %v, want not found", err)
	}
}

func insertCommentTestUser(t *testing.T, db *sql.DB, prefix string) uint64 {
	t.Helper()
	result, err := db.Exec(`INSERT INTO users (email, password_hash, name) VALUES (CONCAT(?, '-', UUID(), '@example.test'), 'hash', ?)`, prefix, prefix)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return uint64(id)
}
