package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresListener stores every final weight in the weight table.
type PostgresListener struct {
	pool *pgxpool.Pool
}

func NewPostgresListener(databaseURL string, tunnel *sshTunnel) (*PostgresListener, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid connection string")
	}
	if err := requireVerifiedTLS(cfg.ConnConfig.Config); err != nil {
		return nil, err
	}
	cfg.ConnConfig.DialFunc = tunnel.DialContext
	cfg.ConnConfig.LookupFunc = func(_ context.Context, host string) ([]string, error) {
		return []string{host}, nil
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	return &PostgresListener{pool: pool}, nil
}

// requireVerifiedTLS only accepts sslmode=verify-full with a single host.
func requireVerifiedTLS(cfg pgconn.Config) error {
	if cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify || len(cfg.Fallbacks) > 0 {
		return errors.New("DATABASE_URL must use sslmode=verify-full and a single host")
	}
	return nil
}

func (p *PostgresListener) Handle(event WeightEvent) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := p.pool.Exec(ctx,
		"INSERT INTO weight (measured_at, weight_kg) VALUES ($1, $2)",
		event.At.UTC(), fmt.Sprintf("%.2f", event.Weight))
	if err != nil {
		return describeInsertError(err, event.At)
	}
	log.Printf("Stored %.2f Kg measured at %s", event.Weight, formatForDisplay(event.At))
	return nil
}

func describeInsertError(err error, measuredAt time.Time) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return fmt.Errorf("a weight measured at %s is already stored", formatForDisplay(measuredAt))
	}
	return err
}

func formatForDisplay(t time.Time) string {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		berlin = time.UTC
	}
	return t.In(berlin).Format("02/01/2006 15:04:05 MST")
}
