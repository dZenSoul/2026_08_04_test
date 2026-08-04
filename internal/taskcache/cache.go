// Package taskcache defines Redis-independent task list caching contracts.
package taskcache

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/dzensoul/taskservice/internal/domain"
)

var ErrMiss = errors.New("task list cache miss")

// Cache is implemented by cache backends. Invalidation must make every cached
// filter and page for a team unreachable.
type Cache interface {
	// Get returns an opaque generation token even for misses or corrupt values.
	// Set must use that token so a concurrent invalidation cannot admit stale data
	// into the new generation.
	Get(ctx context.Context, filter domain.TaskFilter) (domain.TaskPage, string, error)
	Set(ctx context.Context, filter domain.TaskFilter, generation string, page domain.TaskPage, ttl time.Duration) error
	InvalidateTeam(ctx context.Context, teamID uint64) error
}

type Event string

const (
	EventHit          Event = "hit"
	EventMiss         Event = "miss"
	EventError        Event = "error"
	EventInvalidation Event = "invalidation"
)

// Observer decouples cache instrumentation from any metrics implementation.
type Observer interface {
	ObserveTaskCache(ctx context.Context, event Event, err error)
}

type ObserverFunc func(context.Context, Event, error)

func (f ObserverFunc) ObserveTaskCache(ctx context.Context, event Event, err error) {
	f(ctx, event, err)
}

// Metrics provides process-local counters that can be exported by a metrics
// adapter without coupling the service to a particular monitoring system.
type Metrics struct {
	hits, misses, errors, invalidations atomic.Uint64
}

type Snapshot struct {
	Hits, Misses, Errors, Invalidations uint64
}

func (m *Metrics) ObserveTaskCache(_ context.Context, event Event, _ error) {
	switch event {
	case EventHit:
		m.hits.Add(1)
	case EventMiss:
		m.misses.Add(1)
	case EventError:
		m.errors.Add(1)
	case EventInvalidation:
		m.invalidations.Add(1)
	}
}

func (m *Metrics) Snapshot() Snapshot {
	return Snapshot{m.hits.Load(), m.misses.Load(), m.errors.Load(), m.invalidations.Load()}
}
