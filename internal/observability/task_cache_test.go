package observability

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/taskcache"
)

func TestTaskCacheFallbackLogContainsRequestIDAndNoRawError(t *testing.T) {
	var output bytes.Buffer
	metrics := &taskcache.Metrics{}
	observer := NewTaskCacheObserver(slog.New(slog.NewJSONHandler(&output, nil)), metrics)
	ctx := WithRequestID(context.Background(), "request-redis")

	observer.ObserveTaskCache(ctx, taskcache.EventError, errors.New("redis://:secret@cache.internal/0"))

	logRecord := output.String()
	for _, required := range []string{"request-redis", `"dependency":"redis"`, `"operation":"task_list_cache_error"`, `"category":"fallback"`} {
		if !strings.Contains(logRecord, required) {
			t.Errorf("log does not contain %q: %s", required, logRecord)
		}
	}
	for _, secret := range []string{"secret", "cache.internal", "redis://"} {
		if strings.Contains(logRecord, secret) {
			t.Errorf("log contains sensitive value %q: %s", secret, logRecord)
		}
	}
	if metrics.Snapshot().Errors != 1 {
		t.Errorf("cache error metric = %d, want 1", metrics.Snapshot().Errors)
	}
}
