package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func setupAuthService(t *testing.T, nowFn func() time.Time) *auth.Service {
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
	return auth.NewService(auth.NewStore(conn), auth.Config{
		JWTSecret:  "test-secret-key",
		BcryptCost: bcrypt.MinCost,
		Now:        nowFn,
	})
}

func TestJWTSignAndVerify(t *testing.T) {
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	secret := []byte("super-secret")
	tok, err := auth.SignHS256(auth.Claims{
		Sub:   "usr_student_ana",
		Email: "ana.test@example.com",
		Role:  auth.RoleStudent,
		Iat:   now.Unix(),
		Exp:   now.Add(time.Hour).Unix(),
		Iss:   auth.TokenIssuer,
	}, secret)
	if err != nil {
		t.Fatalf("SignHS256: %v", err)
	}

	claims, err := auth.VerifyHS256(tok, secret, now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("VerifyHS256 valid: %v", err)
	}
	if claims.Sub != "usr_student_ana" || claims.Role != auth.RoleStudent {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Expired token
	if _, err := auth.VerifyHS256(tok, secret, now.Add(2*time.Hour)); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
	}

	// Wrong secret
	if _, err := auth.VerifyHS256(tok, []byte("wrong-secret"), now); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for wrong secret, got %v", err)
	}

	// Tampered payload
	parts := strings.Split(tok, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]
	if _, err := auth.VerifyHS256(tampered, secret, now); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for tampered token, got %v", err)
	}
}

func TestComputeInitialsUTF8(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"Sofía Núñez Álvarez", "SN"},
		{"Ana García López", "AG"},
		{"Ángel", "ÁN"},
		{"  Elena   Vidal ", "EV"},
	}
	for _, tc := range cases {
		if got := auth.ComputeInitials(tc.name); got != tc.want {
			t.Errorf("ComputeInitials(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRegisterLoginRefreshAndLogoutLifecycle(t *testing.T) {
	ctx := context.Background()
	current := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc := setupAuthService(t, func() time.Time { return current })

	// Register new student
	reg, err := svc.Register(ctx, "Lucia.Dev@example.com", "CampusPassword2027!", "Lucía Morales Torres")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if reg.User.Email != "lucia.dev@example.com" || reg.User.Role != auth.RoleStudent || reg.User.AvatarInitials != "LM" {
		t.Fatalf("unexpected registered user: %+v", reg.User)
	}
	if !strings.HasPrefix(reg.RefreshToken, "rt_") || reg.TokenType != "Bearer" || reg.ExpiresIn != 3600 {
		t.Fatalf("unexpected token metadata: %+v", reg)
	}

	// Duplicate email fails with ErrEmailAlreadyExists
	if _, err := svc.Register(ctx, "lucia.dev@example.com", "CampusPassword2027!", "Lucía"); !errors.Is(err, auth.ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
	}

	// Seeded account login
	loginRes, err := svc.Login(ctx, "ana.test@example.com", db.DemoPassword)
	if err != nil {
		t.Fatalf("Login seeded user: %v", err)
	}
	if loginRes.User.ID != "usr_student_ana" {
		t.Fatalf("expected usr_student_ana, got %q", loginRes.User.ID)
	}

	// Invalid password fails
	if _, err := svc.Login(ctx, "ana.test@example.com", "WrongPass123!"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// Refresh rotates token and invalidates old one
	rotated, err := svc.Refresh(ctx, loginRes.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if rotated.RefreshToken == loginRes.RefreshToken {
		t.Fatal("expected rotated refresh token to differ from original")
	}
	if _, err := svc.Refresh(ctx, loginRes.RefreshToken); !errors.Is(err, auth.ErrRefreshTokenInvalid) {
		t.Fatalf("expected replay of old refresh token to fail with ErrRefreshTokenInvalid, got %v", err)
	}

	// Logout revokes current refresh token
	if err := svc.Logout(ctx, loginRes.User.ID, rotated.RefreshToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.Refresh(ctx, rotated.RefreshToken); !errors.Is(err, auth.ErrRefreshTokenInvalid) {
		t.Fatalf("expected refresh after logout to fail, got %v", err)
	}
}

func TestRegisterValidationErrors(t *testing.T) {
	ctx := context.Background()
	svc := setupAuthService(t, nil)

	cases := []struct {
		email, pass, name string
	}{
		{"invalid-email", "ValidPass123!", "Nombre Apellido"},
		{"ok@example.com", "short", "Nombre Apellido"},
		{"ok@example.com", "ValidPass123!", "A"},
	}
	for _, tc := range cases {
		if _, err := svc.Register(ctx, tc.email, tc.pass, tc.name); !errors.Is(err, auth.ErrValidation) {
			t.Errorf("expected ErrValidation for (%q, %q, %q), got %v", tc.email, tc.pass, tc.name, err)
		}
	}
}

func TestRBACHelpers(t *testing.T) {
	if auth.IsStaff(auth.RoleStudent) {
		t.Error("student should not be staff")
	}
	if !auth.IsStaff(auth.RoleInstructor) || !auth.IsStaff(auth.RoleAdmin) {
		t.Error("instructor and admin should be staff")
	}
	if !auth.HasRole(auth.RoleAdmin, auth.RoleAdmin) || auth.HasRole(auth.RoleStudent, auth.RoleAdmin) {
		t.Error("HasRole mismatch")
	}
}

func TestJWTRejectsMalformedAndWrongAlg(t *testing.T) {
	now := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"two_segments", "abc.def"},
		{"invalid_base64", "!!!.@@@.###"},
		{"alg_none", "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiJ1MSIsInJvbGUiOiJhZG1pbiIsImlzcyI6ImZhY3RvcnktY2FtcHVzIiwiZXhwIjo5OTk5OTk5OTk5fQ."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := auth.VerifyHS256(tc.token, []byte("secret"), now); !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("expected ErrInvalidToken for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestRefreshExpiredTokenRejected(t *testing.T) {
	ctx := context.Background()
	current := time.Date(2027, 2, 22, 12, 0, 0, 0, time.UTC)
	svc := setupAuthService(t, func() time.Time { return current })

	res, err := svc.Login(ctx, "ana.test@example.com", db.DemoPassword)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Advance clock past 14 days TTL
	current = current.Add(15 * 24 * time.Hour)
	if _, err := svc.Refresh(ctx, res.RefreshToken); !errors.Is(err, auth.ErrRefreshTokenInvalid) {
		t.Fatalf("expected ErrRefreshTokenInvalid after TTL, got %v", err)
	}
}

func TestGetCurrentUserProfile(t *testing.T) {
	ctx := context.Background()
	svc := setupAuthService(t, nil)

	u, err := svc.GetCurrentUser(ctx, "usr_student_sofia")
	if err != nil {
		t.Fatalf("GetCurrentUser: %v", err)
	}
	if u.FullName != "Sofía Núñez Álvarez" || u.Role != auth.RoleStudent || u.AvatarInitials != "SN" {
		t.Fatalf("unexpected user profile: %+v", u)
	}
	if _, err := svc.GetCurrentUser(ctx, "usr_nonexistent"); !errors.Is(err, auth.ErrUserNotFound) {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}
