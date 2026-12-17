package catalog

import (
	"errors"
	"time"
)

const (
	LevelBeginner     = "beginner"
	LevelIntermediate = "intermediate"
	LevelAdvanced     = "advanced"

	EditionUpcoming  = "upcoming"
	EditionActive    = "active"
	EditionCompleted = "completed"
	EditionArchived  = "archived"
)

var (
	ErrCourseNotFound    = errors.New("course not found")
	ErrSlugAlreadyExists = errors.New("course slug already exists")
	ErrCourseInUse       = errors.New("course has existing orders or enrollments")
	ErrEditionCodeExists = errors.New("edition code already exists")
	ErrValidation        = errors.New("validation error")
)

type ValidationError struct {
	Message string
	Details map[string]any
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrValidation }

type Edition struct {
	ID            string `json:"id"`
	CourseID      string `json:"course_id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	Capacity      int    `json:"capacity"`
	EnrolledCount int    `json:"enrolled_count"`
	Status        string `json:"status"`
}

type LessonSummary struct {
	ID              string  `json:"id"`
	ModuleID        string  `json:"module_id"`
	Title           string  `json:"title"`
	DurationMinutes int     `json:"duration_minutes"`
	OrderIndex      int     `json:"order_index"`
	IsPreview       bool    `json:"is_preview"`
	ContentMarkdown *string `json:"content_markdown"`
}

type CourseModule struct {
	ID          string          `json:"id"`
	CourseID    string          `json:"course_id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	OrderIndex  int             `json:"order_index"`
	Lessons     []LessonSummary `json:"lessons"`
}

type CourseSummary struct {
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	Subtitle       string   `json:"subtitle"`
	Description    string   `json:"description"`
	Level          string   `json:"level"`
	Category       string   `json:"category"`
	InstructorID   string   `json:"instructor_id"`
	InstructorName string   `json:"instructor_name"`
	PriceCents     int64    `json:"price_cents"`
	Currency       string   `json:"currency"`
	DurationHours  int      `json:"duration_hours"`
	CoverAccent    string   `json:"cover_accent"`
	Published      bool     `json:"published"`
	LessonsCount   int      `json:"lessons_count"`
	NextEdition    *Edition `json:"next_edition"`
}

type CourseDetail struct {
	CourseSummary
	Editions []Edition      `json:"editions"`
	Modules  []CourseModule `json:"modules"`
}

type ListFilter struct {
	Query              string
	Category           string
	Level              string
	IncludeUnpublished bool
}

type CreateCourseInput struct {
	Slug          string
	Title         string
	Subtitle      string
	Description   string
	Level         string
	Category      string
	InstructorID  string
	PriceCents    int64
	DurationHours int
	CoverAccent   string
	Published     *bool
}

type UpdateCourseInput struct {
	Title         string
	Subtitle      string
	Description   string
	Level         string
	Category      string
	InstructorID  string
	PriceCents    int64
	DurationHours int
	CoverAccent   string
	Published     *bool
}

type CreateEditionInput struct {
	Code      string
	Name      string
	StartDate string
	EndDate   string
	Capacity  int
	Status    string
}

type courseRecord struct {
	CourseSummary
	CreatedAt time.Time
	UpdatedAt time.Time
}
