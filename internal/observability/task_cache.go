package observability

import (
	"context"
	"log/slog"

	"github.com/dzensoul/taskservice/internal/taskcache"
)

// NewTaskCacheObserver combines cache counters with sanitized Redis logging.
func NewTaskCacheObserver(logger *slog.Logger, cacheMetrics *taskcache.Metrics) taskcache.Observer {
	dependencyObserver := NewLoggerDependencyObserver(logger)
	return taskcache.ObserverFunc(func(ctx context.Context, event taskcache.Event, cacheErr error) {
		if cacheMetrics != nil {
			cacheMetrics.ObserveTaskCache(ctx, event, cacheErr)
		}
		if cacheErr != nil {
			dependencyObserver.ObserveDependencyFailure(ctx, DependencyFailure{
				Dependency: "redis",
				Operation:  "task_list_cache_" + string(event),
				Category:   "fallback",
			})
			return
		}
		logger.Debug("task list cache event",
			"request_id", RequestID(ctx),
			"event", event,
		)
	})
}
