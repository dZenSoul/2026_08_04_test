package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/observability"
)

type memoryTeams struct {
	teams   map[uint64]domain.Team
	members map[uint64]map[uint64]domain.Role
	nextID  uint64
}

func newMemoryTeams() *memoryTeams {
	return &memoryTeams{teams: map[uint64]domain.Team{}, members: map[uint64]map[uint64]domain.Role{}, nextID: 1}
}
func (m *memoryTeams) CreateWithOwner(_ context.Context, team *domain.Team, ownerID uint64) error {
	team.ID, team.CreatedBy, team.Role = m.nextID, ownerID, domain.RoleOwner
	m.nextID++
	m.teams[team.ID] = *team
	m.members[team.ID] = map[uint64]domain.Role{ownerID: domain.RoleOwner}
	return nil
}
func (m *memoryTeams) ListByUser(_ context.Context, userID uint64) ([]domain.Team, error) {
	result := []domain.Team{}
	for id, members := range m.members {
		if role, ok := members[userID]; ok {
			team := m.teams[id]
			team.Role = role
			result = append(result, team)
		}
	}
	return result, nil
}
func (m *memoryTeams) MemberRole(_ context.Context, teamID, userID uint64) (domain.Role, error) {
	role, ok := m.members[teamID][userID]
	if !ok {
		return "", domain.ErrNotFound
	}
	return role, nil
}
func (m *memoryTeams) AddMember(_ context.Context, member domain.TeamMember) error {
	if _, ok := m.members[member.TeamID][member.UserID]; ok {
		return domain.ErrConflict
	}
	m.members[member.TeamID][member.UserID] = member.Role
	return nil
}

type recordingEmail struct {
	err   error
	calls int
}

func (e *recordingEmail) SendTeamInvitation(context.Context, string, string) error {
	e.calls++
	return e.err
}

func teamFixture() (*TeamService, *memoryTeams, *memoryUsers, *recordingEmail) {
	teams, users, email := newMemoryTeams(), newMemoryUsers(), &recordingEmail{}
	users.users["guest@example.com"] = domain.User{ID: 4, Email: "guest@example.com"}
	users.byID[4] = users.users["guest@example.com"]
	teams.teams[1] = domain.Team{ID: 1, Name: "Core", CreatedBy: 1}
	teams.members[1] = map[uint64]domain.Role{1: domain.RoleOwner, 2: domain.RoleAdmin, 3: domain.RoleMember}
	teams.nextID = 2
	return NewTeamService(teams, users, email), teams, users, email
}

func TestRequireRoleMatrix(t *testing.T) {
	svc, _, _, _ := teamFixture()
	tests := []struct {
		name    string
		user    uint64
		minimum domain.Role
		allowed bool
	}{
		{"owner admin action", 1, domain.RoleAdmin, true}, {"admin admin action", 2, domain.RoleAdmin, true},
		{"member member action", 3, domain.RoleMember, true}, {"member admin action", 3, domain.RoleAdmin, false},
		{"outsider", 99, domain.RoleMember, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.RequireRole(context.Background(), 1, tt.user, tt.minimum)
			if tt.allowed && err != nil {
				t.Fatal(err)
			}
			if !tt.allowed && !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("error = %v, want forbidden", err)
			}
		})
	}
}

func TestCreateMakesCreatorOwnerAndListIsMembershipScoped(t *testing.T) {
	svc, _, _, _ := teamFixture()
	team, err := svc.Create(context.Background(), 10, " New team ")
	if err != nil {
		t.Fatal(err)
	}
	if team.Role != domain.RoleOwner || team.CreatedBy != 10 || team.Name != "New team" {
		t.Fatalf("unexpected team: %+v", team)
	}
	visible, err := svc.List(context.Background(), 10)
	if err != nil || len(visible) != 1 || visible[0].ID != team.ID {
		t.Fatalf("visible teams = %+v, %v", visible, err)
	}
}

func TestInviteRoleConflictAndMissingUser(t *testing.T) {
	for _, actor := range []uint64{1, 2} {
		svc, _, _, email := teamFixture()
		result, err := svc.Invite(context.Background(), actor, 1, "GUEST@example.com", domain.RoleMember)
		if err != nil || result.Member.Role != domain.RoleMember || !result.NotificationSent || email.calls != 1 {
			t.Fatalf("actor %d: result=%+v err=%v calls=%d", actor, result, err, email.calls)
		}
	}
	svc, _, _, _ := teamFixture()
	if _, err := svc.Invite(context.Background(), 3, 1, "guest@example.com", domain.RoleMember); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member error = %v", err)
	}
	if _, err := svc.Invite(context.Background(), 99, 1, "guest@example.com", domain.RoleMember); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("outsider error = %v", err)
	}
	if _, err := svc.Invite(context.Background(), 1, 1, "missing@example.com", domain.RoleMember); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing error = %v", err)
	}
	if _, err := svc.Invite(context.Background(), 1, 1, "guest@example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invite(context.Background(), 1, 1, "guest@example.com", domain.RoleMember); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate error = %v", err)
	}
}

func TestInviteKeepsMemberWhenEmailFails(t *testing.T) {
	svc, teams, _, email := teamFixture()
	email.err = domain.ErrEmailUnavailable
	result, err := svc.Invite(context.Background(), 1, 1, "guest@example.com", domain.RoleMember)
	if err != nil {
		t.Fatal(err)
	}
	if result.NotificationSent {
		t.Fatal("notification unexpectedly marked sent")
	}
	if teams.members[1][4] != domain.RoleMember {
		t.Fatal("membership was not retained")
	}
}

func TestInviteLogsOneSanitizedEmailFailure(t *testing.T) {
	_, teams, users, email := teamFixture()
	email.err = errors.New("POST https://user:password@email.invalid/send?token=jwt-secret: guest@example.com")
	var output bytes.Buffer
	observer := observability.NewLoggerDependencyObserver(slog.New(slog.NewJSONHandler(&output, nil)))
	svc := NewTeamService(teams, users, email, WithTeamDependencyObserver(observer))
	ctx := observability.WithRequestID(context.Background(), "request-123")

	result, err := svc.Invite(ctx, 1, 1, "guest@example.com", domain.RoleMember)
	if err != nil || result.NotificationSent {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	logRecord := output.String()
	for _, required := range []string{"request-123", `"dependency":"email"`, `"operation":"send_team_invitation"`, `"category":"unavailable"`} {
		if !strings.Contains(logRecord, required) {
			t.Errorf("log does not contain %q: %s", required, logRecord)
		}
	}
	for _, secret := range []string{"guest@example.com", "Core", "password", "jwt-secret", "email.invalid"} {
		if strings.Contains(logRecord, secret) {
			t.Errorf("log contains sensitive value %q: %s", secret, logRecord)
		}
	}
	if strings.Count(logRecord, "dependency operation failed") != 1 {
		t.Errorf("email failure logged more than once: %s", logRecord)
	}
}

func TestInviteSupportsAdminAndRejectsUnsafeRoles(t *testing.T) {
	svc, teams, users, _ := teamFixture()
	result, err := svc.Invite(context.Background(), 1, 1, "guest@example.com", domain.RoleAdmin)
	if err != nil || result.Member.Role != domain.RoleAdmin || teams.members[1][4] != domain.RoleAdmin {
		t.Fatalf("admin invitation = %+v, err=%v", result, err)
	}
	users.users["member@example.com"] = domain.User{ID: 5, Email: "member@example.com"}
	users.byID[5] = users.users["member@example.com"]
	result, err = svc.Invite(context.Background(), 4, 1, "member@example.com", domain.RoleMember)
	if err != nil || result.Member.Role != domain.RoleMember || teams.members[1][5] != domain.RoleMember {
		t.Fatalf("member invitation by admin = %+v, err=%v", result, err)
	}
	if _, err = svc.Invite(context.Background(), 5, 1, "missing@example.com", domain.RoleMember); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("member invite error = %v, want forbidden", err)
	}
	for _, role := range []domain.Role{domain.RoleOwner, "moderator"} {
		svc, _, _, _ = teamFixture()
		if _, err = svc.Invite(context.Background(), 1, 1, "guest@example.com", role); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("role %q error = %v, want validation", role, err)
		}
	}
}
