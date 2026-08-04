//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

var fixtureSequence atomic.Uint64

type taskFixture struct {
	teamID, taskID                  uint64
	owner, admin, creator, assignee uint64
	unrelatedMember, outsider       uint64
}

func newTaskFixture(t *testing.T) taskFixture {
	t.Helper()
	ctx := context.Background()
	stamp := fmt.Sprintf("%d-%d", time.Now().UnixNano(), fixtureSequence.Add(1))
	insertUser := func(name string) uint64 {
		result, err := integrationDB.ExecContext(ctx,
			`INSERT INTO users(email,password_hash,name) VALUES (?, 'hash', ?)`,
			name+"-"+stamp+"@example.test", name)
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return uint64(id)
	}
	f := taskFixture{
		owner: insertUser("owner"), admin: insertUser("admin"),
		creator: insertUser("creator"), assignee: insertUser("assignee"),
		unrelatedMember: insertUser("member"), outsider: insertUser("outsider"),
	}
	result, err := integrationDB.ExecContext(ctx, `INSERT INTO teams(name,created_by) VALUES (?,?)`, "team-"+stamp, f.owner)
	if err != nil {
		t.Fatal(err)
	}
	teamID, _ := result.LastInsertId()
	f.teamID = uint64(teamID)
	for _, member := range []struct {
		id   uint64
		role domain.Role
	}{
		{f.owner, domain.RoleOwner}, {f.admin, domain.RoleAdmin},
		{f.creator, domain.RoleMember}, {f.assignee, domain.RoleMember},
		{f.unrelatedMember, domain.RoleMember},
	} {
		if _, err = integrationDB.ExecContext(ctx, `INSERT INTO team_members(team_id,user_id,role) VALUES (?,?,?)`, f.teamID, member.id, member.role); err != nil {
			t.Fatal(err)
		}
	}
	result, err = integrationDB.ExecContext(ctx, `INSERT INTO tasks(team_id,created_by,assignee_id,title,status) VALUES (?,?,?,'original','todo')`, f.teamID, f.creator, f.assignee)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := result.LastInsertId()
	f.taskID = uint64(taskID)
	t.Cleanup(func() {
		_, _ = integrationDB.Exec(`DELETE FROM task_history WHERE task_id=?`, f.taskID)
		_, _ = integrationDB.Exec(`DELETE FROM tasks WHERE team_id=?`, f.teamID)
		_, _ = integrationDB.Exec(`DELETE FROM team_members WHERE team_id=?`, f.teamID)
		_, _ = integrationDB.Exec(`DELETE FROM teams WHERE id=?`, f.teamID)
		for _, id := range []uint64{f.owner, f.admin, f.creator, f.assignee, f.unrelatedMember, f.outsider} {
			_, _ = integrationDB.Exec(`DELETE FROM users WHERE id=?`, id)
		}
	})
	return f
}

func TestMySQLTaskUpdateRoleMatrixAndAssigneeMembership(t *testing.T) {
	f := newTaskFixture(t)
	repository := NewMySQLTaskRepository(integrationDB)
	ctx := context.Background()

	for name, actor := range map[string]uint64{
		"owner": f.owner, "admin": f.admin, "creator": f.creator, "assignee": f.assignee,
	} {
		t.Run(name+" can update", func(t *testing.T) {
			title := "updated-by-" + name
			if _, err := repository.Update(ctx, actor, f.taskID, domain.UpdateTask{Title: &title}); err != nil {
				t.Fatalf("Update() error = %v", err)
			}
		})
	}
	t.Run("unrelated member cannot update", func(t *testing.T) {
		title := "forbidden"
		if _, err := repository.Update(ctx, f.unrelatedMember, f.taskID, domain.UpdateTask{Title: &title}); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("Update() error = %v, want forbidden", err)
		}
	})
	t.Run("outsider cannot update", func(t *testing.T) {
		title := "forbidden"
		if _, err := repository.Update(ctx, f.outsider, f.taskID, domain.UpdateTask{Title: &title}); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("Update() error = %v, want forbidden", err)
		}
	})
	t.Run("outsider cannot be assigned", func(t *testing.T) {
		before := 0
		if err := integrationDB.QueryRow(`SELECT COUNT(*) FROM tasks WHERE team_id=?`, f.teamID).Scan(&before); err != nil {
			t.Fatal(err)
		}
		_, err := repository.Create(ctx, f.owner, domain.CreateTask{TeamID: f.teamID, AssigneeID: &f.outsider, Title: "invalid", Status: domain.TaskStatusTodo})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("Create() error = %v, want validation", err)
		}
		after := 0
		if err = integrationDB.QueryRow(`SELECT COUNT(*) FROM tasks WHERE team_id=?`, f.teamID).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before {
			t.Fatalf("task count changed from %d to %d", before, after)
		}
	})
}

func TestMySQLTaskUpdateRollsBackWhenHistoryWriteFails(t *testing.T) {
	f := newTaskFixture(t)
	ctx := context.Background()
	// A deliberately narrow column makes the repository's fixed event type
	// "updated" fail in strict SQL mode, without requiring SUPER privileges for
	// CREATE TRIGGER when binary logging is enabled in the MySQL image.
	_, err := integrationDB.ExecContext(ctx, `ALTER TABLE task_history MODIFY event_type VARCHAR(3) NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, restoreErr := integrationDB.Exec(`ALTER TABLE task_history MODIFY event_type VARCHAR(50) NOT NULL`); restoreErr != nil {
			t.Errorf("restore task_history schema: %v", restoreErr)
		}
	})

	title := "must-roll-back"
	if _, err = NewMySQLTaskRepository(integrationDB).Update(ctx, f.owner, f.taskID, domain.UpdateTask{Title: &title}); err == nil {
		t.Fatal("Update() succeeded despite rejected history insert")
	}
	var stored string
	var historyCount int
	if err = integrationDB.QueryRowContext(ctx, `SELECT title FROM tasks WHERE id=?`, f.taskID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err = integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_history WHERE task_id=?`, f.taskID).Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if stored != "original" || historyCount != 0 {
		t.Fatalf("rollback state: title=%q history=%d", stored, historyCount)
	}
}

func TestMySQLTaskConcurrentUpdatesAreSerialized(t *testing.T) {
	f := newTaskFixture(t)
	repository := NewMySQLTaskRepository(integrationDB)
	start := make(chan struct{})
	errorsChannel := make(chan error, 2)
	var wg sync.WaitGroup
	for _, title := range []string{"concurrent-a", "concurrent-b"} {
		wg.Add(1)
		go func(title string) {
			defer wg.Done()
			<-start
			_, err := repository.Update(context.Background(), f.owner, f.taskID, domain.UpdateTask{Title: &title})
			errorsChannel <- err
		}(title)
	}
	close(start)
	wg.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatalf("concurrent Update() error = %v", err)
		}
	}
	var count int
	if err := integrationDB.QueryRow(`SELECT COUNT(*) FROM task_history WHERE task_id=?`, f.taskID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("history count = %d, want 2", count)
	}
}
