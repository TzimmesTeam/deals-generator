package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/TzimmesTeam/deals-generator/internal/app"
)

func main() {
	opts := app.Options{}
	flag.StringVar(&opts.Configs, "config", os.Getenv("CONFIG_PATH"),
		"portfolio configs separated by commas; one config = one portfolio (env CONFIG_PATH)")
	flag.StringVar(&opts.S3Config, "s3-config", os.Getenv("S3_CONFIG_PATH"),
		"S3 connection config; S3_* env vars override it (env S3_CONFIG_PATH)")
	flag.StringVar(&opts.Out, "out", app.OutS3, "where to put portfolios: s3 or local")
	flag.StringVar(&opts.LocalDir, "local-dir", "out", "root directory for -out local")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, opts, log); err != nil {
		log.Error("generator failed", "error", err)
		stop()
		os.Exit(1) //nolint:gocritic // stop уже вызван явно.
	}
}
