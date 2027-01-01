package main

import (
	"database/sql"
	"log/slog"
	"os"

	"github.com/Jagerente/gocfg"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"warden/services/hyperliquid-twap/internal/database/migrations"
)

type config struct {
	DatabaseURL string `env:"DATABASE_URL"`
}

func main() {
	var cfg config
	if err := gocfg.NewDefault().Unmarshal(&cfg); err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		slog.Error("open db", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		slog.Error("set dialect", "error", err)
		os.Exit(1)
	}
	if err := goose.Up(db, "."); err != nil {
		slog.Error("goose up", "error", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}
