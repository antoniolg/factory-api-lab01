package support

import (
	"errors"
	"time"
)

const (
	CategoryBilling     = "billing"
	CategoryTechnical   = "technical"
	CategoryContent     = "content"
	CategoryCertificate = "certificate"
	CategoryOther       = "other"

	StatusOpen       = "open"
	StatusInProgress = "in_progress"
	StatusResolved   = "resolved"
	StatusClosed     = "closed"

	PriorityLow    = "low"
	PriorityNormal = "normal"
	PriorityHigh   = "high"
)

var (
	ErrTicketNotFound = errors.New("ticket not found")
	ErrForbidden      = errors.New("forbidden")
	ErrTicketClosed   = errors.New("ticket is closed")
	ErrValidation     = errors.New("validation error")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrValidation }

type TicketMessage struct {
	ID         string    `json:"id"`
	TicketID   string    `json:"ticket_id"`
	AuthorID   string    `json:"author_id"`
	AuthorName string    `json:"author_name"`
	AuthorRole string    `json:"author_role"`
	Body       string    `json:"body"`
	IsStaff    bool      `json:"is_staff"`
	CreatedAt  time.Time `json:"created_at"`
}

type TicketSummary struct {
	ID            string    `json:"id"`
	TicketNumber  string    `json:"ticket_number"`
	UserID        string    `json:"user_id"`
	AuthorName    string    `json:"author_name"`
	CourseID      *string   `json:"course_id"`
	OrderID       *string   `json:"order_id"`
	Subject       string    `json:"subject"`
	Category      string    `json:"category"`
	Status        string    `json:"status"`
	Priority      string    `json:"priority"`
	MessagesCount int       `json:"messages_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type TicketDetail struct {
	TicketSummary
	Messages []TicketMessage `json:"messages"`
}

type ListFilter struct {
	Status   string
	Category string
}

type CreateTicketInput struct {
	UserID   string
	UserRole string
	Subject  string
	Category string
	Priority string
	CourseID *string
	OrderID  *string
	Message  string
}

type CreateMessageInput struct {
	TicketID  string
	AuthorID  string
	ActorRole string
	Body      string
}

type UpdateTicketInput struct {
	Status   *string
	Priority *string
}
