package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/catalog"
)

type createCourseRequest struct {
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Subtitle      string `json:"subtitle"`
	Description   string `json:"description"`
	Level         string `json:"level"`
	Category      string `json:"category"`
	InstructorID  string `json:"instructor_id"`
	PriceCents    int64  `json:"price_cents"`
	DurationHours int    `json:"duration_hours"`
	CoverAccent   string `json:"cover_accent"`
	Published     *bool  `json:"published"`
}

type updateCourseRequest struct {
	Title         string `json:"title"`
	Subtitle      string `json:"subtitle"`
	Description   string `json:"description"`
	Level         string `json:"level"`
	Category      string `json:"category"`
	InstructorID  string `json:"instructor_id"`
	PriceCents    int64  `json:"price_cents"`
	DurationHours int    `json:"duration_hours"`
	CoverAccent   string `json:"cover_accent"`
	Published     *bool  `json:"published"`
}

type createEditionRequest struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Capacity  int    `json:"capacity"`
	Status    string `json:"status"`
}

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	actor, hasActor := actorFromContext(r.Context())
	isAdmin := hasActor && actor.Role == auth.RoleAdmin

	q := r.URL.Query()
	includeUnpub, _ := strconv.ParseBool(q.Get("include_unpublished"))

	items, err := s.catalog.ListCourses(r.Context(), catalog.ListFilter{
		Query:              q.Get("q"),
		Category:           q.Get("category"),
		Level:              q.Get("level"),
		IncludeUnpublished: includeUnpub,
	}, isAdmin)
	if err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (s *Server) handleGetCourseDetail(w http.ResponseWriter, r *http.Request) {
	courseID := r.PathValue("courseId")
	actor, _ := actorFromContext(r.Context())
	detail, err := s.catalog.GetCourseDetail(r.Context(), courseID, actor.UserID, actor.Role)
	if err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	var req createCourseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	course, err := s.catalog.CreateCourse(r.Context(), catalog.CreateCourseInput{
		Slug:          req.Slug,
		Title:         req.Title,
		Subtitle:      req.Subtitle,
		Description:   req.Description,
		Level:         req.Level,
		Category:      req.Category,
		InstructorID:  req.InstructorID,
		PriceCents:    req.PriceCents,
		DurationHours: req.DurationHours,
		CoverAccent:   req.CoverAccent,
		Published:     req.Published,
	})
	if err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, course)
}

func (s *Server) handleUpdateCourse(w http.ResponseWriter, r *http.Request) {
	courseID := r.PathValue("courseId")
	var req updateCourseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	course, err := s.catalog.UpdateCourse(r.Context(), courseID, catalog.UpdateCourseInput{
		Title:         req.Title,
		Subtitle:      req.Subtitle,
		Description:   req.Description,
		Level:         req.Level,
		Category:      req.Category,
		InstructorID:  req.InstructorID,
		PriceCents:    req.PriceCents,
		DurationHours: req.DurationHours,
		CoverAccent:   req.CoverAccent,
		Published:     req.Published,
	})
	if err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, course)
}

func (s *Server) handleDeleteCourse(w http.ResponseWriter, r *http.Request) {
	courseID := r.PathValue("courseId")
	if err := s.catalog.DeleteCourse(r.Context(), courseID); err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCreateCourseEdition(w http.ResponseWriter, r *http.Request) {
	courseID := r.PathValue("courseId")
	var req createEditionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	ed, err := s.catalog.CreateEdition(r.Context(), courseID, catalog.CreateEditionInput{
		Code:      req.Code,
		Name:      req.Name,
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
		Capacity:  req.Capacity,
		Status:    req.Status,
	})
	if err != nil {
		s.writeCatalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, ed)
}

func (s *Server) writeCatalogError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *catalog.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(w, r, http.StatusBadRequest, "validation_error", valErr.Message, valErr.Details)
	case errors.Is(err, catalog.ErrCourseNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "Curso no encontrado.", nil)
	case errors.Is(err, catalog.ErrSlugAlreadyExists):
		writeError(w, r, http.StatusConflict, "slug_already_exists", "Ya existe un curso con ese slug.", nil)
	case errors.Is(err, catalog.ErrCourseInUse):
		writeError(w, r, http.StatusConflict, "course_in_use", "No se puede eliminar un curso con pedidos o matrículas existentes.", nil)
	case errors.Is(err, catalog.ErrEditionCodeExists):
		writeError(w, r, http.StatusConflict, "edition_code_exists", "Ya existe una edición con ese código.", nil)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
	}
}
