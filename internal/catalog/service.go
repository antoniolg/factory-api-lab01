package catalog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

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

func (s *Service) ListCourses(ctx context.Context, filter ListFilter, isAdmin bool) ([]CourseSummary, error) {
	includeUnpub := filter.IncludeUnpublished && isAdmin
	all, err := s.store.ListCourses(ctx, includeUnpub)
	if err != nil {
		return nil, err
	}

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	cat := strings.ToLower(strings.TrimSpace(filter.Category))
	lvl := strings.ToLower(strings.TrimSpace(filter.Level))

	out := make([]CourseSummary, 0, len(all))
	for _, c := range all {
		if cat != "" && strings.ToLower(c.Category) != cat {
			continue
		}
		if lvl != "" && strings.ToLower(c.Level) != lvl {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(c.Title + " " + c.Subtitle + " " + c.Description)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) GetCourseDetail(ctx context.Context, idOrSlug, viewerUserID, viewerRole string) (*CourseDetail, error) {
	summary, err := s.store.GetCourseSummaryByIDOrSlug(ctx, idOrSlug)
	if err != nil {
		return nil, err
	}
	if !summary.Published && viewerRole != "admin" {
		return nil, ErrCourseNotFound
	}

	editions, err := s.store.ListEditionsByCourse(ctx, summary.ID)
	if err != nil {
		return nil, err
	}

	hasFullAccess := viewerRole == "admin" || viewerRole == "instructor"
	if !hasFullAccess && viewerUserID != "" {
		enrolled, err := s.store.UserHasCourseEnrollment(ctx, viewerUserID, summary.ID)
		if err != nil {
			return nil, err
		}
		hasFullAccess = enrolled
	}

	modules, err := s.store.ListModulesWithLessons(ctx, summary.ID, hasFullAccess)
	if err != nil {
		return nil, err
	}

	return &CourseDetail{
		CourseSummary: *summary,
		Editions:      editions,
		Modules:       modules,
	}, nil
}

func (s *Service) CreateCourse(ctx context.Context, in CreateCourseInput) (*CourseSummary, error) {
	in.Slug = strings.TrimSpace(in.Slug)
	in.Title = strings.TrimSpace(in.Title)
	in.Subtitle = strings.TrimSpace(in.Subtitle)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	in.InstructorID = strings.TrimSpace(in.InstructorID)

	if !slugPattern.MatchString(in.Slug) {
		return nil, &ValidationError{Message: "El slug solo puede contener minúsculas, números y guiones."}
	}
	if err := validateCourseCommon(in.Title, in.Subtitle, in.Level, in.Category, in.InstructorID, in.PriceCents, in.DurationHours); err != nil {
		return nil, err
	}

	exists, err := s.store.UserExists(ctx, in.InstructorID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, &ValidationError{Message: "El instructor_id indicado no existe."}
	}

	accent := strings.TrimSpace(in.CoverAccent)
	if accent == "" {
		accent = "#2563EB"
	}
	published := true
	if in.Published != nil {
		published = *in.Published
	}

	c := &CourseSummary{
		ID:            "crs_" + randomHex(6),
		Slug:          in.Slug,
		Title:         in.Title,
		Subtitle:      in.Subtitle,
		Description:   in.Description,
		Level:         in.Level,
		Category:      in.Category,
		InstructorID:  in.InstructorID,
		PriceCents:    in.PriceCents,
		Currency:      "EUR",
		DurationHours: in.DurationHours,
		CoverAccent:   accent,
		Published:     published,
	}
	if err := s.store.CreateCourse(ctx, c, s.now().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return s.store.GetCourseSummaryByIDOrSlug(ctx, c.ID)
}

func (s *Service) UpdateCourse(ctx context.Context, courseID string, in UpdateCourseInput) (*CourseSummary, error) {
	existing, err := s.store.GetCourseSummaryByIDOrSlug(ctx, courseID)
	if err != nil {
		return nil, err
	}

	in.Title = strings.TrimSpace(in.Title)
	in.Subtitle = strings.TrimSpace(in.Subtitle)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	in.InstructorID = strings.TrimSpace(in.InstructorID)

	if in.Published == nil {
		return nil, &ValidationError{Message: "El campo published es obligatorio."}
	}
	if err := validateCourseCommon(in.Title, in.Subtitle, in.Level, in.Category, in.InstructorID, in.PriceCents, in.DurationHours); err != nil {
		return nil, err
	}

	exists, err := s.store.UserExists(ctx, in.InstructorID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, &ValidationError{Message: "El instructor_id indicado no existe."}
	}

	accent := strings.TrimSpace(in.CoverAccent)
	if accent == "" {
		accent = existing.CoverAccent
	}

	if err := s.store.UpdateCourse(ctx, existing.ID, in, accent, s.now().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return s.store.GetCourseSummaryByIDOrSlug(ctx, existing.ID)
}

func (s *Service) DeleteCourse(ctx context.Context, courseID string) error {
	return s.store.DeleteCourse(ctx, courseID)
}

func (s *Service) CreateEdition(ctx context.Context, courseID string, in CreateEditionInput) (*Edition, error) {
	course, err := s.store.GetCourseSummaryByIDOrSlug(ctx, courseID)
	if err != nil {
		return nil, err
	}

	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.StartDate = strings.TrimSpace(in.StartDate)
	in.EndDate = strings.TrimSpace(in.EndDate)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = EditionUpcoming
	}

	if l := utf8.RuneCountInString(in.Code); l < 3 || l > 40 {
		return nil, &ValidationError{Message: "El código de edición debe tener entre 3 y 40 caracteres."}
	}
	if l := utf8.RuneCountInString(in.Name); l < 3 || l > 120 {
		return nil, &ValidationError{Message: "El nombre de la edición debe tener entre 3 y 120 caracteres."}
	}
	startT, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return nil, &ValidationError{Message: "start_date debe tener formato YYYY-MM-DD."}
	}
	endT, err := time.Parse("2006-01-02", in.EndDate)
	if err != nil {
		return nil, &ValidationError{Message: "end_date debe tener formato YYYY-MM-DD."}
	}
	if endT.Before(startT) {
		return nil, &ValidationError{Message: "end_date no puede ser anterior a start_date."}
	}
	if in.Capacity < 1 {
		return nil, &ValidationError{Message: "La capacidad debe ser mayor o igual a 1."}
	}
	if !isValidEditionStatus(in.Status) {
		return nil, &ValidationError{Message: "Estado de edición no válido."}
	}

	ed := &Edition{
		ID:            "ed_" + randomHex(6),
		CourseID:      course.ID,
		Code:          in.Code,
		Name:          in.Name,
		StartDate:     in.StartDate,
		EndDate:       in.EndDate,
		Capacity:      in.Capacity,
		EnrolledCount: 0,
		Status:        in.Status,
	}
	if err := s.store.CreateEdition(ctx, ed, s.now().Truncate(time.Second)); err != nil {
		return nil, err
	}
	return ed, nil
}

func validateCourseCommon(title, subtitle, level, category, instructorID string, priceCents int64, durationHours int) error {
	if l := utf8.RuneCountInString(title); l < 3 || l > 160 {
		return &ValidationError{Message: "El título debe tener entre 3 y 160 caracteres."}
	}
	if utf8.RuneCountInString(subtitle) > 240 {
		return &ValidationError{Message: "El subtítulo no puede superar 240 caracteres."}
	}
	if level != LevelBeginner && level != LevelIntermediate && level != LevelAdvanced {
		return &ValidationError{Message: "El nivel debe ser beginner, intermediate o advanced."}
	}
	if category == "" {
		return &ValidationError{Message: "La categoría es obligatoria."}
	}
	if instructorID == "" {
		return &ValidationError{Message: "El campo instructor_id es obligatorio."}
	}
	if priceCents < 0 {
		return &ValidationError{Message: "price_cents no puede ser negativo."}
	}
	if durationHours < 1 {
		return &ValidationError{Message: "duration_hours debe ser mayor o igual a 1."}
	}
	return nil
}

func isValidEditionStatus(status string) bool {
	switch status {
	case EditionUpcoming, EditionActive, EditionCompleted, EditionArchived:
		return true
	default:
		return false
	}
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
