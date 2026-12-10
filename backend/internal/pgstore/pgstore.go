// Package pgstore saves Accreta's sealed snapshots and wrapped deal keys in
// PostgreSQL, so state survives the loss of the application host and can sit
// on a managed, replicated database. The database only sees sealed data: each
// deal is encrypted under its own key before it leaves the process, and the
// keys are wrapped by the master key, which never reaches the database.
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const schema = `CREATE TABLE IF NOT EXISTS accreta_blob (
	name      text PRIMARY KEY,
	body      bytea NOT NULL,
	seq       bigint NOT NULL,
	saved_at  timestamptz NOT NULL
)`

type DB struct {
	pool *pgxpool.Pool
	host string
}

// Open connects with a URL such as postgres://user:pass@host:5432/accreta?sslmode=require
// and creates the table if it does not exist.
func Open(ctx context.Context, dsn string) (*DB, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: %w", err)
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres schema: %w", err)
	}
	host := "postgres"
	if u, err := url.Parse(dsn); err == nil && u.Host != "" {
		host = "postgres " + u.Host + u.Path // never the password
	}
	return &DB{pool: pool, host: host}, nil
}

func (db *DB) Close() { db.pool.Close() }

// Blob is one named row, used as a store.Backend.
func (db *DB) Blob(name string) *Blob { return &Blob{db: db, name: name} }

type Blob struct {
	db   *DB
	name string
}

func (b *Blob) Name() string { return b.db.host + " (" + b.name + ")" }

func (b *Blob) Load(ctx context.Context) ([]byte, error) {
	var body []byte
	err := b.db.pool.QueryRow(ctx, `SELECT body FROM accreta_blob WHERE name = $1`, b.name).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return body, err
}

func (b *Blob) Save(ctx context.Context, body []byte) error {
	_, err := b.db.pool.Exec(ctx, `INSERT INTO accreta_blob (name, body, seq, saved_at) VALUES ($1, $2, 1, $3)
		ON CONFLICT (name) DO UPDATE SET body = EXCLUDED.body, seq = accreta_blob.seq + 1, saved_at = EXCLUDED.saved_at`, b.name, body, time.Now().UTC())
	return err
}

// Info reports how many times the blob has been saved, when last, and its size.
func (b *Blob) Info(ctx context.Context) (seq int64, at time.Time, size int, err error) {
	err = b.db.pool.QueryRow(ctx, `SELECT seq, saved_at, length(body) FROM accreta_blob WHERE name = $1`, b.name).Scan(&seq, &at, &size)
	return
}
