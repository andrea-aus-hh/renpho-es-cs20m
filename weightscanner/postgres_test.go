package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRequireVerifiedTLS(t *testing.T) {
	cases := map[string]bool{
		"postgres://app:pw@db.example.com:5432/appdb?sslmode=verify-full": true,
		"postgres://app:pw@db.example.com:5432/appdb?sslmode=verify-ca":   false,
		"postgres://app:pw@db.example.com:5432/appdb?sslmode=require":     false,
		"postgres://app:pw@db.example.com:5432/appdb?sslmode=prefer":      false,
		"postgres://app:pw@db.example.com:5432/appdb?sslmode=disable":     false,
		"postgres://app:pw@db.example.com:5432/appdb":                     false,
	}
	for url, wantOK := range cases {
		cfg, err := pgconn.ParseConfig(url)
		if err != nil {
			t.Fatalf("parsing %s: %v", url, err)
		}
		err = requireVerifiedTLS(*cfg)
		if (err == nil) != wantOK {
			t.Errorf("%s: got error %v, want ok=%t", url, err, wantOK)
		}
	}
}

func TestDescribeInsertErrorForDuplicateTimestamp(t *testing.T) {
	measuredAt := time.Date(2026, 12, 3, 6, 30, 0, 0, time.UTC)
	err := describeInsertError(&pgconn.PgError{Code: "23505"}, measuredAt)
	want := "a weight measured at 03/12/2026 07:30:00 CET is already stored"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}

	other := describeInsertError(errors.New("connection refused"), measuredAt)
	if !strings.Contains(other.Error(), "connection refused") {
		t.Errorf("other errors should be kept, got %q", other.Error())
	}
}

func TestDescribeParseErrorKeepsCauseButNotPassword(t *testing.T) {
	_, err := NewPostgresListener("postgres://app:s3cret@db.example.com:5432/appdb?sslmode=verify-full&sslrootcert=/does/not/exist.crt", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "/does/not/exist.crt") {
		t.Errorf("error should name the missing file, got %q", err.Error())
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error leaks the password: %q", err.Error())
	}
}
