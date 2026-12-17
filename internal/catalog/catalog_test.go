package catalog_test

import (
	"context"
	"errors"
	"testing"

	"github.com/devexpert-io/factory-api/internal/catalog"
	"github.com/devexpert-io/factory-api/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func setupCatalogService(t *testing.T) *catalog.Service {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{BcryptCost: bcrypt.MinCost}); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return catalog.NewService(catalog.NewStore(conn))
}

func TestListCoursesAndFilters(t *testing.T) {
	ctx := context.Background()
	svc := setupCatalogService(t)

	all, err := svc.ListCourses(ctx, catalog.ListFilter{}, false)
	if err != nil {
		t.Fatalf("ListCourses: %v", err)
	}
	if len(all) != 6 {
		t.Fatalf("expected 6 seeded courses, got %d", len(all))
	}

	filtered, err := svc.ListCourses(ctx, catalog.ListFilter{Category: "Backend", Level: "intermediate"}, false)
	if err != nil {
		t.Fatalf("ListCourses filtered: %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != "crs_go_backend" {
		t.Fatalf("unexpected backend filter result: %+v", filtered)
	}
	if filtered[0].LessonsCount != 9 || filtered[0].NextEdition == nil {
		t.Fatalf("expected 9 lessons and next edition, got %+v", filtered[0])
	}

	byQuery, err := svc.ListCourses(ctx, catalog.ListFilter{Query: "opentelemetry"}, false)
	if err != nil {
		t.Fatalf("ListCourses query: %v", err)
	}
	if len(byQuery) != 1 || byQuery[0].ID != "crs_k8s_sre" {
		t.Fatalf("unexpected query result: %+v", byQuery)
	}
}

func TestCourseDetailMarkdownVisibility(t *testing.T) {
	ctx := context.Background()
	svc := setupCatalogService(t)

	// Anonymous viewer sees preview markdown only
	anonDetail, err := svc.GetCourseDetail(ctx, "arquitectura-apis-go", "", "")
	if err != nil {
		t.Fatalf("GetCourseDetail by slug: %v", err)
	}
	if len(anonDetail.Modules) != 3 || len(anonDetail.Editions) != 2 {
		t.Fatalf("unexpected structure: modules=%d editions=%d", len(anonDetail.Modules), len(anonDetail.Editions))
	}
	if anonDetail.Modules[0].Lessons[0].ContentMarkdown == nil {
		t.Error("expected preview lesson to expose content_markdown to anonymous viewer")
	}
	if anonDetail.Modules[0].Lessons[1].ContentMarkdown != nil {
		t.Error("expected non-preview lesson to hide content_markdown from anonymous viewer")
	}

	// Enrolled student (Ana in crs_go_backend) sees full markdown
	enrolledDetail, err := svc.GetCourseDetail(ctx, "crs_go_backend", "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("GetCourseDetail enrolled: %v", err)
	}
	if enrolledDetail.Modules[0].Lessons[1].ContentMarkdown == nil {
		t.Error("expected enrolled student to see non-preview content_markdown")
	}
}

func TestAdminCourseCRUDAndDeleteGuard(t *testing.T) {
	ctx := context.Background()
	svc := setupCatalogService(t)

	// Cannot delete course with existing orders
	if err := svc.DeleteCourse(ctx, "crs_go_backend"); !errors.Is(err, catalog.ErrCourseInUse) {
		t.Fatalf("expected ErrCourseInUse, got %v", err)
	}

	// Create unpublished draft course
	draft := false
	created, err := svc.CreateCourse(ctx, catalog.CreateCourseInput{
		Slug:          "arquitectura-hexagonal-practica",
		Title:         "Arquitectura Hexagonal Práctica",
		Subtitle:      "Dominio puro sin sobreingeniería",
		Description:   "Aprende a diseñar límites de dominio.",
		Level:         catalog.LevelAdvanced,
		Category:      "Backend",
		InstructorID:  "usr_instructor_nino",
		PriceCents:    54900,
		DurationHours: 30,
		Published:     &draft,
	})
	if err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	if created.Published {
		t.Fatal("expected draft course to be unpublished")
	}

	// Non-admin cannot see unpublished course
	nonAdminList, _ := svc.ListCourses(ctx, catalog.ListFilter{IncludeUnpublished: true}, false)
	if len(nonAdminList) != 6 {
		t.Fatalf("non-admin should still see 6 published courses, got %d", len(nonAdminList))
	}
	adminList, _ := svc.ListCourses(ctx, catalog.ListFilter{IncludeUnpublished: true}, true)
	if len(adminList) != 7 {
		t.Fatalf("admin should see 7 courses including draft, got %d", len(adminList))
	}

	// Create edition for the new course
	ed, err := svc.CreateEdition(ctx, created.ID, catalog.CreateEditionInput{
		Code:      "HEX-2027-01",
		Name:      "Edición Otoño 2027",
		StartDate: "2027-09-15",
		EndDate:   "2027-11-15",
		Capacity:  30,
	})
	if err != nil {
		t.Fatalf("CreateEdition: %v", err)
	}
	if ed.Status != catalog.EditionUpcoming {
		t.Errorf("expected default edition status upcoming, got %q", ed.Status)
	}

	// Update course
	pub := true
	updated, err := svc.UpdateCourse(ctx, created.ID, catalog.UpdateCourseInput{
		Title:         "Arquitectura Hexagonal Práctica v2",
		Subtitle:      "Dominio puro",
		Description:   "Descripción actualizada",
		Level:         catalog.LevelAdvanced,
		Category:      "Backend",
		InstructorID:  "usr_instructor_nino",
		PriceCents:    59900,
		DurationHours: 32,
		Published:     &pub,
	})
	if err != nil {
		t.Fatalf("UpdateCourse: %v", err)
	}
	if !updated.Published || updated.PriceCents != 59900 {
		t.Fatalf("unexpected updated course: %+v", updated)
	}

	// Delete succeeds because no orders/enrollments exist
	if err := svc.DeleteCourse(ctx, created.ID); err != nil {
		t.Fatalf("DeleteCourse: %v", err)
	}
}
