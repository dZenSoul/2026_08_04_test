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
	client := redislib.NewClient(&redislib.Options{
		Addr:         cfg.Address,
		Password:     cfg.Password,
		DB:           cfg.Database,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	})
	wrapper := &Client{client: client, pingTimeout: cfg.PingTimeout}
	if err := wrapper.Ping(ctx); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to Redis: %w", err)
	}
	return wrapper, nil
}

func (c *Client) Raw() *redislib.Client { return c.client }

func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.pingTimeout)
	defer cancel()
	return c.client.Ping(ctx).Err()
}

func (c *Client) Close() error { return c.client.Close() }
