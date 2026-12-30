// Package store keeps the stations in PostgreSQL with PostGIS: the snapshots
// that were loaded, the sites, and how each site changed from one snapshot to
// the next; and the cells of OFCOM's antenna database, file by file.
// docs/architecture.md describes the model.
//
// Queries are written in queries.sql and turned into the typed code of the
// query package. The schema is the migrations directory.
package store

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is a connection to the database.
type Store struct {
	pool *pgxpool.Pool
	// The counts by territory last computed, which only the one that filled
	// counting may use.
	counting    chan struct{}
	territories TerritoryCounts
}

// Open connects to the database at databaseURL, a PostgreSQL connection
// string, and checks that it answers.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("reading the database address: %w", err)
	}
	return open(ctx, config)
}

// OpenReadOnly is Open for a program that only reads, such as the API. The
// server refuses every write on its connections, whatever the role may do,
// and stops any statement that runs longer than statementTimeout.
func OpenReadOnly(ctx context.Context, databaseURL string, statementTimeout time.Duration) (*Store, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("reading the database address: %w", err)
	}
	params := config.ConnConfig.RuntimeParams
	params["default_transaction_read_only"] = "on"
	params["statement_timeout"] = strconv.FormatInt(statementTimeout.Milliseconds(), 10)
	return open(ctx, config)
}

func open(ctx context.Context, config *pgxpool.Config) (*Store, error) {
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("reading the database address: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connecting to the database: %w", err)
	}
	return &Store{pool: pool, counting: make(chan struct{}, 1)}, nil
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Close releases the connections.
func (s *Store) Close() {
	s.pool.Close()
}
