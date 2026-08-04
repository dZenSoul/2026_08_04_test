package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dzensoul/taskservice/internal/taskcache"
)

func TestHTTPMetricsUseRouteTemplate(t *testing.T) {
	m := New(nil, nil, nil)
	application := m.HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusNotFound)
	}))
	application.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/tasks/987/comments?email=secret@example.com", nil))

	response := httptest.NewRecorder()
	m.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := response.Body.String()
	if !strings.Contains(body, `route="/api/v1/tasks/{id}/comments"`) {
		t.Fatalf("missing route template: %s", body)
	}
	for _, forbidden := range []string{"987", "secret@example.com"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("metrics contain high-cardinality value %q", forbidden)
		}
	}
	if !strings.Contains(body, "http_request_errors_total") || !strings.Contains(body, "http_request_duration_seconds_bucket") {
		t.Fatalf("missing HTTP error or duration metrics: %s", body)
	}
}

func TestCacheMetricsHaveBoundedEventLabel(t *testing.T) {
	cache := &taskcache.Metrics{}
	cache.ObserveTaskCache(context.Background(), taskcache.EventHit, nil)
	m := New(nil, nil, cache)
	response := httptest.NewRecorder()
	m.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(response.Body.String(), `task_cache_events_total{event="hit"} 1`) {
		t.Fatalf("missing cache metric: %s", response.Body.String())
	}
}

func TestMetricsEndpointDoesNotObserveItself(t *testing.T) {
	m := New(nil, nil, nil)
	application := m.HTTPMiddleware(m.Handler())

	for range 2 {
		response := httptest.NewRecorder()
		application.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("scrape status = %d", response.Code)
		}
		if strings.Contains(response.Body.String(), `route="/metrics"`) {
			t.Fatalf("scrape observed itself: %s", response.Body.String())
		}
	}
}
