package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/port"
)

type healthRepository struct {
	pool *pgxpool.Pool
}

// NewHealthRepository は pgxpool を用いた HealthChecker の実装を返す．
func NewHealthRepository(pool *pgxpool.Pool) port.HealthChecker {
	return &healthRepository{pool: pool}
}

func (r *healthRepository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}
