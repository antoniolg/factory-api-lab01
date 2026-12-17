package notifications

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	EventOrderPaid       = "order.paid"
	EventInstallmentPaid = "installment.paid"
	EventOrderRefunded   = "order.refunded"
	EventTicketCreated   = "ticket.created"
	EventTicketReplied   = "ticket.replied"
)

const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

// Execer abstracts *sql.DB and *sql.Tx for transactional outbox inserts.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Notification represents a row in notifications_outbox.
type Notification struct {
	ID              string     `json:"id"`
	EventType       string     `json:"event_type"`
	RecipientEmail  string     `json:"recipient_email"`
	RecipientUserID *string    `json:"recipient_user_id"`
	Subject         string     `json:"subject"`
	Body            string     `json:"body"`
	PayloadJSON     string     `json:"payload_json"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	ProcessedAt     *time.Time `json:"processed_at"`
}

// EnqueueInput holds fields required to enqueue an outbox notification.
type EnqueueInput struct {
	EventType       string
	RecipientEmail  string
	RecipientUserID *string
	Subject         string
	Body            string
	Payload         any
}

// ListFilter configures outbox pagination and filtering.
type ListFilter struct {
	EventType string
	Status    string
	Limit     int
	Offset    int
}

// OutboxStore persists and queries notifications_outbox rows.
type OutboxStore struct {
	db *sql.DB
}

// NewOutboxStore creates a new OutboxStore.
func NewOutboxStore(db *sql.DB) *OutboxStore {
	return &OutboxStore{db: db}
}

// Enqueue inserts a pending notification using the provided DB or transaction.
func (s *OutboxStore) Enqueue(ctx context.Context, exec Execer, in EnqueueInput) (*Notification, error) {
	if exec == nil {
		exec = s.db
	}
	payloadBytes, err := json.Marshal(in.Payload)
	if err != nil {
		return nil, fmt.Errorf("marshal outbox payload: %w", err)
	}
	if string(payloadBytes) == "null" {
		payloadBytes = []byte("{}")
	}

	now := time.Now().UTC().Truncate(time.Second)
	id := "ntf_" + randomHex(8)
	n := &Notification{
		ID:              id,
		EventType:       in.EventType,
		RecipientEmail:  in.RecipientEmail,
		RecipientUserID: in.RecipientUserID,
		Subject:         in.Subject,
		Body:            in.Body,
		PayloadJSON:     string(payloadBytes),
		Status:          StatusPending,
		CreatedAt:       now,
		ProcessedAt:     nil,
	}

	_, err = exec.ExecContext(ctx, `
		INSERT INTO notifications_outbox (
			id, event_type, recipient_email, recipient_user_id,
			subject, body, payload_json, status, created_at, processed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)
	`, n.ID, n.EventType, n.RecipientEmail, n.RecipientUserID,
		n.Subject, n.Body, n.PayloadJSON, n.Status, n.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("insert outbox notification: %w", err)
	}
	return n, nil
}

// List returns paginated outbox notifications ordered newest first.
func (s *OutboxStore) List(ctx context.Context, filter ListFilter) ([]Notification, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var conds []string
	var args []any
	if v := strings.TrimSpace(filter.EventType); v != "" {
		conds = append(conds, "event_type = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.Status); v != "" {
		conds = append(conds, "status = ?")
		args = append(args, v)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM notifications_outbox " + whereClause
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count outbox notifications: %w", err)
	}

	listQuery := fmt.Sprintf(`
		SELECT id, event_type, recipient_email, recipient_user_id,
		       subject, body, payload_json, status, created_at, processed_at
		FROM notifications_outbox
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, whereClause)
	queryArgs := append(append([]any{}, args...), limit, offset)

	rows, err := s.db.QueryContext(ctx, listQuery, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list outbox notifications: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		var recipientUserID sql.NullString
		var createdAtStr string
		var processedAtStr sql.NullString

		if err := rows.Scan(
			&n.ID, &n.EventType, &n.RecipientEmail, &recipientUserID,
			&n.Subject, &n.Body, &n.PayloadJSON, &n.Status, &createdAtStr, &processedAtStr,
		); err != nil {
			return nil, 0, fmt.Errorf("scan outbox row: %w", err)
		}
		if recipientUserID.Valid {
			v := recipientUserID.String
			n.RecipientUserID = &v
		}
		n.CreatedAt, _ = time.Parse(time.RFC3339, createdAtStr)
		if processedAtStr.Valid && processedAtStr.String != "" {
			if t, err := time.Parse(time.RFC3339, processedAtStr.String); err == nil {
				n.ProcessedAt = &t
			}
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate outbox rows: %w", err)
	}
	return items, total, nil
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return strings.Repeat("0", nBytes*2)
	}
	return hex.EncodeToString(b)
}
