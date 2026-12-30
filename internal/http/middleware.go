package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/observability"
)

type ctxKey string

const (
	ctxKeyActor   ctxKey = "actor"
	ctxKeyLogMeta ctxKey = "log_meta"
)

// Actor represents the authenticated caller extracted from a Bearer JWT.
type Actor struct {
	UserID string
	Email  string
	Role   string
}

type logMeta struct {
	actorID string
	errMsg  string
}

func actorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(ctxKeyActor).(Actor)
	return a, ok
}

func logMetaFromContext(ctx context.Context) *logMeta {
	m, _ := ctx.Value(ctxKeyLogMeta).(*logMeta)
	return m
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if sr.status == 0 {
		sr.status = http.StatusOK
	}
	return sr.ResponseWriter.Write(b)
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(s.corsOrigins))
	allowAll := false
	for _, o := range s.corsOrigins {
		o = strings.TrimSpace(o)
		if o == "*" {
			allowAll = true
		} else if o != "" {
			allowed[o] = struct{}{}
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			_, ok := allowed[origin]
			if allowAll || ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id, Idempotency-Key")
				w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id, Content-Disposition")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withObservability(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if reqID == "" {
			reqID = observability.NewRequestID()
		}
		w.Header().Set("X-Request-Id", reqID)

		meta := &logMeta{actorID: "anonymous"}
		ctx := context.WithValue(r.Context(), ctxKeyLogMeta, meta)
		r = r.WithContext(ctx)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if recPanic := recover(); recPanic != nil {
				meta.errMsg = fmt.Sprintf("panic: %v", recPanic)
				writeError(rec, r, http.StatusInternalServerError, "internal_error", "Error interno del servidor.", nil)
			}

			route := normalizeRoute(mux, r)
			if s.logger != nil {
				s.logger.Log(observability.Entry{
					SchemaVersion: observability.SchemaVersion,
					Timestamp:     time.Now().UTC().Format("2006-01-02T15:04:05.000000Z"),
					Level:         observability.LevelForStatus(rec.status),
					RequestID:     reqID,
					RunID:         s.logger.RunID(),
					Method:        r.Method,
					Route:         route,
					Status:        rec.status,
					LatencyMs:     time.Since(start).Milliseconds(),
					ActorID:       meta.actorID,
					Error:         meta.errMsg,
				})
			}
		}()

		mux.ServeHTTP(rec, r)
	})
}

func normalizeRoute(mux *http.ServeMux, r *http.Request) string {
	pattern := r.Pattern
	if pattern == "" {
		_, pattern = mux.Handler(r)
	}
	if pattern == "" || pattern == "/" {
		return r.URL.Path
	}
	if idx := strings.IndexByte(pattern, ' '); idx >= 0 && idx+1 < len(pattern) {
		return pattern[idx+1:]
	}
	return pattern
}

func (s *Server) optionalAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token, ok := extractBearerToken(r); ok {
			if claims, err := s.auth.ParseAccessToken(token); err == nil {
				actor := Actor{UserID: claims.Sub, Email: claims.Email, Role: claims.Role}
				if meta := logMetaFromContext(r.Context()); meta != nil {
					meta.actorID = actor.UserID
				}
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyActor, actor))
			}
		}
		next(w, r)
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := extractBearerToken(r)
		if !ok {
			writeError(w, r, http.StatusUnauthorized, "unauthorized", "Credenciales inválidas o sesión expirada.", nil)
			return
		}
		claims, err := s.auth.ParseAccessToken(token)
		if err != nil {
			writeError(w, r, http.StatusUnauthorized, "unauthorized", "Credenciales inválidas o sesión expirada.", nil)
			return
		}
		actor := Actor{UserID: claims.Sub, Email: claims.Email, Role: claims.Role}
		if meta := logMetaFromContext(r.Context()); meta != nil {
			meta.actorID = actor.UserID
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyActor, actor))
		next(w, r)
	}
}

func (s *Server) requireRoles(roles []string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		actor, _ := actorFromContext(r.Context())
		if !auth.HasRole(actor.Role, roles...) {
			writeError(w, r, http.StatusForbidden, "forbidden", "No tienes permisos para realizar esta acción.", nil)
			return
		}
		next(w, r)
	})
}

func extractBearerToken(r *http.Request) (string, bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(hdr) < 8 || !strings.EqualFold(hdr[:7], "Bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(hdr[7:])
	return tok, tok != ""
}
