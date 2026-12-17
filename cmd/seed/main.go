package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/devexpert-io/factory-api/internal/db"
)

func main() {
	defaultDB := strings.TrimSpace(os.Getenv("DATABASE_PATH"))
	if defaultDB == "" {
		defaultDB = "./data/factory_campus.db"
	}

	dbPath := flag.String("db", defaultDB, "SQLite database path")
	flag.Parse()

	conn, err := db.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open db: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = conn.Close() }()

	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		fmt.Fprintf(os.Stderr, "migrate db: %v\n", err)
		os.Exit(1)
	}
	if err := db.Seed(ctx, conn, db.SeedOptions{}); err != nil {
		fmt.Fprintf(os.Stderr, "seed db: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Factory Campus seed completed idempotently on %s\n", *dbPath)
}
