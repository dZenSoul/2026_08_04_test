// Package operations contains the process lifecycle primitives.
package operations

import (
	"context"
	"errors"
	"sync/atomic"
)

var ErrShuttingDown = errors.New("application is shutting down")

type Readiness struct {
	ready atomic.Bool
}

func NewReadiness() *Readiness {
	readiness := &Readiness{}
	readiness.ready.Store(true)
	return readiness
}

func (r *Readiness) Stop() { r.ready.Store(false) }

func (r *Readiness) Ping(context.Context) error {
	if !r.ready.Load() {
		return ErrShuttingDown
	}
	return nil
}

type HTTPServer interface {
	Shutdown(context.Context) error
	Close() error
}

type HealthChecker interface {
	Ping(context.Context) error
}

// ReadinessProbe always checks the draining flag before dependencies, making
// readiness negative immediately even when a dependency probe is slow.
type ReadinessProbe struct {
	readiness    *Readiness
	dependencies []HealthChecker
}

func NewReadinessProbe(readiness *Readiness, dependencies ...HealthChecker) *ReadinessProbe {
	return &ReadinessProbe{readiness: readiness, dependencies: dependencies}
}

func (p *ReadinessProbe) Ping(ctx context.Context) error {
	if err := p.readiness.Ping(ctx); err != nil {
		return err
	}
	for _, dependency := range p.dependencies {
		if err := dependency.Ping(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Shutdown changes readiness before closing the listener and waiting for
// active requests. The caller controls the maximum wait through ctx.
func Shutdown(ctx context.Context, readiness *Readiness, server HTTPServer) error {
	readiness.Stop()
	if err := server.Shutdown(ctx); err != nil {
		return errors.Join(err, server.Close())
	}
	return nil
}
