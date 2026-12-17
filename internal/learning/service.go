package learning

import (
	"context"
	"time"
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

func (s *Service) ListEnrollments(ctx context.Context, actorID, actorRole string, filter ListFilter) ([]EnrollmentSummary, error) {
	return s.store.ListEnrollments(ctx, actorID, actorRole, filter)
}

func (s *Service) GetEnrollmentDetail(ctx context.Context, enrollmentID, actorID, actorRole string) (*EnrollmentDetail, error) {
	meta, err := s.store.GetEnrollmentMeta(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}
	if actorRole != "admin" && meta.Summary.UserID != actorID && !(actorRole == "instructor" && meta.InstructorID == actorID) {
		return nil, ErrForbidden
	}
	modules, err := s.store.GetEnrollmentModules(ctx, enrollmentID, meta.Summary.CourseID)
	if err != nil {
		return nil, err
	}
	return &EnrollmentDetail{
		EnrollmentSummary: meta.Summary,
		Modules:           modules,
	}, nil
}

func (s *Service) UpdateLessonProgress(ctx context.Context, enrollmentID, lessonID string, completed bool, actorID, actorRole string) (*LessonProgressResult, error) {
	meta, err := s.store.GetEnrollmentMeta(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}
	if actorRole != "admin" && meta.Summary.UserID != actorID {
		return nil, ErrForbidden
	}
	if meta.Summary.Status == StatusRevoked {
		return nil, ErrEnrollmentRevoked
	}
	return s.store.UpdateLessonProgress(ctx, enrollmentID, meta.Summary.CourseID, meta.Summary.Status, lessonID, completed, s.now().Truncate(time.Second))
}

func (s *Service) DownloadCertificate(ctx context.Context, enrollmentID, format, actorID, actorRole string) (*CertificatePayload, error) {
	meta, err := s.store.GetEnrollmentMeta(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}
	if actorRole != "admin" && meta.Summary.UserID != actorID {
		return nil, ErrForbidden
	}
	if meta.Summary.Status != StatusCompleted || meta.Summary.ProgressPercent != 100 {
		return nil, ErrCertificateNotAvailable
	}
	return RenderCertificate(meta.Summary, format)
}
