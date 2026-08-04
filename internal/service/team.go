package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/observability"
	"github.com/dzensoul/taskservice/internal/repository"
)

type EmailSender interface {
	SendTeamInvitation(ctx context.Context, email, teamName string) error
}

type TeamService struct {
	teams    repository.TeamRepository
	users    repository.UserRepository
	email    EmailSender
	observer observability.DependencyObserver
}

type TeamServiceOption func(*TeamService)

func WithTeamDependencyObserver(observer observability.DependencyObserver) TeamServiceOption {
	return func(s *TeamService) { s.observer = observer }
}

func NewTeamService(teams repository.TeamRepository, users repository.UserRepository, email EmailSender, options ...TeamServiceOption) *TeamService {
	s := &TeamService{teams: teams, users: users, email: email}
	for _, option := range options {
		option(s)
	}
	return s
}

func (s *TeamService) Create(ctx context.Context, ownerID uint64, name string) (domain.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return domain.Team{}, fmt.Errorf("%w: team name must contain 1 to 255 characters", domain.ErrValidation)
	}
	team := domain.Team{Name: name}
	if err := s.teams.CreateWithOwner(ctx, &team, ownerID); err != nil {
		return domain.Team{}, err
	}
	return team, nil
}

func (s *TeamService) List(ctx context.Context, userID uint64) ([]domain.Team, error) {
	return s.teams.ListByUser(ctx, userID)
}

// RequireRole centralizes the role matrix. Higher roles include permissions of lower roles.
func (s *TeamService) RequireRole(ctx context.Context, teamID, userID uint64, minimum domain.Role) error {
	actual, err := s.teams.MemberRole(ctx, teamID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrForbidden
		}
		return err
	}
	rank := map[domain.Role]int{domain.RoleMember: 1, domain.RoleAdmin: 2, domain.RoleOwner: 3}
	required, ok := rank[minimum]
	if !ok {
		return fmt.Errorf("unknown minimum role %q", minimum)
	}
	if rank[actual] < required {
		return domain.ErrForbidden
	}
	return nil
}

func (s *TeamService) Invite(ctx context.Context, actorID, teamID uint64, rawEmail string, role domain.Role) (domain.InvitationResult, error) {
	if err := s.RequireRole(ctx, teamID, actorID, domain.RoleAdmin); err != nil {
		return domain.InvitationResult{}, err
	}
	if role == "" {
		role = domain.RoleMember
	}
	if role != domain.RoleMember && role != domain.RoleAdmin {
		return domain.InvitationResult{}, fmt.Errorf("%w: role must be member or admin", domain.ErrValidation)
	}
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 320 {
		return domain.InvitationResult{}, fmt.Errorf("%w: email is invalid", domain.ErrValidation)
	}
	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		return domain.InvitationResult{}, err
	}
	teams, err := s.teams.ListByUser(ctx, actorID)
	if err != nil {
		return domain.InvitationResult{}, err
	}
	var teamName string
	for _, team := range teams {
		if team.ID == teamID {
			teamName = team.Name
			break
		}
	}
	member := domain.TeamMember{TeamID: teamID, UserID: user.ID, Role: role}
	if err := s.teams.AddMember(ctx, member); err != nil {
		return domain.InvitationResult{}, err
	}
	result := domain.InvitationResult{Member: member}
	// Membership is authoritative and is not rolled back when the auxiliary email fails.
	if s.email != nil {
		if err := s.email.SendTeamInvitation(ctx, user.Email, teamName); err == nil {
			result.NotificationSent = true
		} else if s.observer != nil {
			s.observer.ObserveDependencyFailure(ctx, observability.DependencyFailure{
				Dependency: "email",
				Operation:  "send_team_invitation",
				Category:   EmailFailureCategory(err),
			})
		}
	}
	return result, nil
}
