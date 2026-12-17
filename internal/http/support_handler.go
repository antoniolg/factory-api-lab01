package httpapi

import (
	"errors"
	"net/http"

	"github.com/devexpert-io/factory-api/internal/support"
)

type createTicketRequest struct {
	Subject  string  `json:"subject"`
	Category string  `json:"category"`
	Priority string  `json:"priority"`
	CourseID *string `json:"course_id"`
	OrderID  *string `json:"order_id"`
	Message  string  `json:"message"`
}

type createTicketMessageRequest struct {
	Body string `json:"body"`
}

type updateTicketRequest struct {
	Status   *string `json:"status"`
	Priority *string `json:"priority"`
}

func (s *Server) handleListTickets(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	q := r.URL.Query()
	items, err := s.support.ListTickets(r.Context(), actor.UserID, actor.Role, support.ListFilter{
		Status:   q.Get("status"),
		Category: q.Get("category"),
	})
	if err != nil {
		s.writeSupportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (s *Server) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	var req createTicketRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	detail, err := s.support.CreateTicket(r.Context(), support.CreateTicketInput{
		UserID:   actor.UserID,
		UserRole: actor.Role,
		Subject:  req.Subject,
		Category: req.Category,
		Priority: req.Priority,
		CourseID: req.CourseID,
		OrderID:  req.OrderID,
		Message:  req.Message,
	})
	if err != nil {
		s.writeSupportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, detail)
}

func (s *Server) handleGetTicketDetail(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	ticketID := r.PathValue("ticketId")
	detail, err := s.support.GetTicketDetail(r.Context(), ticketID, actor.UserID, actor.Role)
	if err != nil {
		s.writeSupportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleCreateTicketMessage(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	ticketID := r.PathValue("ticketId")
	var req createTicketMessageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	msg, err := s.support.CreateMessage(r.Context(), support.CreateMessageInput{
		TicketID:  ticketID,
		AuthorID:  actor.UserID,
		ActorRole: actor.Role,
		Body:      req.Body,
	})
	if err != nil {
		s.writeSupportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleUpdateTicket(w http.ResponseWriter, r *http.Request) {
	ticketID := r.PathValue("ticketId")
	var req updateTicketRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	summary, err := s.support.UpdateTicket(r.Context(), ticketID, support.UpdateTicketInput{
		Status:   req.Status,
		Priority: req.Priority,
	})
	if err != nil {
		s.writeSupportError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) writeSupportError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *support.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(w, r, http.StatusBadRequest, "validation_error", valErr.Message, nil)
	case errors.Is(err, support.ErrTicketNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Ticket de soporte no encontrado.", nil)
	case errors.Is(err, support.ErrForbidden):
		writeError(w, r, http.StatusForbidden, "forbidden", "No tienes permisos para acceder a este ticket.", nil)
	case errors.Is(err, support.ErrTicketClosed):
		writeError(w, r, http.StatusConflict, "ticket_closed", "No se pueden añadir mensajes a un ticket cerrado.", nil)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
	}
}
