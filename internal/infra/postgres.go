package infra

import (
	"context"
	"fmt"

	"github.com/Geekzix/auth-service/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context, cfg config.DbConfig) (*pgxpool.Pool, error) {
	dbcfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, err
	}

	dbcfg.MaxConns = cfg.MaxConn
	dbcfg.MinConns = cfg.MinConn

	dbcfg.MaxConnLifetime = cfg.MaxConnLifeTime
	dbcfg.MaxConnLifetimeJitter = cfg.MaxConnLifeTimeJitter
	dbcfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	dbcfg.HealthCheckPeriod = cfg.HealthCheckPeriod
	dbcfg.ConnConfig.ConnectTimeout = cfg.ConnTimeOut

	pgxpool, err := pgxpool.NewWithConfig(ctx, dbcfg)
	if err != nil {
		return nil, fmt.Errorf("create db pool: %w", err)
	}

	// Verify the database is actually reachable before returning the pool
	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnTimeOut)
	defer cancel()
	if err := pgxpool.Ping(pingCtx); err != nil {
		pgxpool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return pgxpool, nil
}
