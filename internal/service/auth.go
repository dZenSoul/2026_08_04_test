package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/dzensoul/taskservice/internal/domain"
	"github.com/dzensoul/taskservice/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

const dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

type RegisterInput struct {
	Email    string
	Password string
	Name     string
}

type AuthService struct {
	users  repository.UserRepository
	tokens *TokenManager
	degree int
}

func NewAuthService(users repository.UserRepository, tokens *TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens, degree: bcrypt.DefaultCost}
}

func (s *AuthService) Register(ctx context.Context, input RegisterInput) (domain.User, error) {
	email, err := validateCredentials(input.Email, input.Password)
	if err != nil {
		return domain.User{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return domain.User{}, fmt.Errorf("%w: name must contain 1 to 255 characters", domain.ErrValidation)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), s.degree)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}
	user := domain.User{Email: email, PasswordHash: string(hash), Name: name}
	if err := s.users.Create(ctx, &user); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	user, err := s.users.FindByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(password))
			return "", domain.ErrUnauthorized
		}
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", domain.ErrUnauthorized
	}
	return s.tokens.Issue(user.ID)
}

func (s *AuthService) User(ctx context.Context, id uint64) (domain.User, error) {
	return s.users.FindByID(ctx, id)
}

func validateCredentials(rawEmail, password string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 320 {
		return "", fmt.Errorf("%w: email is invalid", domain.ErrValidation)
	}
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return "", fmt.Errorf("%w: password must contain at least 8 characters and at most 72 bytes", domain.ErrValidation)
	}
	return email, nil
}
