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

// TeamRepository keeps transaction details out of the service layer.
type TeamRepository interface {
	CreateWithOwner(ctx context.Context, team *domain.Team, ownerID uint64) error
	ListByUser(ctx context.Context, userID uint64) ([]domain.Team, error)
	MemberRole(ctx context.Context, teamID, userID uint64) (domain.Role, error)
	AddMember(ctx context.Context, member domain.TeamMember) error
}
