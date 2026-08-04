package operations

import (
	"context"
	"errors"
	"testing"
	"time"
)

type shutdownProbe struct {
	readiness *Readiness
	called    bool
}

type contextServer struct{ closed bool }

func (*contextServer) Shutdown(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func (s *contextServer) Close() error {
	s.closed = true
	return nil
}

func TestShutdownHonorsContextDeadline(t *testing.T) {
	readiness := NewReadiness()
	server := &contextServer{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := Shutdown(ctx, readiness, server); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if !server.closed {
		t.Fatal("server was not forcibly closed after the deadline")
	}
}

func (s *shutdownProbe) Shutdown(context.Context) error {
	s.called = true
	if s.readiness.Ping(context.Background()) == nil {
		return errors.New("readiness was not disabled before shutdown")
	}
	return nil
}

func (s *shutdownProbe) Close() error { return nil }

func TestShutdownDisablesReadinessBeforeServerShutdown(t *testing.T) {
	readiness := NewReadiness()
	server := &shutdownProbe{readiness: readiness}
	if err := Shutdown(context.Background(), readiness, server); err != nil {
		t.Fatal(err)
	}
	if !server.called {
		t.Fatal("server shutdown was not called")
	}
}
