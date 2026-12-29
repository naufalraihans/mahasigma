package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"

	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/usecase"
	"mahasigma/backend/migrations"
)

func runCommand(cfg config.Config, args []string) error {
	if len(args) == 0 {
		return commandUsageError()
	}

	switch args[0] {
	case "migrate":
		if len(args) != 2 || (args[1] != "up" && args[1] != "down" && args[1] != "status") {
			return commandUsageError()
		}
		return runMigrateCommand(cfg, args[1])
	case "seed-admin":
		if len(args) != 1 {
			return commandUsageError()
		}
		return runSeedAdminCommand(cfg)
	case "seed-content":
		if len(args) != 1 {
			return commandUsageError()
		}
		return runSeedContentCommand(cfg)
	default:
		return commandUsageError()
	}
}

func commandUsageError() error {
	return errors.New("usage: mahasigma-api migrate up|down|status | seed-admin | seed-content")
}

func validateLocalDatabase(cfg config.Config) error {
	if err := validateLocalDatabaseHost(cfg.PoolConfig.ConnConfig.Host); err != nil {
		return err
	}
	for _, fallback := range cfg.PoolConfig.ConnConfig.Fallbacks {
		if err := validateLocalDatabaseHost(fallback.Host); err != nil {
			return err
		}
	}
	return nil
}

func runMigrateCommand(cfg config.Config, operation string) error {
	if err := validateLocalDatabase(cfg); err != nil {
		return err
	}

	slog.Info("running local database migration",
		"operation", operation,
		"host", cfg.PoolConfig.ConnConfig.Host,
		"port", cfg.PoolConfig.ConnConfig.Port,
		"database", cfg.PoolConfig.ConnConfig.Database,
	)

	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()

	return migrations.Run(context.Background(), pool, operation)
}

func runSeedAdminCommand(cfg config.Config) error {
	if err := validateLocalDatabase(cfg); err != nil {
		return err
	}
	password, err := readSeedAdminPassword(os.Stdin)
	if err != nil {
		return err
	}

	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()

	_, err = usecase.NewSeedAdmin(repository.NewAdminSeed(pool)).Seed(context.Background(), os.Getenv("SEED_ADMIN_EMAIL"), password)
	if err != nil {
		return err
	}
	slog.Info("local seed admin completed")
	return nil
}

func runSeedContentCommand(cfg config.Config) error {
	if err := validateLocalDatabase(cfg); err != nil {
		return err
	}

	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()

	result, err := usecase.NewSeedContent(repository.NewContentSeed(pool)).Seed(context.Background())
	if err != nil {
		return err
	}
	slog.Info("local seed content completed",
		"total_inserted", result.TotalInserted,
		"total_skipped", result.TotalSkipped,
		"summary", result,
	)
	return nil
}

func readSeedAdminPassword(reader io.Reader) (string, error) {
	password, err := io.ReadAll(io.LimitReader(reader, 74))
	if err != nil {
		return "", errors.New("read seed admin password from stdin")
	}
	if len(password) > 73 {
		return "", errors.New("seed admin password must be nonempty and at most 72 bytes")
	}
	if len(password) > 0 && password[len(password)-1] == '\n' {
		password = password[:len(password)-1]
		if len(password) > 0 && password[len(password)-1] == '\r' {
			password = password[:len(password)-1]
		}
	}
	if len(password) == 0 || len(password) > 72 {
		return "", errors.New("seed admin password must be nonempty and at most 72 bytes")
	}
	return string(password), nil
}

func validateLocalDatabaseHost(host string) error {
	host = strings.TrimSuffix(host, ".")
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return errors.New("database commands are restricted to a local PostgreSQL host")
}

func redactConnectionString(message, connectionString string) string {
	if connectionString == "" {
		return message
	}
	return strings.ReplaceAll(message, connectionString, "[redacted database connection]")
}
