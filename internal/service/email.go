package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

type CircuitBreakerConfig struct {
	FailureThreshold int
	ResetTimeout     time.Duration
}

type HTTPEmailSender struct {
	url      string
	client   *http.Client
	timeout  time.Duration
	breaker  CircuitBreakerConfig
	mu       sync.Mutex
	failures int
	openedAt time.Time
	now      func() time.Time
}

func NewHTTPEmailSender(url string, timeout time.Duration, breaker CircuitBreakerConfig) (*HTTPEmailSender, error) {
	if url == "" || timeout <= 0 || breaker.FailureThreshold <= 0 || breaker.ResetTimeout <= 0 {
		return nil, fmt.Errorf("invalid email client configuration")
	}
	return &HTTPEmailSender{url: url, client: &http.Client{}, timeout: timeout, breaker: breaker, now: time.Now}, nil
}

func (s *HTTPEmailSender) SendTeamInvitation(ctx context.Context, email, teamName string) error {
	if !s.allow() {
		return domain.ErrEmailUnavailable
	}
	body, err := json.Marshal(map[string]string{"email": email, "team_name": teamName})
	if err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, s.url, bytes.NewReader(body))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		var response *http.Response
		response, err = s.client.Do(req)
		if response != nil {
			response.Body.Close()
			if response.StatusCode < 200 || response.StatusCode >= 300 {
				err = fmt.Errorf("email service returned HTTP %d", response.StatusCode)
			}
		}
	}
	if err != nil {
		s.recordFailure()
		return fmt.Errorf("%w: %v", domain.ErrEmailUnavailable, err)
	}
	s.recordSuccess()
	return nil
}

func (s *HTTPEmailSender) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.openedAt.IsZero() {
		return true
	}
	if s.now().Sub(s.openedAt) >= s.breaker.ResetTimeout {
		s.openedAt = time.Time{}
		s.failures = 0
		return true
	}
	return false
}

func (s *HTTPEmailSender) recordFailure() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures++
	if s.failures >= s.breaker.FailureThreshold {
		s.openedAt = s.now()
	}
}

func (s *HTTPEmailSender) recordSuccess() {
	s.mu.Lock()
	s.failures = 0
	s.openedAt = time.Time{}
	s.mu.Unlock()
}

// Close releases idle keep-alive connections owned by the email client.
func (s *HTTPEmailSender) Close() { s.client.CloseIdleConnections() }
