package learning

import (
	"errors"
	"time"
)

const (
	StatusActive    = "active"
	StatusCompleted = "completed"
	StatusRevoked   = "revoked"
)

var (
	ErrEnrollmentNotFound      = errors.New("enrollment not found")
	ErrLessonNotFound          = errors.New("lesson not found")
	ErrForbidden               = errors.New("forbidden")
	ErrEnrollmentRevoked       = errors.New("enrollment is revoked")
	ErrCertificateNotAvailable = errors.New("certificate not available")
	ErrValidation              = errors.New("validation error")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrValidation }

type EnrollmentSummary struct {
	ID                   string     `json:"id"`
	UserID               string     `json:"user_id"`
	StudentName          string     `json:"student_name"`
	CourseID             string     `json:"course_id"`
	CourseSlug           string     `json:"course_slug"`
	CourseTitle          string     `json:"course_title"`
	CourseAccent         string     `json:"course_accent"`
	EditionID            string     `json:"edition_id"`
	EditionName          string     `json:"edition_name"`
	OrderID              string     `json:"order_id"`
	Status               string     `json:"status"`
	ProgressPercent      int        `json:"progress_percent"`
	CompletedLessons     int        `json:"completed_lessons"`
	TotalLessons         int        `json:"total_lessons"`
	CertificateAvailable bool       `json:"certificate_available"`
	EnrolledAt           time.Time  `json:"enrolled_at"`
	CompletedAt          *time.Time `json:"completed_at"`
	RevokedAt            *time.Time `json:"revoked_at"`
}

type EnrollmentLessonItem struct {
	ID              string     `json:"id"`
	ModuleID        string     `json:"module_id"`
	Title           string     `json:"title"`
	ContentMarkdown string     `json:"content_markdown"`
	DurationMinutes int        `json:"duration_minutes"`
	OrderIndex      int        `json:"order_index"`
	Completed       bool       `json:"completed"`
	CompletedAt     *time.Time `json:"completed_at"`
}

type EnrollmentModuleItem struct {
	ID          string                 `json:"id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	OrderIndex  int                    `json:"order_index"`
	Lessons     []EnrollmentLessonItem `json:"lessons"`
}

type EnrollmentDetail struct {
	EnrollmentSummary
	Modules []EnrollmentModuleItem `json:"modules"`
}

type LessonProgressResult struct {
	EnrollmentID         string     `json:"enrollment_id"`
	LessonID             string     `json:"lesson_id"`
	Completed            bool       `json:"completed"`
	CompletedAt          *time.Time `json:"completed_at"`
	ProgressPercent      int        `json:"progress_percent"`
	CompletedLessons     int        `json:"completed_lessons"`
	TotalLessons         int        `json:"total_lessons"`
	EnrollmentStatus     string     `json:"enrollment_status"`
	CertificateAvailable bool       `json:"certificate_available"`
}

type ListFilter struct {
	Status   string
	CourseID string
}

type CertificatePayload struct {
	ContentType string
	Filename    string
	Body        string
}

type enrollmentMeta struct {
	Summary      EnrollmentSummary
	InstructorID string
}

// ComputeProgressPercent returns standard integer half-up percentage in [0, 100].
func ComputeProgressPercent(completedLessons, totalLessons int) int {
	if totalLessons <= 0 {
		return 0
	}
	if completedLessons < 0 {
		return 0
	}
	if completedLessons >= totalLessons {
		return 100
	}
	return (completedLessons*100 + totalLessons/2) / totalLessons
}
