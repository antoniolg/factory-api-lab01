package support

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devexpert-io/factory-api/internal/notifications"
)

type Store struct {
	db     *sql.DB
	outbox *notifications.OutboxStore
}

func NewStore(db *sql.DB, outbox *notifications.OutboxStore) *Store {
	return &Store{db: db, outbox: outbox}
}

func (s *Store) ListTickets(ctx context.Context, actorID, actorRole string, filter ListFilter) ([]TicketSummary, error) {
	var conds []string
	var args []any

	if actorRole != "admin" && actorRole != "instructor" {
		conds = append(conds, "t.user_id = ?")
		args = append(args, actorID)
	}
	if v := strings.TrimSpace(filter.Status); v != "" {
		conds = append(conds, "t.status = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.Category); v != "" {
		conds = append(conds, "t.category = ?")
		args = append(args, v)
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT t.id, t.ticket_number, t.user_id, u.full_name, t.course_id, t.order_id,
		       t.subject, t.category, t.status, t.priority,
		       (SELECT COUNT(*) FROM support_messages m WHERE m.ticket_id = t.id) AS messages_count,
		       t.created_at, t.updated_at
		FROM support_tickets t
		JOIN users u ON u.id = t.user_id
		%s
		ORDER BY t.updated_at DESC, t.id DESC
	`, where), args...)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]TicketSummary, 0)
	for rows.Next() {
		item, err := scanTicketSummaryRows(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetTicketSummary(ctx context.Context, ticketID string) (*TicketSummary, string, error) {
	var t TicketSummary
	var ownerEmail string
	var courseID, orderID sql.NullString
	var createdStr, updatedStr string

	err := s.db.QueryRowContext(ctx, `
		SELECT t.id, t.ticket_number, t.user_id, u.full_name, u.email, t.course_id, t.order_id,
		       t.subject, t.category, t.status, t.priority,
		       (SELECT COUNT(*) FROM support_messages m WHERE m.ticket_id = t.id) AS messages_count,
		       t.created_at, t.updated_at
		FROM support_tickets t
		JOIN users u ON u.id = t.user_id
		WHERE t.id = ?
	`, ticketID).Scan(
		&t.ID, &t.TicketNumber, &t.UserID, &t.AuthorName, &ownerEmail,
		&courseID, &orderID, &t.Subject, &t.Category, &t.Status, &t.Priority,
		&t.MessagesCount, &createdStr, &updatedStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrTicketNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("get ticket summary: %w", err)
	}
	if courseID.Valid && courseID.String != "" {
		v := courseID.String
		t.CourseID = &v
	}
	if orderID.Valid && orderID.String != "" {
		v := orderID.String
		t.OrderID = &v
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return &t, ownerEmail, nil
}

func (s *Store) ListMessages(ctx context.Context, ticketID string) ([]TicketMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.ticket_id, m.author_id, u.full_name, u.role, m.body, m.is_staff, m.created_at
		FROM support_messages m
		JOIN users u ON u.id = m.author_id
		WHERE m.ticket_id = ?
		ORDER BY m.created_at ASC, m.id ASC
	`, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list ticket messages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	msgs := make([]TicketMessage, 0)
	for rows.Next() {
		var m TicketMessage
		var isStaff int
		var createdStr string
		if err := rows.Scan(
			&m.ID, &m.TicketID, &m.AuthorID, &m.AuthorName, &m.AuthorRole,
			&m.Body, &isStaff, &createdStr,
		); err != nil {
			return nil, fmt.Errorf("scan ticket message: %w", err)
		}
		m.IsStaff = isStaff == 1
		m.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (s *Store) CourseExists(ctx context.Context, courseID string) (bool, error) {
	var c int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses WHERE id = ?`, courseID).Scan(&c); err != nil {
		return false, err
	}
	return c > 0, nil
}

func (s *Store) OrderExists(ctx context.Context, orderID string) (bool, error) {
	var c int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE id = ?`, orderID).Scan(&c); err != nil {
		return false, err
	}
	return c > 0, nil
}

func (s *Store) CreateTicketTx(ctx context.Context, in CreateTicketInput, now time.Time) (*TicketDetail, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create ticket tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var authorName, authorEmail string
	if err := tx.QueryRowContext(ctx, `SELECT full_name, email FROM users WHERE id = ?`, in.UserID).
		Scan(&authorName, &authorEmail); err != nil {
		return nil, fmt.Errorf("load ticket author: %w", err)
	}

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_tickets`).Scan(&count); err != nil {
		return nil, fmt.Errorf("count tickets: %w", err)
	}
	var ticketNumber string
	for seq := count + 1; ; seq++ {
		cand := fmt.Sprintf("FC-TKT-%04d", seq)
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM support_tickets WHERE ticket_number = ?`, cand).Scan(&exists); err != nil {
			return nil, err
		}
		if exists == 0 {
			ticketNumber = cand
			break
		}
	}

	ticketID := "tkt_" + randHex(6)
	msgID := "msg_" + randHex(6)
	nowStr := now.UTC().Format(time.RFC3339)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_tickets (
			id, ticket_number, user_id, course_id, order_id, subject,
			category, status, priority, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, ?)
	`, ticketID, ticketNumber, in.UserID, in.CourseID, in.OrderID, in.Subject,
		in.Category, in.Priority, nowStr, nowStr); err != nil {
		return nil, fmt.Errorf("insert ticket: %w", err)
	}

	isStaff := in.UserRole == "instructor" || in.UserRole == "admin"
	isStaffInt := 0
	if isStaff {
		isStaffInt = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_messages (id, ticket_id, author_id, body, is_staff, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, msgID, ticketID, in.UserID, in.Message, isStaffInt, nowStr); err != nil {
		return nil, fmt.Errorf("insert initial ticket message: %w", err)
	}

	uid := in.UserID
	_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
		EventType:       notifications.EventTicketCreated,
		RecipientEmail:  authorEmail,
		RecipientUserID: &uid,
		Subject:         fmt.Sprintf("Ticket %s registrado · %s", ticketNumber, in.Subject),
		Body:            fmt.Sprintf("Hola %s, hemos recibido tu consulta (%s). Nuestro equipo te responderá muy pronto.", authorName, ticketNumber),
		Payload: map[string]any{
			"ticket_id":     ticketID,
			"ticket_number": ticketNumber,
			"category":      in.Category,
			"priority":      in.Priority,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("enqueue ticket.created: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create ticket tx: %w", err)
	}

	ts := now.UTC().Truncate(time.Second)
	return &TicketDetail{
		TicketSummary: TicketSummary{
			ID:            ticketID,
			TicketNumber:  ticketNumber,
			UserID:        in.UserID,
			AuthorName:    authorName,
			CourseID:      in.CourseID,
			OrderID:       in.OrderID,
			Subject:       in.Subject,
			Category:      in.Category,
			Status:        StatusOpen,
			Priority:      in.Priority,
			MessagesCount: 1,
			CreatedAt:     ts,
			UpdatedAt:     ts,
		},
		Messages: []TicketMessage{
			{
				ID:         msgID,
				TicketID:   ticketID,
				AuthorID:   in.UserID,
				AuthorName: authorName,
				AuthorRole: in.UserRole,
				Body:       in.Message,
				IsStaff:    isStaff,
				CreatedAt:  ts,
			},
		},
	}, nil
}

func (s *Store) AddMessageTx(ctx context.Context, ticket *TicketSummary, ownerEmail string, in CreateMessageInput, now time.Time) (*TicketMessage, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin add message tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var authorName, authorRole string
	if err := tx.QueryRowContext(ctx, `SELECT full_name, role FROM users WHERE id = ?`, in.AuthorID).
		Scan(&authorName, &authorRole); err != nil {
		return nil, fmt.Errorf("load message author: %w", err)
	}

	isStaff := authorRole == "instructor" || authorRole == "admin"
	isStaffInt := 0
	if isStaff {
		isStaffInt = 1
	}

	msgID := "msg_" + randHex(6)
	nowStr := now.UTC().Format(time.RFC3339)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO support_messages (id, ticket_id, author_id, body, is_staff, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, msgID, ticket.ID, in.AuthorID, in.Body, isStaffInt, nowStr); err != nil {
		return nil, fmt.Errorf("insert ticket message: %w", err)
	}

	newStatus := ticket.Status
	if isStaff && ticket.Status == StatusOpen {
		newStatus = StatusInProgress
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE support_tickets SET status = ?, updated_at = ? WHERE id = ?
	`, newStatus, nowStr, ticket.ID); err != nil {
		return nil, fmt.Errorf("update ticket timestamp/status: %w", err)
	}

	if isStaff {
		uid := ticket.UserID
		_, err = s.outbox.Enqueue(ctx, tx, notifications.EnqueueInput{
			EventType:       notifications.EventTicketReplied,
			RecipientEmail:  ownerEmail,
			RecipientUserID: &uid,
			Subject:         fmt.Sprintf("Nueva respuesta en tu ticket %s", ticket.TicketNumber),
			Body:            fmt.Sprintf("%s ha respondido a tu ticket '%s'.", authorName, ticket.Subject),
			Payload: map[string]any{
				"ticket_id":     ticket.ID,
				"ticket_number": ticket.TicketNumber,
				"message_id":    msgID,
			},
		})
		if err != nil {
			return nil, fmt.Errorf("enqueue ticket.replied: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit add message tx: %w", err)
	}

	return &TicketMessage{
		ID:         msgID,
		TicketID:   ticket.ID,
		AuthorID:   in.AuthorID,
		AuthorName: authorName,
		AuthorRole: authorRole,
		Body:       in.Body,
		IsStaff:    isStaff,
		CreatedAt:  now.UTC().Truncate(time.Second),
	}, nil
}

func (s *Store) UpdateTicket(ctx context.Context, ticketID string, status, priority string, now time.Time) (*TicketSummary, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE support_tickets
		SET status = ?, priority = ?, updated_at = ?
		WHERE id = ?
	`, status, priority, now.UTC().Format(time.RFC3339), ticketID)
	if err != nil {
		return nil, fmt.Errorf("update ticket: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return nil, ErrTicketNotFound
	}
	summary, _, err := s.GetTicketSummary(ctx, ticketID)
	return summary, err
}

func scanTicketSummaryRows(rows *sql.Rows) (TicketSummary, error) {
	var t TicketSummary
	var courseID, orderID sql.NullString
	var createdStr, updatedStr string
	if err := rows.Scan(
		&t.ID, &t.TicketNumber, &t.UserID, &t.AuthorName, &courseID, &orderID,
		&t.Subject, &t.Category, &t.Status, &t.Priority, &t.MessagesCount,
		&createdStr, &updatedStr,
	); err != nil {
		return TicketSummary{}, fmt.Errorf("scan ticket summary: %w", err)
	}
	if courseID.Valid && courseID.String != "" {
		v := courseID.String
		t.CourseID = &v
	}
	if orderID.Valid && orderID.String != "" {
		v := orderID.String
		t.OrderID = &v
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return t, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
