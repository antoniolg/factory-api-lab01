package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/devexpert-io/factory-api/internal/auth"
	"github.com/devexpert-io/factory-api/internal/billing"
	"github.com/devexpert-io/factory-api/internal/catalog"
	"github.com/devexpert-io/factory-api/internal/db"
	httpapi "github.com/devexpert-io/factory-api/internal/http"
	"github.com/devexpert-io/factory-api/internal/learning"
	"github.com/devexpert-io/factory-api/internal/notifications"
	"github.com/devexpert-io/factory-api/internal/observability"
	"github.com/devexpert-io/factory-api/internal/support"
)

// RunServer bootstraps SQLite, runs migrations, optionally seeds demo data,
// and serves the HTTP API with graceful shutdown on SIGINT/SIGTERM.
func RunServer(args []string) error {
	defaultSeed := envBool("SEED_DEMO", true)
	defaultPort := envString("PORT", "8080")
	defaultDB := envString("DATABASE_PATH", "./data/factory_campus.db")
	defaultLogFile := strings.TrimSpace(os.Getenv("LOG_FILE"))

	fs := flag.NewFlagSet("factory-api", flag.ContinueOnError)
	port := fs.String("port", defaultPort, "HTTP listen port")
	dbPath := fs.String("db", defaultDB, "SQLite database path")
	seedDemo := fs.Bool("seed", defaultSeed, "Seed deterministic demo dataset on startup")
	logFile := fs.String("log-file", defaultLogFile, "Optional JSONL log output file path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	logger, err := observability.NewLogger(observability.NewRunID(time.Now().UTC()), os.Stdout, *logFile)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer func() { _ = logger.Close() }()

	env := strings.ToLower(strings.TrimSpace(os.Getenv("ENV")))
	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		if env == "production" {
			return errors.New("JWT_SECRET must be set when ENV=production")
		}
		jwtSecret = auth.DevJWTSecret
		logger.LogEvent("warn", "/startup", "JWT_SECRET not set; using development-only fallback secret")
	}

	conn, err := db.Open(*dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	if *seedDemo {
		if err := db.Seed(ctx, conn, db.SeedOptions{}); err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
	}

	outboxStore := notifications.NewOutboxStore(conn)
	authSvc := auth.NewService(auth.NewStore(conn), auth.Config{JWTSecret: jwtSecret})
	catalogSvc := catalog.NewService(catalog.NewStore(conn))
	learningSvc := learning.NewService(learning.NewStore(conn))
	billingSvc := billing.NewService(billing.NewStore(conn, outboxStore), billing.NewSimulatedGateway(), nil)
	supportSvc := support.NewService(support.NewStore(conn, outboxStore))

	corsOrigins := parseCSV(os.Getenv("CORS_ORIGINS"))
	apiServer := httpapi.NewServer(httpapi.Dependencies{
		DB:          conn,
		Auth:        authSvc,
		Catalog:     catalogSvc,
		Learning:    learningSvc,
		Billing:     billingSvc,
		Support:     supportSvc,
		Outbox:      outboxStore,
		Logger:      logger,
		CORSOrigins: corsOrigins,
	})

	addr := ":" + strings.TrimPrefix(strings.TrimSpace(*port), ":")
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           apiServer,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.LogEvent("info", "/startup", fmt.Sprintf("listening on %s (db=%s, seed=%t)", addr, *dbPath, *seedDemo))
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		return err
	case <-sigCtx.Done():
		logger.LogEvent("info", "/shutdown", "shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

func envString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return b
}

func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
