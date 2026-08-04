// Package metrics exposes bounded-cardinality Prometheus metrics.
package metrics

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dzensoul/taskservice/internal/taskcache"
	redislib "github.com/redis/go-redis/v9"
)

var durationBuckets = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type key struct {
	method, route, status string
}

type observation struct {
	requests uint64
	errors   uint64
	count    uint64
	sum      float64
	buckets  [len(durationBuckets)]uint64
}

type Metrics struct {
	mu    sync.Mutex
	http  map[key]observation
	db    *sql.DB
	redis *redislib.Client
	cache *taskcache.Metrics
}

func New(db *sql.DB, redis *redislib.Client, cache *taskcache.Metrics) *Metrics {
	return &Metrics{http: make(map[key]observation), db: db, redis: redis, cache: cache}
}

func (m *Metrics) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		m.observe(r.Method, RouteTemplate(r.URL.Path), recorder.status, time.Since(started))
	})
}

func (m *Metrics) observe(method, route string, status int, duration time.Duration) {
	k := key{method: method, route: route, status: strconv.Itoa(status)}
	m.mu.Lock()
	value := m.http[k]
	value.requests++
	if status >= http.StatusBadRequest {
		value.errors++
	}
	value.count++
	seconds := duration.Seconds()
	value.sum += seconds
	for index, upper := range durationBuckets {
		if seconds <= upper {
			value.buckets[index]++
		}
	}
	m.http[k] = value
	m.mu.Unlock()
}

func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		m.write(w)
	})
}

func (m *Metrics) write(w io.Writer) {
	m.mu.Lock()
	keys := make([]key, 0, len(m.http))
	values := make(map[key]observation, len(m.http))
	for k, value := range m.http {
		keys = append(keys, k)
		values[k] = value
	}
	m.mu.Unlock()
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].method+keys[i].route+keys[i].status < keys[j].method+keys[j].route+keys[j].status
	})
	fmt.Fprintln(w, "# HELP http_requests_total Total HTTP requests.")
	fmt.Fprintln(w, "# TYPE http_requests_total counter")
	fmt.Fprintln(w, "# HELP http_request_errors_total Total HTTP responses with status 4xx or 5xx.")
	fmt.Fprintln(w, "# TYPE http_request_errors_total counter")
	fmt.Fprintln(w, "# HELP http_request_duration_seconds HTTP response duration.")
	fmt.Fprintln(w, "# TYPE http_request_duration_seconds histogram")
	for _, k := range keys {
		labels := labelsFor(k)
		value := values[k]
		fmt.Fprintf(w, "http_requests_total%s %d\n", labels, value.requests)
		if value.errors > 0 {
			fmt.Fprintf(w, "http_request_errors_total%s %d\n", labels, value.errors)
		}
		for index, upper := range durationBuckets {
			fmt.Fprintf(w, "http_request_duration_seconds_bucket%s %d\n", labelsWithLE(k, strconv.FormatFloat(upper, 'g', -1, 64)), value.buckets[index])
		}
		fmt.Fprintf(w, "http_request_duration_seconds_bucket%s %d\n", labelsWithLE(k, "+Inf"), value.count)
		fmt.Fprintf(w, "http_request_duration_seconds_sum%s %g\n", labels, value.sum)
		fmt.Fprintf(w, "http_request_duration_seconds_count%s %d\n", labels, value.count)
	}
	m.writeStorage(w)
}

func (m *Metrics) writeStorage(w io.Writer) {
	if m.db != nil {
		stats := m.db.Stats()
		fmt.Fprintln(w, "# TYPE mysql_connections gauge")
		fmt.Fprintf(w, "mysql_connections{state=\"open\"} %d\n", stats.OpenConnections)
		fmt.Fprintf(w, "mysql_connections{state=\"in_use\"} %d\n", stats.InUse)
		fmt.Fprintf(w, "mysql_connections{state=\"idle\"} %d\n", stats.Idle)
		fmt.Fprintln(w, "# TYPE mysql_wait_total counter")
		fmt.Fprintf(w, "mysql_wait_total %d\n", stats.WaitCount)
	}
	if m.redis != nil {
		stats := m.redis.PoolStats()
		fmt.Fprintln(w, "# TYPE redis_pool_connections gauge")
		fmt.Fprintf(w, "redis_pool_connections{state=\"total\"} %d\n", stats.TotalConns)
		fmt.Fprintf(w, "redis_pool_connections{state=\"idle\"} %d\n", stats.IdleConns)
		fmt.Fprintln(w, "# TYPE redis_pool_events_total counter")
		fmt.Fprintf(w, "redis_pool_events_total{event=\"hit\"} %d\n", stats.Hits)
		fmt.Fprintf(w, "redis_pool_events_total{event=\"miss\"} %d\n", stats.Misses)
		fmt.Fprintf(w, "redis_pool_events_total{event=\"timeout\"} %d\n", stats.Timeouts)
	}
	if m.cache != nil {
		stats := m.cache.Snapshot()
		fmt.Fprintln(w, "# TYPE task_cache_events_total counter")
		fmt.Fprintf(w, "task_cache_events_total{event=\"hit\"} %d\n", stats.Hits)
		fmt.Fprintf(w, "task_cache_events_total{event=\"miss\"} %d\n", stats.Misses)
		fmt.Fprintf(w, "task_cache_events_total{event=\"error\"} %d\n", stats.Errors)
		fmt.Fprintf(w, "task_cache_events_total{event=\"invalidation\"} %d\n", stats.Invalidations)
	}
}

func labelsFor(k key) string {
	return fmt.Sprintf("{method=%q,route=%q,status=%q}", k.method, k.route, k.status)
}

func labelsWithLE(k key, upper string) string {
	return fmt.Sprintf("{method=%q,route=%q,status=%q,le=%q}", k.method, k.route, k.status, upper)
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status, w.wroteHeader = status, true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

// RouteTemplate intentionally returns only a fixed set of templates. It never
// includes query values, identifiers, email addresses, or an unbounded path.
func RouteTemplate(path string) string {
	switch path {
	case "/metrics", "/livez", "/readyz", "/api/v1", "/api/v1/", "/api/v1/health", "/api/v1/health/live", "/api/v1/health/ready", "/api/v1/register", "/api/v1/login", "/api/v1/me", "/api/v1/teams", "/api/v1/tasks":
		return path
	case "/api/v1/reports/teams", "/api/v1/reports/top-creators", "/api/v1/reports/assignee-integrity":
		return path
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "teams" && parts[4] == "invite" {
		return "/api/v1/teams/{id}/invite"
	}
	if len(parts) >= 4 && len(parts) <= 5 && parts[0] == "api" && parts[1] == "v1" && parts[2] == "tasks" {
		if len(parts) == 4 {
			return "/api/v1/tasks/{id}"
		}
		if parts[4] == "history" || parts[4] == "comments" {
			return "/api/v1/tasks/{id}/" + parts[4]
		}
	}
	return "unmatched"
}
