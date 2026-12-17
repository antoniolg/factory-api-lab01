package support_test

import (
	"context"
	"errors"
	"testing"

	"github.com/devexpert-io/factory-api/internal/db"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"github.com/devexpert-io/factory-api/internal/support"
	"golang.org/x/crypto/bcrypt"
)

func setupSupport(t *testing.T) (*support.Service, *notifications.OutboxStore) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{BcryptCost: bcrypt.MinCost}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	outbox := notifications.NewOutboxStore(conn)
	return support.NewService(support.NewStore(conn, outbox)), outbox
}

func TestTicketCreateStaffReplyAndStatusTransitions(t *testing.T) {
	ctx := context.Background()
	svc, outbox := setupSupport(t)
	ordID := "ord_002"

	// Ana creates a ticket linked to ord_002
	created, err := svc.CreateTicket(ctx, support.CreateTicketInput{
		UserID:   "usr_student_ana",
		UserRole: "student",
		Subject:  "Consulta sobre recibo de cuota",
		Category: support.CategoryBilling,
		OrderID:  &ordID,
		Message:  "¿Podéis confirmar cuándo se actualiza el recibo de la segunda cuota?",
	})
	if err != nil {
		t.Fatalf("CreateTicket: %v", err)
	}
	if created.Status != support.StatusOpen || created.Priority != support.PriorityNormal || len(created.Messages) != 1 {
		t.Fatalf("unexpected created ticket: %+v", created)
	}

	// Another student cannot view Ana's ticket
	if _, err := svc.GetTicketDetail(ctx, created.ID, "usr_student_sofia", "student"); !errors.Is(err, support.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for Sofia, got %v", err)
	}

	// Instructor Nino replies -> ticket transitions from open to in_progress and enqueues ticket.replied
	reply, err := svc.CreateMessage(ctx, support.CreateMessageInput{
		TicketID:  created.ID,
		AuthorID:  "usr_instructor_nino",
		ActorRole: "instructor",
		Body:      "Hola Ana, el recibo cubre el importe total desde el alta y puedes descargarlo en cualquier momento.",
	})
	if err != nil {
		t.Fatalf("CreateMessage staff: %v", err)
	}
	if !reply.IsStaff {
		t.Error("expected staff reply to set is_staff=true")
	}

	detail, err := svc.GetTicketDetail(ctx, created.ID, "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("GetTicketDetail: %v", err)
	}
	if detail.Status != support.StatusInProgress || len(detail.Messages) != 2 {
		t.Fatalf("expected in_progress with 2 messages, got status=%q count=%d", detail.Status, len(detail.Messages))
	}

	// Admin closes ticket -> subsequent messages return ErrTicketClosed
	closed := support.StatusClosed
	updated, err := svc.UpdateTicket(ctx, created.ID, support.UpdateTicketInput{Status: &closed})
	if err != nil || updated.Status != support.StatusClosed {
		t.Fatalf("UpdateTicket closed: %+v err=%v", updated, err)
	}
	if _, err := svc.CreateMessage(ctx, support.CreateMessageInput{
		TicketID:  created.ID,
		AuthorID:  "usr_student_ana",
		ActorRole: "student",
		Body:      "Mensaje tras cierre",
	}); !errors.Is(err, support.ErrTicketClosed) {
		t.Fatalf("expected ErrTicketClosed, got %v", err)
	}

	// Check outbox has both ticket.created and ticket.replied
	createdNotifs, _, _ := outbox.List(ctx, notifications.ListFilter{EventType: notifications.EventTicketCreated})
	repliedNotifs, _, _ := outbox.List(ctx, notifications.ListFilter{EventType: notifications.EventTicketReplied})
	if len(createdNotifs) != 1 || len(repliedNotifs) < 2 {
		t.Fatalf("unexpected outbox counts: created=%d replied=%d", len(createdNotifs), len(repliedNotifs))
	}
}

func TestTicketVisibilityByRole(t *testing.T) {
	ctx := context.Background()
	svc, _ := setupSupport(t)

	anaTickets, err := svc.ListTickets(ctx, "usr_student_ana", "student", support.ListFilter{})
	if err != nil || len(anaTickets) != 2 {
		t.Fatalf("expected 2 tickets for Ana, got %d err=%v", len(anaTickets), err)
	}

	staffTickets, err := svc.ListTickets(ctx, "usr_instructor_nino", "instructor", support.ListFilter{})
	if err != nil || len(staffTickets) != 3 {
		t.Fatalf("expected 3 tickets for instructor, got %d err=%v", len(staffTickets), err)
	}
}
