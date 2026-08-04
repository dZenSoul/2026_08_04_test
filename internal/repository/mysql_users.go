package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dzensoul/taskservice/internal/domain"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

type MySQLUserRepository struct {
	db *sql.DB
}

func NewMySQLUserRepository(db *sql.DB) *MySQLUserRepository {
	return &MySQLUserRepository{db: db}
}

func (r *MySQLUserRepository) Create(ctx context.Context, user *domain.User) error {
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, name) VALUES (?, ?, ?)`,
		user.Email, user.PasswordHash, user.Name,
	)
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return domain.ErrConflict
		}
		return fmt.Errorf("create user: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("read created user ID: %w", err)
	}
	user.ID = uint64(id)
	return nil
}

func (r *MySQLUserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return r.find(ctx, `SELECT id, email, password_hash, name, created_at FROM users WHERE email = ?`, email)
}

func (r *MySQLUserRepository) FindByID(ctx context.Context, id uint64) (domain.User, error) {
	return r.find(ctx, `SELECT id, email, password_hash, name, created_at FROM users WHERE id = ?`, id)
}

func (r *MySQLUserRepository) find(ctx context.Context, query string, argument any) (domain.User, error) {
	var user domain.User
	err := r.db.QueryRowContext(ctx, query, argument).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("find user: %w", err)
	}
	return user, nil
}
