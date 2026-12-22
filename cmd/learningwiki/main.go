package main

import (
	"context"
	"learningwiki/internal/cli"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr) != nil {
		os.Exit(1)
	}
}
