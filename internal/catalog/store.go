package catalog

import (
	"context"
	"database/sql"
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

func (s *Store) ListCourses(ctx context.Context, includeUnpublished bool) ([]CourseSummary, error) {
	where := "WHERE c.published = 1"
	if includeUnpublished {
		where = ""
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT c.id, c.slug, c.title, c.subtitle, c.description, c.level, c.category,
		       c.instructor_id, u.full_name, c.price_cents, c.currency, c.duration_hours,
		       c.cover_accent, c.published,
		       (SELECT COUNT(*) FROM lessons l WHERE l.course_id = c.id) AS lessons_count
		FROM courses c
		JOIN users u ON u.id = c.instructor_id
		%s
		ORDER BY c.created_at ASC, c.id ASC
	`, where))
	if err != nil {
		return nil, fmt.Errorf("list courses: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]CourseSummary, 0)
	for rows.Next() {
		var c CourseSummary
		var published int
		if err := rows.Scan(
			&c.ID, &c.Slug, &c.Title, &c.Subtitle, &c.Description, &c.Level, &c.Category,
			&c.InstructorID, &c.InstructorName, &c.PriceCents, &c.Currency, &c.DurationHours,
			&c.CoverAccent, &published, &c.LessonsCount,
		); err != nil {
			return nil, fmt.Errorf("scan course summary: %w", err)
		}
		c.Published = published == 1
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate courses: %w", err)
	}

	for i := range items {
		ed, err := s.findNextEdition(ctx, items[i].ID)
		if err != nil {
			return nil, err
		}
		items[i].NextEdition = ed
	}
	return items, nil
}

func (s *Store) GetCourseSummaryByIDOrSlug(ctx context.Context, idOrSlug string) (*CourseSummary, error) {
	var c CourseSummary
	var published int
	err := s.db.QueryRowContext(ctx, `
		SELECT c.id, c.slug, c.title, c.subtitle, c.description, c.level, c.category,
		       c.instructor_id, u.full_name, c.price_cents, c.currency, c.duration_hours,
		       c.cover_accent, c.published,
		       (SELECT COUNT(*) FROM lessons l WHERE l.course_id = c.id) AS lessons_count
		FROM courses c
		JOIN users u ON u.id = c.instructor_id
		WHERE c.id = ? OR c.slug = ?
		LIMIT 1
	`, idOrSlug, idOrSlug).Scan(
		&c.ID, &c.Slug, &c.Title, &c.Subtitle, &c.Description, &c.Level, &c.Category,
		&c.InstructorID, &c.InstructorName, &c.PriceCents, &c.Currency, &c.DurationHours,
		&c.CoverAccent, &published, &c.LessonsCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCourseNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get course summary: %w", err)
	}
	c.Published = published == 1
	ed, err := s.findNextEdition(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	c.NextEdition = ed
	return &c, nil
}

func (s *Store) findNextEdition(ctx context.Context, courseID string) (*Edition, error) {
	var ed Edition
	err := s.db.QueryRowContext(ctx, `
		SELECT id, course_id, code, name, start_date, end_date, capacity, enrolled_count, status
		FROM editions
		WHERE course_id = ? AND status IN ('active', 'upcoming')
		ORDER BY start_date ASC, id ASC
		LIMIT 1
	`, courseID).Scan(
		&ed.ID, &ed.CourseID, &ed.Code, &ed.Name, &ed.StartDate, &ed.EndDate,
		&ed.Capacity, &ed.EnrolledCount, &ed.Status,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find next edition: %w", err)
	}
	return &ed, nil
}

func (s *Store) ListEditionsByCourse(ctx context.Context, courseID string) ([]Edition, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, course_id, code, name, start_date, end_date, capacity, enrolled_count, status
		FROM editions
		WHERE course_id = ?
		ORDER BY start_date ASC, id ASC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list editions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	editions := make([]Edition, 0)
	for rows.Next() {
		var ed Edition
		if err := rows.Scan(
			&ed.ID, &ed.CourseID, &ed.Code, &ed.Name, &ed.StartDate, &ed.EndDate,
			&ed.Capacity, &ed.EnrolledCount, &ed.Status,
		); err != nil {
			return nil, fmt.Errorf("scan edition: %w", err)
		}
		editions = append(editions, ed)
	}
	return editions, rows.Err()
}

func (s *Store) ListModulesWithLessons(ctx context.Context, courseID string, includeFullMarkdown bool) ([]CourseModule, error) {
	modRows, err := s.db.QueryContext(ctx, `
		SELECT id, course_id, title, description, order_index
		FROM course_modules
		WHERE course_id = ?
		ORDER BY order_index ASC, id ASC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list course modules: %w", err)
	}
	defer func() { _ = modRows.Close() }()

	modules := make([]CourseModule, 0)
	modIdx := make(map[string]int)
	for modRows.Next() {
		var m CourseModule
		if err := modRows.Scan(&m.ID, &m.CourseID, &m.Title, &m.Description, &m.OrderIndex); err != nil {
			return nil, fmt.Errorf("scan module: %w", err)
		}
		m.Lessons = make([]LessonSummary, 0)
		modIdx[m.ID] = len(modules)
		modules = append(modules, m)
	}
	if err := modRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate modules: %w", err)
	}

	lesRows, err := s.db.QueryContext(ctx, `
		SELECT id, module_id, title, content_markdown, duration_minutes, order_index, is_preview
		FROM lessons
		WHERE course_id = ?
		ORDER BY order_index ASC, id ASC
	`, courseID)
	if err != nil {
		return nil, fmt.Errorf("list lessons: %w", err)
	}
	defer func() { _ = lesRows.Close() }()

	for lesRows.Next() {
		var l LessonSummary
		var content string
		var isPreview int
		if err := lesRows.Scan(&l.ID, &l.ModuleID, &l.Title, &content, &l.DurationMinutes, &l.OrderIndex, &isPreview); err != nil {
			return nil, fmt.Errorf("scan lesson: %w", err)
		}
		l.IsPreview = isPreview == 1
		if l.IsPreview || includeFullMarkdown {
			c := content
			l.ContentMarkdown = &c
		}
		if idx, ok := modIdx[l.ModuleID]; ok {
			modules[idx].Lessons = append(modules[idx].Lessons, l)
		}
	}
	return modules, lesRows.Err()
}

func (s *Store) UserHasCourseEnrollment(ctx context.Context, userID, courseID string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM enrollments
		WHERE user_id = ? AND course_id = ? AND status IN ('active', 'completed')
	`, userID, courseID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("check course enrollment: %w", err)
	}
	return count > 0, nil
}

func (s *Store) UserExists(ctx context.Context, userID string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("check user exists: %w", err)
	}
	return count > 0, nil
}

func (s *Store) CreateCourse(ctx context.Context, c *CourseSummary, now time.Time) error {
	pub := 0
	if c.Published {
		pub = 1
	}
	nowStr := now.UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO courses (
			id, slug, title, subtitle, description, level, category,
			instructor_id, price_cents, currency, duration_hours, cover_accent,
			published, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'EUR', ?, ?, ?, ?, ?)
	`, c.ID, c.Slug, c.Title, c.Subtitle, c.Description, c.Level, c.Category,
		c.InstructorID, c.PriceCents, c.DurationHours, c.CoverAccent, pub, nowStr, nowStr)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrSlugAlreadyExists
		}
		return fmt.Errorf("insert course: %w", err)
	}
	return nil
}

func (s *Store) UpdateCourse(ctx context.Context, courseID string, in UpdateCourseInput, accent string, now time.Time) error {
	pub := 0
	if in.Published != nil && *in.Published {
		pub = 1
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE courses
		SET title = ?, subtitle = ?, description = ?, level = ?, category = ?,
		    instructor_id = ?, price_cents = ?, duration_hours = ?, cover_accent = ?,
		    published = ?, updated_at = ?
		WHERE id = ?
	`, in.Title, in.Subtitle, in.Description, in.Level, in.Category,
		in.InstructorID, in.PriceCents, in.DurationHours, accent,
		pub, now.UTC().Format(time.RFC3339), courseID)
	if err != nil {
		return fmt.Errorf("update course: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrCourseNotFound
	}
	return nil
}

func (s *Store) DeleteCourse(ctx context.Context, courseID string) error {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM courses WHERE id = ?`, courseID).Scan(&exists); err != nil {
		return fmt.Errorf("check course exists: %w", err)
	}
	if exists == 0 {
		return ErrCourseNotFound
	}

	var refs int
	if err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM orders WHERE course_id = ?) +
		       (SELECT COUNT(*) FROM enrollments WHERE course_id = ?)
	`, courseID, courseID).Scan(&refs); err != nil {
		return fmt.Errorf("check course references: %w", err)
	}
	if refs > 0 {
		return ErrCourseInUse
	}

	// Clear optional ticket links if any, then delete course.
	if _, err := s.db.ExecContext(ctx, `UPDATE support_tickets SET course_id = NULL WHERE course_id = ?`, courseID); err != nil {
		return fmt.Errorf("clear ticket course ref: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM courses WHERE id = ?`, courseID); err != nil {
		return fmt.Errorf("delete course: %w", err)
	}
	return nil
}

func (s *Store) CreateEdition(ctx context.Context, ed *Edition, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO editions (
			id, course_id, code, name, start_date, end_date,
			capacity, enrolled_count, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
	`, ed.ID, ed.CourseID, ed.Code, ed.Name, ed.StartDate, ed.EndDate,
		ed.Capacity, ed.Status, now.UTC().Format(time.RFC3339))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrEditionCodeExists
		}
		return fmt.Errorf("insert edition: %w", err)
	}
	return nil
}
