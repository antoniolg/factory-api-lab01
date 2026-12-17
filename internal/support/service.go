package support

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type Service struct {
	store *Store
	now   func() time.Time
}

func NewService(store *Store) *Service {
	return &Service{
		store: store,
		now:   func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) ListTickets(ctx context.Context, actorID, actorRole string, filter ListFilter) ([]TicketSummary, error) {
	return s.store.ListTickets(ctx, actorID, actorRole, filter)
}

func (s *Service) GetTicketDetail(ctx context.Context, ticketID, actorID, actorRole string) (*TicketDetail, error) {
	summary, _, err := s.store.GetTicketSummary(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	if !canAccessTicket(summary.UserID, actorID, actorRole) {
		return nil, ErrForbidden
	}
	msgs, err := s.store.ListMessages(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	return &TicketDetail{
		TicketSummary: *summary,
		Messages:      msgs,
	}, nil
}

func (s *Service) CreateTicket(ctx context.Context, in CreateTicketInput) (*TicketDetail, error) {
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)
	in.Category = strings.TrimSpace(in.Category)
	in.Priority = strings.TrimSpace(in.Priority)
	if in.Priority == "" {
		in.Priority = PriorityNormal
	}

	if l := utf8.RuneCountInString(in.Subject); l < 4 || l > 200 {
		return nil, &ValidationError{Message: "El asunto debe tener entre 4 y 200 caracteres."}
	}
	if !isValidCategory(in.Category) {
		return nil, &ValidationError{Message: "La categoría del ticket no es válida."}
	}
	if !isValidPriority(in.Priority) {
		return nil, &ValidationError{Message: "La prioridad del ticket no es válida."}
	}
	if l := utf8.RuneCountInString(in.Message); l < 5 || l > 4000 {
		return nil, &ValidationError{Message: "El mensaje inicial debe tener entre 5 y 4000 caracteres."}
	}

	if in.CourseID != nil {
		trimmed := strings.TrimSpace(*in.CourseID)
		if trimmed == "" {
			in.CourseID = nil
		} else {
			ok, err := s.store.CourseExists(ctx, trimmed)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &ValidationError{Message: "El course_id indicado no existe."}
			}
			in.CourseID = &trimmed
		}
	}
	if in.OrderID != nil {
		trimmed := strings.TrimSpace(*in.OrderID)
		if trimmed == "" {
			in.OrderID = nil
		} else {
			ok, err := s.store.OrderExists(ctx, trimmed)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &ValidationError{Message: "El order_id indicado no existe."}
			}
			in.OrderID = &trimmed
		}
	}

	return s.store.CreateTicketTx(ctx, in, s.now().Truncate(time.Second))
}

func (s *Service) CreateMessage(ctx context.Context, in CreateMessageInput) (*TicketMessage, error) {
	in.Body = strings.TrimSpace(in.Body)
	if l := utf8.RuneCountInString(in.Body); l < 1 || l > 4000 {
		return nil, &ValidationError{Message: "El cuerpo del mensaje debe tener entre 1 y 4000 caracteres."}
	}

	summary, ownerEmail, err := s.store.GetTicketSummary(ctx, in.TicketID)
	if err != nil {
		return nil, err
	}
	if !canAccessTicket(summary.UserID, in.AuthorID, in.ActorRole) {
		return nil, ErrForbidden
	}
	if summary.Status == StatusClosed {
		return nil, ErrTicketClosed
	}

	return s.store.AddMessageTx(ctx, summary, ownerEmail, in, s.now().Truncate(time.Second))
}

func (s *Service) UpdateTicket(ctx context.Context, ticketID string, in UpdateTicketInput) (*TicketSummary, error) {
	if in.Status == nil && in.Priority == nil {
		return nil, &ValidationError{Message: "Debes indicar al menos status o priority para actualizar el ticket."}
	}
	summary, _, err := s.store.GetTicketSummary(ctx, ticketID)
	if err != nil {
		return nil, err
	}

	status := summary.Status
	if in.Status != nil {
		if !isValidStatus(*in.Status) {
			return nil, &ValidationError{Message: "Estado de ticket no válido."}
		}
		status = *in.Status
	}
	priority := summary.Priority
	if in.Priority != nil {
		if !isValidPriority(*in.Priority) {
			return nil, &ValidationError{Message: "Prioridad de ticket no válida."}
		}
		priority = *in.Priority
	}

	return s.store.UpdateTicket(ctx, ticketID, status, priority, s.now().Truncate(time.Second))
}

func canAccessTicket(ownerID, actorID, actorRole string) bool {
	return actorRole == "admin" || actorRole == "instructor" || ownerID == actorID
}

func isValidCategory(c string) bool {
	switch c {
	case CategoryBilling, CategoryTechnical, CategoryContent, CategoryCertificate, CategoryOther:
		return true
	default:
		return false
	}
}

func isValidStatus(s string) bool {
	switch s {
	case StatusOpen, StatusInProgress, StatusResolved, StatusClosed:
		return true
	default:
		return false
	}
}

func isValidPriority(p string) bool {
	switch p {
	case PriorityLow, PriorityNormal, PriorityHigh:
		return true
	default:
		return false
	}
}
