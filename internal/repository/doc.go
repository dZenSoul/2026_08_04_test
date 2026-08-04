// Package repository defines persistence interfaces and implementations.
package repository

import (
	"context"
	"time"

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

// TaskRepository owns authorization-sensitive transactions so membership,
// task updates and audit records cannot be changed between separate calls.
type TaskRepository interface {
	Create(ctx context.Context, actorID uint64, input domain.CreateTask) (domain.Task, error)
	List(ctx context.Context, actorID uint64, filter domain.TaskFilter) (domain.TaskPage, error)
	Update(ctx context.Context, actorID, taskID uint64, input domain.UpdateTask) (domain.Task, error)
	History(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.HistoryPage, error)
}

// CommentRepository performs task authorization together with comment storage
// so a task cannot disappear or change teams between those operations.
type CommentRepository interface {
	Create(ctx context.Context, actorID, taskID uint64, body string) (domain.TaskComment, error)
	List(ctx context.Context, actorID, taskID uint64, page, pageSize int) (domain.CommentPage, error)
}

// ReportRepository performs report authorization in the same SQL statement as
// data selection, preventing results from teams unavailable to the actor.
type ReportRepository interface {
	TeamActivity(ctx context.Context, actorID uint64, from, to time.Time) ([]domain.TeamActivityReport, error)
	TopCreators(ctx context.Context, actorID uint64, from, to time.Time) ([]domain.TopCreatorReport, error)
	AssigneeIntegrity(ctx context.Context, actorID, teamID uint64) ([]domain.AssigneeIntegrityReport, error)
}
