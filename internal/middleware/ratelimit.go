package middleware

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dzensoul/taskservice/internal/authctx"
	"github.com/dzensoul/taskservice/internal/handler"
)

type rateEntry struct {
	count int
	reset time.Time
}

type RateLimiter struct {
	mu          sync.Mutex
	entries     map[string]rateEntry
	limit       int
	window      time.Duration
	now         func() time.Time
	lastCleanup time.Time
}

// ClientIPResolver accepts forwarding headers only from explicitly trusted
// proxy networks. X-Forwarded-For is evaluated from right to left, preventing
// clients from selecting an arbitrary address by prepending a forged value.
type ClientIPResolver struct {
	trusted []netip.Prefix
}

func NewClientIPResolver(cidrs []string) (*ClientIPResolver, error) {
	resolver := &ClientIPResolver{}
	for _, cidr := range cidrs {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
		if err != nil {
			return nil, err
		}
		resolver.trusted = append(resolver.trusted, prefix)
	}
	return resolver, nil
}

func (r *ClientIPResolver) ClientIP(request *http.Request) string {
	peer := remoteIP(request.RemoteAddr)
	if peer == "" || !r.isTrusted(peer) {
		return peer
	}
	forwarded := strings.Split(request.Header.Get("X-Forwarded-For"), ",")
	for _, raw := range forwarded {
		if candidate := strings.TrimSpace(raw); candidate != "" && net.ParseIP(candidate) == nil {
			return peer
		}
	}
	for i := len(forwarded) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(forwarded[i])
		if net.ParseIP(candidate) == nil {
			continue
		}
		if !r.isTrusted(candidate) || i == 0 {
			return candidate
		}
	}
	if candidate := strings.TrimSpace(request.Header.Get("X-Real-IP")); net.ParseIP(candidate) != nil {
		return candidate
	}
	return peer
}

func (r *ClientIPResolver) isTrusted(value string) bool {
	address, err := netip.ParseAddr(value)
	if err != nil {
		return false
	}
	address = address.Unmap()
	for _, prefix := range r.trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func remoteIP(remoteAddress string) string {
	host, _, err := net.SplitHostPort(remoteAddress)
	if err == nil {
		return host
	}
	if net.ParseIP(remoteAddress) != nil {
		return remoteAddress
	}
	return ""
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{entries: make(map[string]rateEntry), limit: limit, window: window, now: time.Now}
}

func (l *RateLimiter) ByIP(next http.Handler) http.Handler {
	return l.ByIPWithResolver(next, &ClientIPResolver{})
}

func (l *RateLimiter) ByIPWithResolver(next http.Handler, resolver *ClientIPResolver) http.Handler {
	return l.ByIPWithResolverAndLimit(next, resolver, l.limit)
}

func (l *RateLimiter) ByIPWithResolverAndLimit(next http.Handler, resolver *ClientIPResolver, limit int) http.Handler {
	return l.wrap(next, limit, func(r *http.Request) (string, bool) {
		host := resolver.ClientIP(r)
		return "ip:" + host, host != ""
	})
}

func (l *RateLimiter) ByUserID(next http.Handler) http.Handler {
	return l.wrap(next, l.limit, func(r *http.Request) (string, bool) {
		id, ok := authctx.UserID(r.Context())
		return "user:" + strconv.FormatUint(id, 10), ok
	})
}

func (l *RateLimiter) wrap(next http.Handler, limit int, key func(*http.Request) (string, bool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value, ok := key(r)
		if !ok || !l.allow(value, limit) {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(l.window.Seconds()))))
			handler.WriteError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "rate limit exceeded")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *RateLimiter) allow(key string, limit int) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= l.window {
		for candidate, entry := range l.entries {
			if !now.Before(entry.reset) {
				delete(l.entries, candidate)
			}
		}
		l.lastCleanup = now
	}
	entry := l.entries[key]
	if entry.reset.IsZero() || !now.Before(entry.reset) {
		l.entries[key] = rateEntry{count: 1, reset: now.Add(l.window)}
		return true
	}
	if entry.count >= limit {
		return false
	}
	entry.count++
	l.entries[key] = entry
	return true
}
