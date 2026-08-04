package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	_ "github.com/go-sql-driver/mysql"
)

func TestMySQLReportsIntegration(t *testing.T) {
	dsn := os.Getenv("REPORT_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("REPORT_TEST_MYSQL_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("REPORT_TEST_APPLY_MIGRATIONS") == "1" {
		applyReportTestMigrations(t, db)
	}

	stamp := time.Now().UTC().UnixNano()
	insertUser := func(name string) uint64 {
		t.Helper()
		result, insertErr := db.ExecContext(ctx, `INSERT INTO users (email, password_hash, name) VALUES (?, 'integration-hash', ?)`, fmt.Sprintf("reports-%d-%s@example.test", stamp, name), name)
		if insertErr != nil {
			t.Fatal(insertErr)
		}
		id, insertErr := result.LastInsertId()
		if insertErr != nil {
			t.Fatal(insertErr)
		}
		return uint64(id)
	}
	actor := insertUser("actor")
	creatorA := insertUser("creator-a")
	creatorB := insertUser("creator-b")
	zeroCreator := insertUser("zero-creator")
	outsider := insertUser("outsider")
	hiddenOwner := insertUser("hidden-owner")
	userIDs := []uint64{actor, creatorA, creatorB, zeroCreator, outsider, hiddenOwner}

	insertTeam := func(name string, owner uint64) uint64 {
		t.Helper()
		result, insertErr := db.ExecContext(ctx, `INSERT INTO teams (name, owner_id) VALUES (?, ?)`, name, owner)
		if insertErr != nil {
			t.Fatal(insertErr)
		}
		id, _ := result.LastInsertId()
		return uint64(id)
	}
	teamID := insertTeam(fmt.Sprintf("reports-visible-%d", stamp), actor)
	hiddenTeamID := insertTeam(fmt.Sprintf("reports-hidden-%d", stamp), hiddenOwner)
	teamIDs := []uint64{teamID, hiddenTeamID}
	t.Cleanup(func() {
		for _, id := range teamIDs {
			_, _ = db.Exec(`DELETE FROM tasks WHERE team_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM team_members WHERE team_id = ?`, id)
			_, _ = db.Exec(`DELETE FROM teams WHERE id = ?`, id)
		}
		for _, id := range userIDs {
			_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
		}
	})

	for _, member := range []struct {
		team, user uint64
		role       domain.Role
	}{{teamID, actor, domain.RoleOwner}, {teamID, creatorA, domain.RoleMember}, {teamID, creatorB, domain.RoleMember}, {teamID, zeroCreator, domain.RoleMember}, {hiddenTeamID, hiddenOwner, domain.RoleOwner}} {
		if _, err = db.ExecContext(ctx, `INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`, member.team, member.user, member.role); err != nil {
			t.Fatal(err)
		}
	}

	from := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	insertTask := func(team, creator uint64, assignee any, title string, status domain.TaskStatus, created, completed any) {
		t.Helper()
		_, insertErr := db.ExecContext(ctx, `INSERT INTO tasks (team_id, created_by, assignee_id, title, status, created_at, completed_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, team, creator, assignee, title, status, created, completed)
		if insertErr != nil {
			t.Fatal(insertErr)
		}
	}
	insertTask(teamID, creatorA, creatorA, "a-1", domain.TaskStatusDone, from, from)
	insertTask(teamID, creatorA, outsider, "a-2-anomaly", domain.TaskStatusDone, from.Add(time.Hour), to.Add(-time.Microsecond))
	insertTask(teamID, creatorB, creatorB, "b-1", domain.TaskStatusTodo, from.Add(2*time.Hour), nil)
	insertTask(teamID, creatorB, creatorB, "b-2", domain.TaskStatusDone, from.Add(3*time.Hour), to)
	insertTask(hiddenTeamID, hiddenOwner, hiddenOwner, "hidden", domain.TaskStatusDone, from, from)

	reports := NewMySQLReportRepository(db)
	activity, err := reports.TeamActivity(ctx, actor, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(activity) != 1 || activity[0].TeamID != teamID || activity[0].MemberCount != 4 || activity[0].CompletedTasks != 2 {
		t.Fatalf("unexpected team activity: %#v", activity)
	}

	top, err := reports.TopCreators(ctx, actor, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(top) != 3 || top[0].UserID != creatorA || top[0].TaskCount != 2 || top[1].UserID != creatorB || top[1].TaskCount != 2 || top[2].TaskCount != 0 {
		t.Fatalf("unexpected top creators: %#v", top)
	}

	anomalies, err := reports.AssigneeIntegrity(ctx, actor, teamID)
	if err != nil {
		t.Fatal(err)
	}
	if len(anomalies) != 1 || anomalies[0].AssigneeID != outsider {
		t.Fatalf("unexpected integrity report: %#v", anomalies)
	}
	if _, err = reports.AssigneeIntegrity(ctx, creatorA, teamID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member integrity access error = %v, want forbidden", err)
	}

	explainReportQuery(t, db, "team activity", teamActivitySQL, actor, from, to)
	explainReportQuery(t, db, "top creators", topCreatorsSQL, actor, from, to)
	explainReportQuery(t, db, "assignee integrity", assigneeIntegritySQL, teamID, actor)
}

func explainReportQuery(t *testing.T, db *sql.DB, name, query string, args ...any) {
	t.Helper()
	rows, err := db.Query("EXPLAIN ANALYZE "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN ANALYZE %s: %v", name, err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err = rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if plan.Len() == 0 {
		t.Fatalf("EXPLAIN ANALYZE %s returned an empty plan", name)
	}
	t.Logf("EXPLAIN ANALYZE %s:\n%s", name, plan.String())
}

func applyReportTestMigrations(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, name := range []string{"000001_create_schema.up.sql", "000002_add_query_indexes.up.sql"} {
		path := filepath.Join("..", "..", "migrations", name)
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range strings.Split(string(content), ";") {
			statement = strings.TrimSpace(statement)
			if statement == "" {
				continue
			}
			if _, err = db.Exec(statement); err != nil {
				t.Fatalf("apply %s: %v", name, err)
			}
		}
	}
}
