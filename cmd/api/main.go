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
	"github.com/dzensoul/taskservice/internal/middleware"
	"github.com/dzensoul/taskservice/internal/repository"
	"github.com/dzensoul/taskservice/internal/service"
	mysqlstore "github.com/dzensoul/taskservice/internal/storage/mysql"
	redisstore "github.com/dzensoul/taskservice/internal/storage/redis"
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
	startupCtx, startupCancel := context.WithTimeout(context.Background(), cfg.MySQL.PingTimeout+cfg.Redis.PingTimeout)
	defer startupCancel()
	mysqlClient, err := mysqlstore.New(startupCtx, cfg.MySQL)
	if err != nil {
		logger.Error("required dependency unavailable", "dependency", "mysql", "error", err)
		os.Exit(1)
	}
	defer mysqlClient.Close()
	redisClient, err := redisstore.New(startupCtx, cfg.Redis)
	if err != nil {
		logger.Error("required dependency unavailable", "dependency", "redis", "error", err)
		os.Exit(1)
	}
	defer redisClient.Close()
	tokens, err := service.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.TokenTTL)
	if err != nil {
		logger.Error("authentication initialization failed", "error", err)
		os.Exit(1)
	}
	users := repository.NewMySQLUserRepository(mysqlClient.DB())
	teams := repository.NewMySQLTeamRepository(mysqlClient.DB())
	tasks := repository.NewMySQLTaskRepository(mysqlClient.DB())
	comments := repository.NewMySQLCommentRepository(mysqlClient.DB())
	authService := service.NewAuthService(users, tokens)
	emailSender, err := service.NewHTTPEmailSender(cfg.Email.URL, cfg.Email.Timeout, service.CircuitBreakerConfig{FailureThreshold: cfg.Email.FailureThreshold, ResetTimeout: cfg.Email.ResetTimeout})
	if err != nil {
		logger.Error("email client initialization failed", "error", err)
		os.Exit(1)
	}
	teamService := service.NewTeamService(teams, users, emailSender)
	taskService := service.NewTaskService(tasks)
	commentService := service.NewCommentService(comments)
	authEndpoints := handler.NewAuthEndpoints(authService)
	teamEndpoints := handler.NewTeamEndpoints(teamService)
	taskEndpoints := handler.NewTaskEndpoints(taskService, commentService)
	anonymousLimiter := middleware.NewRateLimiter(cfg.Auth.AnonymousRateLimit, cfg.Auth.RateLimitWindow)
	privateLimiter := middleware.NewRateLimiter(cfg.Auth.PrivateRateLimit, cfg.Auth.RateLimitWindow)
	authEndpoints.Register = anonymousLimiter.ByIP(authEndpoints.Register)
	authEndpoints.Login = anonymousLimiter.ByIP(authEndpoints.Login)
	authEndpoints.Me = middleware.Authenticate(tokens)(privateLimiter.ByUserID(authEndpoints.Me))
	teamEndpoints.Collection = middleware.Authenticate(tokens)(privateLimiter.ByUserID(teamEndpoints.Collection))
	teamEndpoints.Invitation = middleware.Authenticate(tokens)(privateLimiter.ByUserID(teamEndpoints.Invitation))
	taskEndpoints.Collection = middleware.Authenticate(tokens)(privateLimiter.ByUserID(taskEndpoints.Collection))
	taskEndpoints.Item = middleware.Authenticate(tokens)(privateLimiter.ByUserID(taskEndpoints.Item))

	application := middleware.Chain(
		handler.NewRouterWithAllEndpoints(authEndpoints, teamEndpoints, taskEndpoints, map[string]handler.HealthChecker{
			"mysql": mysqlClient,
			"redis": redisClient,
		}),
		middleware.RequestID,
		middleware.AccessLog(logger),
		middleware.Recovery(logger),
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

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("http server shutdown failed", "error", err)
		}
	}()

	logger.Info("http server starting", "address", cfg.Server.Address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("http server failed", "error", err)
		os.Exit(1)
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
