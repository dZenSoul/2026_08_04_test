package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/dzensoul/taskservice/internal/config"
	"github.com/dzensoul/taskservice/internal/handler"
	appmetrics "github.com/dzensoul/taskservice/internal/metrics"
	"github.com/dzensoul/taskservice/internal/middleware"
	"github.com/dzensoul/taskservice/internal/operations"
	"github.com/dzensoul/taskservice/internal/repository"
	"github.com/dzensoul/taskservice/internal/service"
	mysqlstore "github.com/dzensoul/taskservice/internal/storage/mysql"
	redisstore "github.com/dzensoul/taskservice/internal/storage/redis"
	"github.com/dzensoul/taskservice/internal/taskcache"
)

func main() {
	configPath := flag.String("config", "configs/config.yaml", "path to YAML configuration")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.Log.Level)
	startupCtx, startupCancel := context.WithTimeout(context.Background(), cfg.MySQL.PingTimeout)
	defer startupCancel()
	mysqlClient, err := mysqlstore.New(startupCtx, cfg.MySQL)
	if err != nil {
		logger.Error("required dependency unavailable", "dependency", "mysql", "error", err)
		os.Exit(1)
	}
	// Redis is an optimization: a lazy client lets requests fall back to MySQL.
	redisClient := redisstore.Open(cfg.Redis)
	tokens, err := service.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.TokenTTL)
	if err != nil {
		logger.Error("authentication initialization failed", "error", err)
		os.Exit(1)
	}
	users := repository.NewMySQLUserRepository(mysqlClient.DB())
	teams := repository.NewMySQLTeamRepository(mysqlClient.DB())
	tasks := repository.NewMySQLTaskRepository(mysqlClient.DB())
	comments := repository.NewMySQLCommentRepository(mysqlClient.DB())
	reports := repository.NewMySQLReportRepository(mysqlClient.DB())
	authService := service.NewAuthService(users, tokens)
	emailSender, err := service.NewHTTPEmailSender(cfg.Email.URL, cfg.Email.Timeout, service.CircuitBreakerConfig{FailureThreshold: cfg.Email.FailureThreshold, ResetTimeout: cfg.Email.ResetTimeout})
	if err != nil {
		logger.Error("email client initialization failed", "error", err)
		os.Exit(1)
	}
	teamService := service.NewTeamService(teams, users, emailSender)
	cacheMetrics := &taskcache.Metrics{}
	cacheObserver := taskcache.ObserverFunc(func(ctx context.Context, event taskcache.Event, cacheErr error) {
		cacheMetrics.ObserveTaskCache(ctx, event, cacheErr)
		if cacheErr != nil {
			logger.Warn("task list cache fallback", "event", event, "error", cacheErr)
			return
		}
		logger.Debug("task list cache event", "event", event)
	})
	taskListCache := redisstore.NewTaskListCache(redisClient, cfg.Redis.OperationTimeout)
	taskService := service.NewTaskService(tasks,
		service.WithTaskListCache(taskListCache, cfg.Redis.CacheTTL),
		service.WithTaskCacheObserver(cacheObserver),
	)
	commentService := service.NewCommentService(comments)
	reportService := service.NewReportService(reports)
	authEndpoints := handler.NewAuthEndpoints(authService)
	teamEndpoints := handler.NewTeamEndpoints(teamService)
	taskEndpoints := handler.NewTaskEndpoints(taskService, commentService)
	reportEndpoints := handler.NewReportEndpoints(reportService)
	limiter := middleware.NewRateLimiter(cfg.Auth.PrivateRateLimit, cfg.Auth.RateLimitWindow)
	clientIPs, err := middleware.NewClientIPResolver(cfg.Auth.TrustedProxies)
	if err != nil {
		logger.Error("trusted proxy initialization failed", "error", err)
		os.Exit(1)
	}
	authEndpoints.Register = limiter.ByIPWithResolverAndLimit(authEndpoints.Register, clientIPs, cfg.Auth.AnonymousRateLimit)
	authEndpoints.Login = limiter.ByIPWithResolverAndLimit(authEndpoints.Login, clientIPs, cfg.Auth.AnonymousRateLimit)
	authEndpoints.Me = middleware.Authenticate(tokens)(limiter.ByUserID(authEndpoints.Me))
	teamEndpoints.Collection = middleware.Authenticate(tokens)(limiter.ByUserID(teamEndpoints.Collection))
	teamEndpoints.Invitation = middleware.Authenticate(tokens)(limiter.ByUserID(teamEndpoints.Invitation))
	taskEndpoints.Collection = middleware.Authenticate(tokens)(limiter.ByUserID(taskEndpoints.Collection))
	taskEndpoints.Item = middleware.Authenticate(tokens)(limiter.ByUserID(taskEndpoints.Item))
	reportEndpoints.Collection = middleware.Authenticate(tokens)(limiter.ByUserID(reportEndpoints.Collection))

	readiness := operations.NewReadiness()
	apiRouter := handler.NewRouterWithReportEndpoints(authEndpoints, teamEndpoints, taskEndpoints, reportEndpoints, map[string]handler.HealthChecker{
		"application": operations.NewReadinessProbe(readiness, mysqlClient),
	})
	metricSet := appmetrics.New(mysqlClient.DB(), redisClient.Raw(), cacheMetrics)
	rootRouter := http.NewServeMux()
	rootRouter.Handle("/metrics", metricSet.Handler())
	rootRouter.Handle("/", apiRouter)
	application := middleware.Chain(
		rootRouter,
		middleware.RequestID,
		middleware.AccessLog(logger),
		metricSet.HTTPMiddleware,
		middleware.Recovery(logger),
		middleware.LimitRequestBody(cfg.Server.MaxRequestBodyBytes),
	)
	server := &http.Server{
		Addr:         cfg.Server.Address,
		Handler:      application,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		shutdownDone <- operations.Shutdown(shutdownCtx, readiness, server)
	}()

	logger.Info("http server starting", "address", cfg.Server.Address)
	serveErr := server.ListenAndServe()
	if serveErr != nil && serveErr != http.ErrServerClosed {
		logger.Error("http server failed", "error", serveErr)
		_ = redisClient.Close()
		_ = mysqlClient.Close()
		os.Exit(1)
	}
	if ctx.Err() != nil {
		if err := <-shutdownDone; err != nil {
			logger.Error("http server shutdown failed", "error", err)
		}
	}
	emailSender.Close()
	if err := redisClient.Close(); err != nil {
		logger.Warn("Redis close failed", "error", err)
	}
	if err := mysqlClient.Close(); err != nil {
		logger.Warn("MySQL close failed", "error", err)
	}
	logger.Info("http server stopped")
}

func newLogger(level string) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slogLevel}))
}
