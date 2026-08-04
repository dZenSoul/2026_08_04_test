package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

var rawBase64 = base64.RawURLEncoding

type tokenClaims struct {
	Subject   string `json:"sub"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type TokenManager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewTokenManager(secret string, ttl time.Duration) (*TokenManager, error) {
	if len(strings.TrimSpace(secret)) < 32 {
		return nil, errors.New("JWT secret must be at least 32 characters")
	}
	if ttl <= 0 {
		return nil, errors.New("JWT TTL must be positive")
	}
	return &TokenManager{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

func (m *TokenManager) Issue(userID uint64) (string, error) {
	now := m.now().UTC()
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	claims, err := json.Marshal(tokenClaims{
		Subject: strconv.FormatUint(userID, 10), IssuedAt: now.Unix(), ExpiresAt: now.Add(m.ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("encode token claims: %w", err)
	}
	unsigned := rawBase64.EncodeToString(header) + "." + rawBase64.EncodeToString(claims)
	return unsigned + "." + rawBase64.EncodeToString(m.sign(unsigned)), nil
}

func (m *TokenManager) Verify(token string) (uint64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, domain.ErrUnauthorized
	}
	unsigned := parts[0] + "." + parts[1]
	signature, err := rawBase64.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, m.sign(unsigned)) {
		return 0, domain.ErrUnauthorized
	}
	var header struct {
		Algorithm string `json:"alg"`
		Type      string `json:"typ"`
	}
	headerJSON, err := rawBase64.DecodeString(parts[0])
	if err != nil || json.Unmarshal(headerJSON, &header) != nil || header.Algorithm != "HS256" || header.Type != "JWT" {
		return 0, domain.ErrUnauthorized
	}
	claimsJSON, err := rawBase64.DecodeString(parts[1])
	var claims tokenClaims
	if err != nil || json.Unmarshal(claimsJSON, &claims) != nil || claims.Subject == "" || claims.IssuedAt <= 0 || claims.ExpiresAt <= 0 {
		return 0, domain.ErrUnauthorized
	}
	now := m.now().UTC().Unix()
	if claims.ExpiresAt <= now || claims.IssuedAt > now || claims.ExpiresAt <= claims.IssuedAt {
		return 0, domain.ErrUnauthorized
	}
	userID, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || userID == 0 {
		return 0, domain.ErrUnauthorized
	}
	return userID, nil
}

func (m *TokenManager) sign(value string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}
