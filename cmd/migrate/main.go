package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/dzensoul/taskservice/internal/config"
	mysqlstore "github.com/dzensoul/taskservice/internal/storage/mysql"
	"github.com/dzensoul/taskservice/internal/storage/mysqlmigration"
)

func main() {
	configPath := flag.String("config", "configs/config.yaml", "path to YAML configuration")
	migrationsDir := flag.String("dir", "migrations", "path to SQL migrations")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fail("configuration error: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.MySQL.PingTimeout)
	defer cancel()
	client, err := mysqlstore.New(ctx, cfg.MySQL)
	if err != nil {
		fail("connect to MySQL: %v", err)
	}
	defer client.Close()
	if err = mysqlmigration.Up(context.Background(), client.DB(), os.DirFS(*migrationsDir), "."); err != nil {
		fail("apply migrations: %v", err)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
