package httpapi

import (
	"errors"
	"net/http"

	"github.com/devexpert-io/factory-api/internal/auth"
)

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	res, err := s.auth.Register(r.Context(), req.Email, req.Password, req.FullName)
	if err != nil {
		s.writeAuthError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	res, err := s.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		s.writeAuthError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	res, err := s.auth.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		s.writeAuthError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	var req logoutRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", "Cuerpo JSON no válido.", nil)
		return
	}
	if err := s.auth.Logout(r.Context(), actor.UserID, req.RefreshToken); err != nil {
		s.writeAuthError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromContext(r.Context())
	u, err := s.auth.GetCurrentUser(r.Context(), actor.UserID)
	if err != nil {
		s.writeAuthError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *auth.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(w, r, http.StatusBadRequest, "validation_error", valErr.Message, valErr.Details)
	case errors.Is(err, auth.ErrEmailAlreadyExists):
		writeError(w, r, http.StatusConflict, "email_already_exists", "Ya existe una cuenta registrada con ese correo electrónico.", nil)
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "Credenciales inválidas o sesión expirada.", nil)
	case errors.Is(err, auth.ErrRefreshTokenInvalid), errors.Is(err, auth.ErrInvalidToken), errors.Is(err, auth.ErrUserNotFound):
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "Credenciales inválidas o sesión expirada.", nil)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
	}
}
