package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"emperror.dev/errors"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	zerolog.TimeFieldFormat = time.RFC3339Nano
	l := log.Output(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339})

	cfg, err := loadConfig()
	if err != nil {
		l.Fatal().Err(err).Msg("load config fail")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	l = l.With().
		Str("tesla_vin", cfg.TeslaVIN).
		Logger()
	ctx = l.WithContext(ctx)

	if err := run(ctx, cfg); err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			l.Error().Err(err).Msg("controller canceled")
		default:
			l.Error().Err(err).Msg("controller failed")
			os.Exit(1)
		}
	}
}
