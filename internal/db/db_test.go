package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/devexpert-io/factory-api/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func TestMigrateAndSeedIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "campus.db")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = conn.Close() }()

	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}

	var migCount int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migCount); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if migCount != 14 {
		t.Fatalf("expected exactly 14 migrations, got %d", migCount)
	}

	opts := db.SeedOptions{BcryptCost: bcrypt.MinCost}
	if err := db.Seed(ctx, conn, opts); err != nil {
		t.Fatalf("first Seed failed: %v", err)
	}
	if err := db.Seed(ctx, conn, opts); err != nil {
		t.Fatalf("second Seed failed: %v", err)
	}

	checks := []struct {
		table string
		want  int
	}{
		{"users", 5},
		{"courses", 6},
		{"editions", 8},
		{"course_modules", 18},
		{"lessons", 54},
		{"coupons", 4},
		{"orders", 4},
		{"payment_installments", 6},
		{"enrollments", 4},
		{"lesson_progress", 18},
		{"legacy_invoices", 4},
		{"legacy_invoice_seq", 2},
		{"support_tickets", 3},
		{"support_messages", 5},
		{"notifications_outbox", 4},
		{"refunds", 0},
	}
	for _, tc := range checks {
		var got int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+tc.table).Scan(&got); err != nil {
			t.Fatalf("count %s: %v", tc.table, err)
		}
		if got != tc.want {
			t.Errorf("table %s: got %d rows, want %d", tc.table, got, tc.want)
		}
	}

	// Verify WAL journal mode and foreign_keys pragma.
	var journalMode string
	if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("pragma journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("expected journal_mode=wal, got %q", journalMode)
	}
	var fk int
	if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys;`).Scan(&fk); err != nil {
		t.Fatalf("pragma foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Errorf("expected foreign_keys=1, got %d", fk)
	}
}
