package migrations_test

import (
	"context"
	"testing"

	"github.com/Gautam-J/chess-review/internal/testdb"
	"github.com/Gautam-J/chess-review/migrations"
)

func TestUpDownUp(t *testing.T) {
	_, db := testdb.Empty(t)
	ctx := context.Background()
	done, err := migrations.Up(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	for range done {
		if _, err := migrations.Down(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	if err := db.QueryRow(`select count(*) from pg_tables where schemaname = 'chess' and tablename <> 'goose_db_version'`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d tables left, %v", left, err)
	}
	if again, err := migrations.Up(ctx, db); err != nil || len(again) != len(done) {
		t.Errorf("up again: %d migrations, %v", len(again), err)
	}
}
