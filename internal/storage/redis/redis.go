// Package redis creates and configures the application's Redis client.
package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/dzensoul/taskservice/internal/config"
	redislib "github.com/redis/go-redis/v9"
)

type Client struct {
	client      *redislib.Client
	pingTimeout time.Duration
}

func New(ctx context.Context, cfg config.RedisConfig) (*Client, error) {
	wrapper := Open(cfg)
	if err := wrapper.Ping(ctx); err != nil {
		_ = wrapper.Close()
		return nil, fmt.Errorf("connect to Redis: %w", err)
	}
	return wrapper, nil
}

// Open creates a lazy client. Redis availability is checked by operations and
// health probes, allowing callers to use it as an optional optimization.
func Open(cfg config.RedisConfig) *Client {
	client := redislib.NewClient(&redislib.Options{
		Addr:         cfg.Address,
		Password:     cfg.Password,
		DB:           cfg.Database,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		// Cache operations add shorter per-call context deadlines.
		ContextTimeoutEnabled: true,
	})
	return &Client{client: client, pingTimeout: cfg.PingTimeout}
}

func (c *Client) Raw() *redislib.Client { return c.client }

func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.pingTimeout)
	defer cancel()
	return c.client.Ping(ctx).Err()
}

func (c *Client) Close() error { return c.client.Close() }
