// Package mysql creates and configures the application's MySQL connection pool.
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/dzensoul/taskservice/internal/config"
	_ "github.com/go-sql-driver/mysql"
)

type Client struct {
	db          *sql.DB
	pingTimeout time.Duration
}

func New(ctx context.Context, cfg config.MySQLConfig) (*Client, error) {
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("open MySQL: %w", err)
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	client := &Client{db: db, pingTimeout: cfg.PingTimeout}
	if err := client.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to MySQL: %w", err)
	}
	return client, nil
}

func (c *Client) DB() *sql.DB { return c.db }

func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.pingTimeout)
	defer cancel()
	return c.db.PingContext(ctx)
}

func (c *Client) Close() error { return c.db.Close() }
