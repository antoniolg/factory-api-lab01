package learning_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/devexpert-io/factory-api/internal/db"
	"github.com/devexpert-io/factory-api/internal/learning"
	"golang.org/x/crypto/bcrypt"
)

func setupLearningService(t *testing.T) *learning.Service {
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
	return learning.NewService(learning.NewStore(conn))
}

func TestComputeProgressPercent(t *testing.T) {
	cases := []struct {
		done, total, want int
	}{
		{0, 0, 0},
		{0, 9, 0},
		{2, 9, 22},
		{7, 9, 78},
		{8, 9, 89},
		{9, 9, 100},
	}
	for _, tc := range cases {
		if got := learning.ComputeProgressPercent(tc.done, tc.total); got != tc.want {
			t.Errorf("ComputeProgressPercent(%d, %d) = %d, want %d", tc.done, tc.total, got, tc.want)
		}
	}
}

func TestProgressCompletionAndUncheckCycle(t *testing.T) {
	ctx := context.Background()
	svc := setupLearningService(t)

	// Ana has 7/9 completed on enr_001 -> certificate unavailable
	if _, err := svc.DownloadCertificate(ctx, "enr_001", "html", "usr_student_ana", "student"); !errors.Is(err, learning.ErrCertificateNotAvailable) {
		t.Fatalf("expected ErrCertificateNotAvailable at 78%%, got %v", err)
	}

	// Complete lessons 3_2 and 3_3
	res1, err := svc.UpdateLessonProgress(ctx, "enr_001", "les_go_3_2", true, "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("complete 3_2: %v", err)
	}
	if res1.ProgressPercent != 89 || res1.EnrollmentStatus != learning.StatusActive {
		t.Fatalf("unexpected progress after 8/9: %+v", res1)
	}

	res2, err := svc.UpdateLessonProgress(ctx, "enr_001", "les_go_3_3", true, "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("complete 3_3: %v", err)
	}
	if res2.ProgressPercent != 100 || res2.EnrollmentStatus != learning.StatusCompleted || !res2.CertificateAvailable {
		t.Fatalf("expected 100%% completed with certificate available: %+v", res2)
	}

	// Certificate now succeeds
	cert, err := svc.DownloadCertificate(ctx, "enr_001", "html", "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("DownloadCertificate after 100%%: %v", err)
	}
	if !strings.Contains(cert.Body, "Ana García López") || !strings.Contains(cert.Body, "FC-CERT-enr_001") {
		t.Fatalf("certificate missing expected content: %s", cert.Body)
	}

	// Unchecking returns enrollment to active and revokes certificate availability
	res3, err := svc.UpdateLessonProgress(ctx, "enr_001", "les_go_3_3", false, "usr_student_ana", "student")
	if err != nil {
		t.Fatalf("uncheck 3_3: %v", err)
	}
	if res3.ProgressPercent != 89 || res3.EnrollmentStatus != learning.StatusActive || res3.CertificateAvailable {
		t.Fatalf("expected reverted active status after uncheck: %+v", res3)
	}
}

func TestUTF8CertificateAndRevokedEnrollmentGuard(t *testing.T) {
	ctx := context.Background()
	svc := setupLearningService(t)

	// Sofía Núñez Álvarez has completed enr_004
	htmlCert, err := svc.DownloadCertificate(ctx, "enr_004", "html", "usr_student_sofia", "student")
	if err != nil {
		t.Fatalf("DownloadCertificate html: %v", err)
	}
	if !strings.Contains(htmlCert.ContentType, "utf-8") || !strings.Contains(htmlCert.Body, "Sofía Núñez Álvarez") {
		t.Fatalf("UTF-8 HTML certificate failed: contentType=%q", htmlCert.ContentType)
	}

	txtCert, err := svc.DownloadCertificate(ctx, "enr_004", "text", "usr_student_sofia", "student")
	if err != nil {
		t.Fatalf("DownloadCertificate text: %v", err)
	}
	if !strings.Contains(txtCert.Body, "Sofía Núñez Álvarez") || !strings.Contains(txtCert.Body, "FC-CERT-enr_004") {
		t.Fatalf("UTF-8 text certificate failed: %s", txtCert.Body)
	}

	// Other student cannot download Sofía's certificate
	if _, err := svc.DownloadCertificate(ctx, "enr_004", "html", "usr_student_ana", "student"); !errors.Is(err, learning.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for another student, got %v", err)
	}

	// Revoked enrollment cannot update lesson progress
	if _, err := svc.UpdateLessonProgress(ctx, "enr_003", "les_flutter_1_1", true, "usr_student_ana", "student"); !errors.Is(err, learning.ErrEnrollmentRevoked) {
		t.Fatalf("expected ErrEnrollmentRevoked for enr_003, got %v", err)
	}
}

func TestListEnrollmentsByRole(t *testing.T) {
	ctx := context.Background()
	svc := setupLearningService(t)

	anaList, err := svc.ListEnrollments(ctx, "usr_student_ana", "student", learning.ListFilter{})
	if err != nil || len(anaList) != 3 {
		t.Fatalf("expected 3 enrollments for Ana, got len=%d err=%v", len(anaList), err)
	}

	ninoList, err := svc.ListEnrollments(ctx, "usr_instructor_nino", "instructor", learning.ListFilter{})
	if err != nil || len(ninoList) != 2 {
		t.Fatalf("expected 2 enrollments for instructor Nino (Go + Testing), got len=%d err=%v", len(ninoList), err)
	}

	adminList, err := svc.ListEnrollments(ctx, "usr_admin_campus", "admin", learning.ListFilter{})
	if err != nil || len(adminList) != 4 {
		t.Fatalf("expected 4 enrollments for admin, got len=%d err=%v", len(adminList), err)
	}
}
