package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	DefaultAccessTTL  = time.Hour
	DefaultRefreshTTL = 14 * 24 * time.Hour
	DevJWTSecret      = "dev-only-factory-campus-jwt-secret-2027"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrValidation         = errors.New("validation error")
)

// ValidationError carries a Spanish user-facing validation message.
type ValidationError struct {
	Message string
	Details map[string]any
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrValidation }

// Config holds auth service settings.
type Config struct {
	JWTSecret  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	BcryptCost int
	Now        func() time.Time
}

// AuthResult represents the tokens and profile returned after login/register/refresh.
type AuthResult struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	User         User   `json:"user"`
}

// Service implements authentication, token rotation, and RBAC checks.
type Service struct {
	store      *Store
	jwtSecret  []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	bcryptCost int
	now        func() time.Time
}

// NewService creates a new auth Service.
func NewService(store *Store, cfg Config) *Service {
	secret := cfg.JWTSecret
	if strings.TrimSpace(secret) == "" {
		secret = DevJWTSecret
	}
	accessTTL := cfg.AccessTTL
	if accessTTL <= 0 {
		accessTTL = DefaultAccessTTL
	}
	refreshTTL := cfg.RefreshTTL
	if refreshTTL <= 0 {
		refreshTTL = DefaultRefreshTTL
	}
	cost := cfg.BcryptCost
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:      store,
		jwtSecret:  []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		bcryptCost: cost,
		now:        nowFn,
	}
}

// Register creates a student account and issues an initial token pair.
func (s *Service) Register(ctx context.Context, email, password, fullName string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	fullName = strings.TrimSpace(fullName)

	if !isValidEmail(email) {
		return nil, &ValidationError{Message: "El campo email es obligatorio y debe tener formato válido."}
	}
	if len(password) < 8 || len(password) > 128 {
		return nil, &ValidationError{Message: "La contraseña debe tener entre 8 y 128 caracteres."}
	}
	nameLen := utf8.RuneCountInString(fullName)
	if nameLen < 2 || nameLen > 120 {
		return nil, &ValidationError{Message: "El nombre completo debe tener entre 2 y 120 caracteres."}
	}

	hash, err := HashPassword(password, s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	now := s.now().UTC().Truncate(time.Second)
	u := &User{
		ID:             "usr_" + randomHex(8),
		Email:          email,
		PasswordHash:   hash,
		FullName:       fullName,
		Role:           RoleStudent,
		AvatarInitials: ComputeInitials(fullName),
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, err
	}

	return s.issueTokenPair(ctx, u, now)
}

// Login validates credentials and returns a fresh token pair.
func (s *Service) Login(ctx context.Context, email, password string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, &ValidationError{Message: "Debes indicar email y contraseña."}
	}

	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if !u.IsActive {
		return nil, ErrInvalidCredentials
	}
	if err := VerifyPassword(u.PasswordHash, password); err != nil {
		return nil, ErrInvalidCredentials
	}

	return s.issueTokenPair(ctx, u, s.now().UTC().Truncate(time.Second))
}

// Refresh rotates a refresh token and returns a new access + refresh token pair.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*AuthResult, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if len(refreshToken) < 16 {
		return nil, &ValidationError{Message: "El refresh_token no es válido."}
	}

	now := s.now().UTC().Truncate(time.Second)
	newRaw := generateRefreshToken()
	newHash := hashToken(newRaw)
	newID := "rtk_" + randomHex(8)

	u, err := s.store.RotateRefreshToken(ctx, hashToken(refreshToken), newID, newHash, now.Add(s.refreshTTL), now)
	if err != nil {
		return nil, err
	}

	accessToken, err := s.signAccessToken(u, now)
	if err != nil {
		return nil, err
	}

	return &AuthResult{
		AccessToken:  accessToken,
		RefreshToken: newRaw,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.accessTTL.Seconds()),
		User:         *u,
	}, nil
}

// Logout revokes the supplied refresh token for the authenticated user.
func (s *Service) Logout(ctx context.Context, userID, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if len(refreshToken) < 16 {
		return &ValidationError{Message: "El refresh_token es obligatorio."}
	}
	return s.store.RevokeRefreshToken(ctx, userID, hashToken(refreshToken), s.now().UTC().Truncate(time.Second))
}

// GetCurrentUser returns the profile for an authenticated user ID.
func (s *Service) GetCurrentUser(ctx context.Context, userID string) (*User, error) {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !u.IsActive {
		return nil, ErrInvalidToken
	}
	return u, nil
}

// ParseAccessToken validates a Bearer JWT and returns its claims.
func (s *Service) ParseAccessToken(tokenStr string) (Claims, error) {
	return VerifyHS256(tokenStr, s.jwtSecret, s.now().UTC())
}

// HasRole checks whether role is included in allowed roles.
func HasRole(role string, allowed ...string) bool {
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	return false
}

// IsStaff reports whether role is instructor or admin.
func IsStaff(role string) bool {
	return role == RoleInstructor || role == RoleAdmin
}

func (s *Service) issueTokenPair(ctx context.Context, u *User, now time.Time) (*AuthResult, error) {
	accessToken, err := s.signAccessToken(u, now)
	if err != nil {
		return nil, err
	}
	rawRefresh := generateRefreshToken()
	tokenID := "rtk_" + randomHex(8)
	if err := s.store.InsertRefreshToken(ctx, tokenID, u.ID, hashToken(rawRefresh), now.Add(s.refreshTTL), now); err != nil {
		return nil, err
	}
	return &AuthResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.accessTTL.Seconds()),
		User:         *u,
	}, nil
}

func (s *Service) signAccessToken(u *User, now time.Time) (string, error) {
	return SignHS256(Claims{
		Sub:   u.ID,
		Email: u.Email,
		Role:  u.Role,
		Iat:   now.Unix(),
		Exp:   now.Add(s.accessTTL).Unix(),
		Iss:   TokenIssuer,
	}, s.jwtSecret)
}

func generateRefreshToken() string {
	return "rt_" + randomHex(32)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	return len(parts) == 2 && parts[0] != "" && strings.Contains(parts[1], ".")
}
