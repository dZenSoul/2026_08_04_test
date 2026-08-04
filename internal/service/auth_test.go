package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type memoryUsers struct {
	users  map[string]domain.User
	byID   map[uint64]domain.User
	nextID uint64
}

func newMemoryUsers() *memoryUsers {
	return &memoryUsers{users: map[string]domain.User{}, byID: map[uint64]domain.User{}, nextID: 1}
}

func (m *memoryUsers) Create(_ context.Context, user *domain.User) error {
	if _, exists := m.users[user.Email]; exists {
		return domain.ErrConflict
	}
	user.ID = m.nextID
	m.nextID++
	m.users[user.Email] = *user
	m.byID[user.ID] = *user
	return nil
}

func (m *memoryUsers) FindByEmail(_ context.Context, email string) (domain.User, error) {
	user, ok := m.users[email]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}

func (m *memoryUsers) FindByID(_ context.Context, id uint64) (domain.User, error) {
	user, ok := m.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}

func newTestAuth(t *testing.T) (*AuthService, *memoryUsers, *TokenManager) {
	t.Helper()
	tokens, err := NewTokenManager("test-secret-that-is-longer-than-32-bytes", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	users := newMemoryUsers()
	auth := NewAuthService(users, tokens)
	auth.degree = bcrypt.MinCost
	return auth, users, tokens
}

func TestRegisterHashesPasswordAndNormalizesEmail(t *testing.T) {
	auth, users, _ := newTestAuth(t)
	user, err := auth.Register(context.Background(), RegisterInput{
		Email: "  USER@Example.com ", Password: "correct horse", Name: " Alice ",
	})
	if err != nil {
		t.Fatal(err)
	}
	stored := users.users["user@example.com"]
	if user.Email != "user@example.com" || user.Name != "Alice" {
		t.Fatalf("unexpected user: %+v", user)
	}
	if stored.PasswordHash == "correct horse" || bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("correct horse")) != nil {
		t.Fatal("password was not securely hashed")
	}
	if user.PasswordHash == "" {
		t.Fatal("service user should retain hash for internal use")
	}
}

func TestRegisterValidationAndConflict(t *testing.T) {
	auth, _, _ := newTestAuth(t)
	if _, err := auth.Register(context.Background(), RegisterInput{Email: "bad", Password: "short", Name: ""}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("error = %v, want validation", err)
	}
	input := RegisterInput{Email: "user@example.com", Password: "correct horse", Name: "Alice"}
	if _, err := auth.Register(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Register(context.Background(), input); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("error = %v, want conflict", err)
	}
}

func TestLoginSuccessAndUniformCredentialFailures(t *testing.T) {
	auth, _, tokens := newTestAuth(t)
	user, err := auth.Register(context.Background(), RegisterInput{Email: "user@example.com", Password: "correct horse", Name: "Alice"})
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.Login(context.Background(), "USER@example.com", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if id, err := tokens.Verify(token); err != nil || id != user.ID {
		t.Fatalf("Verify() = %d, %v", id, err)
	}
	for _, attempt := range []struct{ email, password string }{
		{"missing@example.com", "correct horse"},
		{"user@example.com", "wrong password"},
	} {
		if _, err := auth.Login(context.Background(), attempt.email, attempt.password); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("Login(%q) error = %v, want unauthorized", attempt.email, err)
		}
	}
}

func TestAuthUserReturnsRepositoryResult(t *testing.T) {
	auth, _, _ := newTestAuth(t)
	registered, err := auth.Register(context.Background(), RegisterInput{Email: "user@example.com", Password: "correct horse", Name: "Alice"})
	if err != nil {
		t.Fatal(err)
	}
	user, err := auth.User(context.Background(), registered.ID)
	if err != nil || user.ID != registered.ID {
		t.Fatalf("User() = %+v, %v", user, err)
	}
	if _, err = auth.User(context.Background(), 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing User() error = %v", err)
	}
}
