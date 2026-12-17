package learning

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) ListEnrollments(ctx context.Context, actorID, actorRole string, filter ListFilter) ([]EnrollmentSummary, error) {
	var conds []string
	var args []any

	switch actorRole {
	case "admin":
		// sees all
	case "instructor":
		conds = append(conds, "(e.user_id = ? OR c.instructor_id = ?)")
		args = append(args, actorID, actorID)
	default:
		conds = append(conds, "e.user_id = ?")
		args = append(args, actorID)
	}

	if v := strings.TrimSpace(filter.Status); v != "" {
		conds = append(conds, "e.status = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.CourseID); v != "" {
		conds = append(conds, "e.course_id = ?")
		args = append(args, v)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT e.id, e.user_id, u.full_name, e.course_id, c.slug, c.title, c.cover_accent,
		       e.edition_id, ed.name, e.order_id, e.status, e.progress_percent,
		       (SELECT COUNT(*) FROM lesson_progress lp WHERE lp.enrollment_id = e.id AND lp.completed = 1) AS completed_lessons,
		       (SELECT COUNT(*) FROM lessons l WHERE l.course_id = e.course_id) AS total_lessons,
		       e.enrolled_at, e.completed_at, e.revoked_at
		FROM enrollments e
		JOIN users u ON u.id = e.user_id
		JOIN courses c ON c.id = e.course_id
		JOIN editions ed ON ed.id = e.edition_id
		%s
		ORDER BY e.enrolled_at DESC, e.id DESC
	`, whereClause)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]EnrollmentSummary, 0)
	for rows.Next() {
		item, err := scanEnrollmentSummary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetEnrollmentMeta(ctx context.Context, enrollmentID string) (*enrollmentMeta, error) {
	var e EnrollmentSummary
	var instructorID string
	var enrolledStr string
	var completedStr, revokedStr sql.NullString

	err := s.db.QueryRowContext(ctx, `
		SELECT e.id, e.user_id, u.full_name, e.course_id, c.slug, c.title, c.cover_accent,
		       e.edition_id, ed.name, e.order_id, e.status, e.progress_percent,
		       (SELECT COUNT(*) FROM lesson_progress lp WHERE lp.enrollment_id = e.id AND lp.completed = 1) AS completed_lessons,
		       (SELECT COUNT(*) FROM lessons l WHERE l.course_id = e.course_id) AS total_lessons,
		       e.enrolled_at, e.completed_at, e.revoked_at, c.instructor_id
		FROM enrollments e
		JOIN users u ON u.id = e.user_id
		JOIN courses c ON c.id = e.course_id
		JOIN editions ed ON ed.id = e.edition_id
		WHERE e.id = ?
	`, enrollmentID).Scan(
		&e.ID, &e.UserID, &e.StudentName, &e.CourseID, &e.CourseSlug, &e.CourseTitle, &e.CourseAccent,
		&e.EditionID, &e.EditionName, &e.OrderID, &e.Status, &e.ProgressPercent,
		&e.CompletedLessons, &e.TotalLessons,
		&enrolledStr, &completedStr, &revokedStr, &instructorID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEnrollmentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get enrollment meta: %w", err)
	}
	e.EnrolledAt, _ = time.Parse(time.RFC3339, enrolledStr)
	if completedStr.Valid && completedStr.String != "" {
		if t, err := time.Parse(time.RFC3339, completedStr.String); err == nil {
			e.CompletedAt = &t
		}
	}
	if revokedStr.Valid && revokedStr.String != "" {
		if t, err := time.Parse(time.RFC3339, revokedStr.String); err == nil {
			e.RevokedAt = &t
		}
	}
	e.CertificateAvailable = e.Status == StatusCompleted && e.ProgressPercent == 100
	return &enrollmentMeta{Summary: e, InstructorID: instructorID}, nil
}

func (s *Store) GetEnrollmentModules(ctx context.Context, enrollmentID, courseID string) ([]EnrollmentModuleItem, error) {
	modRows, err := s.db.QueryContext(ctx, `
		SELECT id, title, description, order_index
		FROM course_modules
		WHERE course_id = ?
		ORDER BY order_index ASC, id ASC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list enrollment modules: %w", err)
	}
	defer func() { _ = modRows.Close() }()

	modules := make([]EnrollmentModuleItem, 0)
	modIdx := make(map[string]int)
	for modRows.Next() {
		var m EnrollmentModuleItem
		if err := modRows.Scan(&m.ID, &m.Title, &m.Description, &m.OrderIndex); err != nil {
			return nil, fmt.Errorf("scan enrollment module: %w", err)
		}
		m.Lessons = make([]EnrollmentLessonItem, 0)
		modIdx[m.ID] = len(modules)
		modules = append(modules, m)
	}
	if err := modRows.Err(); err != nil {
		return nil, err
	}

	lesRows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.module_id, l.title, l.content_markdown, l.duration_minutes, l.order_index,
		       COALESCE(lp.completed, 0), lp.completed_at
		FROM lessons l
		LEFT JOIN lesson_progress lp ON lp.lesson_id = l.id AND lp.enrollment_id = ?
		WHERE l.course_id = ?
		ORDER BY l.order_index ASC, l.id ASC
	`, enrollmentID, courseID)
	if err != nil {
		return nil, fmt.Errorf("list enrollment lessons: %w", err)
	}
	defer func() { _ = lesRows.Close() }()

	for lesRows.Next() {
		var item EnrollmentLessonItem
		var completedInt int
		var completedStr sql.NullString
		if err := lesRows.Scan(
			&item.ID, &item.ModuleID, &item.Title, &item.ContentMarkdown,
			&item.DurationMinutes, &item.OrderIndex, &completedInt, &completedStr,
		); err != nil {
			return nil, fmt.Errorf("scan enrollment lesson: %w", err)
		}
		item.Completed = completedInt == 1
		if completedStr.Valid && completedStr.String != "" {
			if t, err := time.Parse(time.RFC3339, completedStr.String); err == nil {
				item.CompletedAt = &t
			}
		}
		if idx, ok := modIdx[item.ModuleID]; ok {
			modules[idx].Lessons = append(modules[idx].Lessons, item)
		}
	}
	return modules, lesRows.Err()
}

func (s *Store) UpdateLessonProgress(ctx context.Context, enrollmentID, courseID, currentStatus, lessonID string, completed bool, now time.Time) (*LessonProgressResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin progress tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var lessonExists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lessons WHERE id = ? AND course_id = ?`, lessonID, courseID).Scan(&lessonExists); err != nil {
		return nil, fmt.Errorf("check lesson in course: %w", err)
	}
	if lessonExists == 0 {
		return nil, ErrLessonNotFound
	}

	nowStr := now.UTC().Format(time.RFC3339)
	completedInt := 0
	var completedAtVal any = nil
	var completedAtPtr *time.Time
	if completed {
		completedInt = 1
		completedAtVal = nowStr
		t := now.UTC().Truncate(time.Second)
		completedAtPtr = &t
	}

	progID := "prg_" + randHex(6)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO lesson_progress (id, enrollment_id, lesson_id, completed, completed_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(enrollment_id, lesson_id) DO UPDATE SET
			completed = excluded.completed,
			completed_at = excluded.completed_at,
			updated_at = excluded.updated_at
	`, progID, enrollmentID, lessonID, completedInt, completedAtVal, nowStr); err != nil {
		return nil, fmt.Errorf("upsert lesson progress: %w", err)
	}

	var totalLessons, completedLessons int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM lessons WHERE course_id = ?`, courseID).Scan(&totalLessons); err != nil {
		return nil, fmt.Errorf("count total lessons: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM lesson_progress WHERE enrollment_id = ? AND completed = 1
	`, enrollmentID).Scan(&completedLessons); err != nil {
		return nil, fmt.Errorf("count completed lessons: %w", err)
	}

	pct := ComputeProgressPercent(completedLessons, totalLessons)
	newStatus := currentStatus
	if totalLessons > 0 && completedLessons == totalLessons {
		newStatus = StatusCompleted
		if _, err := tx.ExecContext(ctx, `
			UPDATE enrollments
			SET progress_percent = ?, status = 'completed', completed_at = COALESCE(completed_at, ?)
			WHERE id = ?
		`, pct, nowStr, enrollmentID); err != nil {
			return nil, fmt.Errorf("mark enrollment completed: %w", err)
		}
	} else {
		if newStatus == StatusCompleted {
			newStatus = StatusActive
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE enrollments
			SET progress_percent = ?, status = ?, completed_at = NULL
			WHERE id = ?
		`, pct, newStatus, enrollmentID); err != nil {
			return nil, fmt.Errorf("update enrollment progress: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit progress tx: %w", err)
	}

	return &LessonProgressResult{
		EnrollmentID:         enrollmentID,
		LessonID:             lessonID,
		Completed:            completed,
		CompletedAt:          completedAtPtr,
		ProgressPercent:      pct,
		CompletedLessons:     completedLessons,
		TotalLessons:         totalLessons,
		EnrollmentStatus:     newStatus,
		CertificateAvailable: newStatus == StatusCompleted && pct == 100,
	}, nil
}

func scanEnrollmentSummary(rows *sql.Rows) (EnrollmentSummary, error) {
	var e EnrollmentSummary
	var enrolledStr string
	var completedStr, revokedStr sql.NullString
	if err := rows.Scan(
		&e.ID, &e.UserID, &e.StudentName, &e.CourseID, &e.CourseSlug, &e.CourseTitle, &e.CourseAccent,
		&e.EditionID, &e.EditionName, &e.OrderID, &e.Status, &e.ProgressPercent,
		&e.CompletedLessons, &e.TotalLessons,
		&enrolledStr, &completedStr, &revokedStr,
	); err != nil {
		return EnrollmentSummary{}, fmt.Errorf("scan enrollment summary: %w", err)
	}
	e.EnrolledAt, _ = time.Parse(time.RFC3339, enrolledStr)
	if completedStr.Valid && completedStr.String != "" {
		if t, err := time.Parse(time.RFC3339, completedStr.String); err == nil {
			e.CompletedAt = &t
		}
	}
	if revokedStr.Valid && revokedStr.String != "" {
		if t, err := time.Parse(time.RFC3339, revokedStr.String); err == nil {
			e.RevokedAt = &t
		}
	}
	e.CertificateAvailable = e.Status == StatusCompleted && e.ProgressPercent == 100
	return e, nil
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
