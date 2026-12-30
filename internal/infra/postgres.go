package infra

import (
	"context"

	"github.com/Geekzix/auth-service/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Connect(ctx context.Context, cfg config.DbConfig) (any, error) {
	dbcfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, err
	}

	dbcfg.MaxConns = cfg.MaxIdleConn
	return nil, nil
}
