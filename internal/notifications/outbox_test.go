package notifications_test

import (
	"context"
	"testing"

	"github.com/devexpert-io/factory-api/internal/db"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"golang.org/x/crypto/bcrypt"
)

func TestOutboxEnqueueAndListFiltering(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{BcryptCost: bcrypt.MinCost}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	store := notifications.NewOutboxStore(conn)
	uid := "usr_student_ana"
	n, err := store.Enqueue(ctx, conn, notifications.EnqueueInput{
		EventType:       notifications.EventInstallmentPaid,
		RecipientEmail:  "ana.test@example.com",
		RecipientUserID: &uid,
		Subject:         "Cuota 3 pagada",
		Body:            "Se ha confirmado el cobro de la cuota 3.",
		Payload:         map[string]any{"order_id": "ord_002", "installment_number": 3},
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if n.Status != notifications.StatusPending {
		t.Errorf("expected status pending, got %q", n.Status)
	}

	all, total, err := store.List(ctx, notifications.ListFilter{Limit: 10, Offset: 0})
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	if total != 5 || len(all) != 5 {
		t.Fatalf("expected 5 notifications, got total=%d len=%d", total, len(all))
	}

	filtered, filteredTotal, err := store.List(ctx, notifications.ListFilter{
		EventType: notifications.EventInstallmentPaid,
		Status:    notifications.StatusPending,
		Limit:     10,
	})
	if err != nil {
		t.Fatalf("List filtered: %v", err)
	}
	if filteredTotal != 1 || len(filtered) != 1 || filtered[0].ID != n.ID {
		t.Fatalf("unexpected filtered result: total=%d items=%+v", filteredTotal, filtered)
	}

	// Verify pagination limit and offset.
	paged, pagedTotal, err := store.List(ctx, notifications.ListFilter{Limit: 2, Offset: 1})
	if err != nil {
		t.Fatalf("List paged: %v", err)
	}
	if pagedTotal != 5 || len(paged) != 2 {
		t.Fatalf("expected pagedTotal=5 len=2, got total=%d len=%d", pagedTotal, len(paged))
	}
}
