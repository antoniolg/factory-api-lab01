package main

import (
	"fmt"
	"os"

	"github.com/devexpert-io/factory-api/internal/app"
)

func main() {
	if err := app.RunServer(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "factory-api server error: %v\n", err)
		os.Exit(1)
	}
}
