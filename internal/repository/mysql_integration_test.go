//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"github.com/testcontainers/testcontainers-go/modules/mysql"

	"github.com/dzensoul/taskservice/internal/storage/mysqlmigration"
)

var integrationDB *sql.DB

func TestMain(m *testing.M) {
	ctx := context.Background()
	container, err := mysql.Run(ctx, "mysql:8.0.36",
		mysql.WithDatabase("taskservice_test"),
		mysql.WithUsername("taskservice"),
		mysql.WithPassword("taskservice-test"),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start MySQL testcontainer:", err)
		os.Exit(1)
	}
	dsn, err := container.ConnectionString(ctx, "parseTime=true", "multiStatements=true")
	if err == nil {
		integrationDB, err = sql.Open("mysql", dsn)
	}
	if err == nil {
		err = integrationDB.PingContext(ctx)
	}
	if err == nil {
		err = mysqlmigration.Up(ctx, integrationDB, os.DirFS("../.."), "migrations")
	}
	if err == nil {
		err = mysqlmigration.Down(ctx, integrationDB, os.DirFS("../.."), "migrations")
	}
	if err == nil {
		err = mysqlmigration.Up(ctx, integrationDB, os.DirFS("../.."), "migrations")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "prepare integration database:", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}

	code := m.Run()
	_ = integrationDB.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}
