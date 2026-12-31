package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net/url"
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
		return nil, describeParseError(err)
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

// describeParseError keeps the cause (e.g. a missing sslrootcert file) but drops the
// connection string itself, which pgx only redacts on a best-effort basis.
func describeParseError(err error) error {
	var cause error
	var parseErr *pgconn.ParseConfigError
	if errors.As(err, &parseErr) {
		cause = parseErr.Unwrap()
	}
	var urlErr *url.Error
	if errors.As(cause, &urlErr) {
		cause = urlErr.Err
	}
	if cause == nil {
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	return fmt.Errorf("DATABASE_URL is not a valid connection string: %w", cause)
}

// requireVerifiedTLS only accepts sslmode=verify-full with a single host.
func requireVerifiedTLS(cfg pgconn.Config) error {
	if cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify || len(cfg.Fallbacks) > 0 {
		return errors.New("DATABASE_URL must use sslmode=verify-full and a single host")
	}
	return nil
}

// CheckConnection connects once and logs which TLS version and key exchange were used.
func (p *PostgresListener) CheckConnection(ctx context.Context) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if err := conn.Ping(ctx); err != nil {
		return err
	}
	if tlsConn, ok := conn.Conn().PgConn().Conn().(*tls.Conn); ok {
		state := tlsConn.ConnectionState()
		log.Printf("Connected to Postgres over %s, key exchange %s", tls.VersionName(state.Version), state.CurveID)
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
	return t.In(displayLocation()).Format("02/01/2006 15:04:05 MST")
}

// displayLocation is Europe/Berlin, or UTC if the system has no time-zone data.
func displayLocation() *time.Location {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return berlin
}
