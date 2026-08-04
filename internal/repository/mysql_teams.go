package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dzensoul/taskservice/internal/domain"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

type MySQLTeamRepository struct{ db *sql.DB }

func NewMySQLTeamRepository(db *sql.DB) *MySQLTeamRepository { return &MySQLTeamRepository{db: db} }

func (r *MySQLTeamRepository) CreateWithOwner(ctx context.Context, team *domain.Team, ownerID uint64) (err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create team transaction: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	result, err := tx.ExecContext(ctx, `INSERT INTO teams (name, created_by) VALUES (?, ?)`, team.Name, ownerID)
	if err != nil {
		return fmt.Errorf("create team: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("read created team ID: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`, id, ownerID, domain.RoleOwner); err != nil {
		return fmt.Errorf("add team owner: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit create team: %w", err)
	}
	team.ID, team.CreatedBy, team.Role = uint64(id), ownerID, domain.RoleOwner
	return nil
}

func (r *MySQLTeamRepository) ListByUser(ctx context.Context, userID uint64) ([]domain.Team, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT t.id, t.name, t.created_by, tm.role, t.created_at FROM teams t JOIN team_members tm ON tm.team_id=t.id WHERE tm.user_id=? ORDER BY t.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user teams: %w", err)
	}
	defer rows.Close()
	teams := make([]domain.Team, 0)
	for rows.Next() {
		var team domain.Team
		if err := rows.Scan(&team.ID, &team.Name, &team.CreatedBy, &team.Role, &team.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user team: %w", err)
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user teams: %w", err)
	}
	return teams, nil
}

func (r *MySQLTeamRepository) MemberRole(ctx context.Context, teamID, userID uint64) (domain.Role, error) {
	var role domain.Role
	err := r.db.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id=? AND user_id=?`, teamID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find team member role: %w", err)
	}
	return role, nil
}

func (r *MySQLTeamRepository) AddMember(ctx context.Context, member domain.TeamMember) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO team_members (team_id, user_id, role) VALUES (?, ?, ?)`, member.TeamID, member.UserID, member.Role)
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return domain.ErrConflict
		}
		return fmt.Errorf("add team member: %w", err)
	}
	return nil
}
