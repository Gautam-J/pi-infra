// Package testdb gives each test its own Postgres database, with every
// migration, on the server of CHESS_TEST_DATABASE_URL.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/Gautam-J/chess-review/migrations"
)

// Empty creates a database without a migration and drops it when the test
// ends.
func Empty(t testing.TB) (*pgxpool.Config, *sql.DB) {
	t.Helper()
	url := os.Getenv("CHESS_TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("CHESS_TEST_DATABASE_URL is not set; run the tests with `make test`")
	}
	ctx := context.Background()
	server, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("testdb: connect: %v", err)
	}
	suffix := make([]byte, 6)
	rand.Read(suffix)
	name := "chess_test_" + hex.EncodeToString(suffix)
	// Roles are of the server, and tests run side by side: a lock keeps two
	// of them from making the role at the same time.
	if _, err := server.Exec(ctx, `select pg_advisory_lock(8700)`); err != nil {
		t.Fatalf("testdb: %v", err)
	}
	_, err = server.Exec(ctx, `do $$ begin
		if not exists (select 1 from pg_roles where rolname = 'chess_review') then create role chess_review login; end if;
	end $$`)
	server.Exec(ctx, `select pg_advisory_unlock(8700)`)
	if err != nil {
		t.Fatalf("testdb: role: %v", err)
	}
	if _, err := server.Exec(ctx, "create database "+name); err != nil {
		t.Fatalf("testdb: create database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := server.Exec(ctx, "drop database "+name+" with (force)"); err != nil {
			t.Errorf("testdb: drop database: %v", err)
		}
		server.Close(ctx)
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	cfg.ConnConfig.Database = name
	db := stdlib.OpenDB(*cfg.ConnConfig)
	t.Cleanup(func() { db.Close() })
	return cfg, db
}

// New creates a database with every migration and returns a pool that runs as
// the role chess_review, so tests meet the grants of production.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	cfg, db := Empty(t)
	if _, err := migrations.Up(ctx, db); err != nil {
		t.Fatalf("testdb: migrate: %v", err)
	}
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "set role chess_review")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
