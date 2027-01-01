package main

import (
	"context"
	"os"
	"os/signal"

	"calil-cli/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	code := cli.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv)
	if ctx.Err() != nil && code != 0 {
		code = 130
	}
	os.Exit(code)
}
