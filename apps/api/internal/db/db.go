package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
)

type Store struct {
	Pool    *pgxpool.Pool
	Queries *dbsqlc.Queries
}

func New(ctx context.Context, cfg config.Config) (*Store, error) {
	pool, err := pgxpool.New(ctx, cfg.PostgresURL)
	if err != nil {
		return nil, err
	}
	return &Store{
		Pool:    pool,
		Queries: dbsqlc.New(pool),
	}, nil
}

func (s *Store) Close() {
	if s != nil && s.Pool != nil {
		s.Pool.Close()
	}
}
