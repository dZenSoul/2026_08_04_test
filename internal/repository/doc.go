// Package repository defines persistence interfaces and implementations.
package repository

import (
	"context"

	"github.com/dzensoul/taskservice/internal/domain"
)

type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	FindByID(ctx context.Context, id uint64) (domain.User, error)
}
