package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/devexpert-io/factory-api/internal/learning"
)

type lessonProgressRequest struct {
	Completed *bool `json:"completed"`
}

func (s *Server) handleListEnrollments(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	q := r.URL.Query()
	items, err := s.learning.ListEnrollments(r.Context(), actor.UserID, actor.Role, learning.ListFilter{
		Status:   q.Get("status"),
		CourseID: q.Get("course_id"),
	})
	if err != nil {
		s.writeLearningError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (s *Server) handleGetEnrollmentDetail(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	enrollmentID := r.PathValue("enrollmentId")
	detail, err := s.learning.GetEnrollmentDetail(r.Context(), enrollmentID, actor.UserID, actor.Role)
	if err != nil {
		s.writeLearningError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateLessonProgress(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	enrollmentID := r.PathValue("enrollmentId")
	lessonID := r.PathValue("lessonId")

	var req lessonProgressRequest
	if err := decodeJSON(w, r, &req); err != nil || req.Completed == nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "El campo booleano completed es obligatorio.", nil)
		return
	}

	res, err := s.learning.UpdateLessonProgress(r.Context(), enrollmentID, lessonID, *req.Completed, actor.UserID, actor.Role)
	if err != nil {
		s.writeLearningError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDownloadCertificate(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	enrollmentID := r.PathValue("enrollmentId")
	format := r.URL.Query().Get("format")

	cert, err := s.learning.DownloadCertificate(r.Context(), enrollmentID, format, actor.UserID, actor.Role)
	if err != nil {
		s.writeLearningError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", cert.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, cert.Filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(cert.Body))
}

func (s *Server) writeLearningError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *learning.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(w, r, http.StatusBadRequest, "validation_error", valErr.Message, nil)
	case errors.Is(err, learning.ErrEnrollmentNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Matrícula no encontrada.", nil)
	case errors.Is(err, learning.ErrLessonNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Lección no encontrada en este curso.", nil)
	case errors.Is(err, learning.ErrForbidden):
		writeError(w, r, http.StatusForbidden, "forbidden", "No tienes permisos para acceder a esta matrícula.", nil)
	case errors.Is(err, learning.ErrEnrollmentRevoked):
		writeError(w, r, http.StatusConflict, "enrollment_revoked", "No se puede actualizar el progreso de una matrícula revocada.", nil)
	case errors.Is(err, learning.ErrCertificateNotAvailable):
		writeError(w, r, http.StatusConflict, "certificate_not_available", "El certificado solo está disponible al completar el 100 % del curso.", nil)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
	}
}
