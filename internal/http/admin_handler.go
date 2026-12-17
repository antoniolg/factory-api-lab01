package httpapi

import (
	"net/http"
	"strconv"

	"github.com/devexpert-io/factory-api/internal/notifications"
)

func (s *Server) handleListOutboxNotifications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeError(w, r, http.StatusBadRequest, "validation_error", "limit debe estar entre 1 y 100.", nil)
			return
		}
		limit = n
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeError(w, r, http.StatusBadRequest, "validation_error", "offset debe ser mayor o igual a 0.", nil)
			return
		}
		offset = n
	}

	items, total, err := s.outbox.List(r.Context(), notifications.ListFilter{
		EventType: q.Get("event_type"),
		Status:    q.Get("status"),
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}
