package neon

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Client wraps a Neon Postgres connection pool.
type Client struct {
	pool *pgxpool.Pool
}

// New connects to Neon using the given URL. If url is empty, it returns nil
// without error so the app can run in local-only mode.
func New(url string) (*Client, error) {
	if url == "" {
		return nil, nil
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := ensureSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Client{pool: pool}, nil
}

func ensureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS yolo;
		CREATE TABLE IF NOT EXISTS yolo.photos (
			id        TEXT        NOT NULL,
			tanggal   TIMESTAMPTZ NOT NULL,
			gps       TEXT,
			mode      TEXT,
			tag       TEXT,
			photo     BYTEA,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`)
	_, _ = pool.Exec(ctx, `ALTER TABLE yolo.photos ADD COLUMN IF NOT EXISTS tag TEXT`)
	_, _ = pool.Exec(ctx, `UPDATE yolo.photos SET tag = 'photo' WHERE tag IS NULL`)
	return err
}

// InsertPhoto stores one captured photo and its metadata in Neon.
func (c *Client) InsertPhoto(ctx context.Context, id string, tanggal time.Time, gps, mode, tag string, photo []byte) error {
	if c == nil || c.pool == nil {
		return nil
	}
	if tanggal.IsZero() {
		tanggal = time.Now().UTC()
	}
	if tag == "" {
		tag = "photo"
	}
	_, err := c.pool.Exec(ctx,
		`INSERT INTO yolo.photos (id, tanggal, gps, mode, tag, photo) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, tanggal, gps, mode, tag, photo,
	)
	return err
}

// Close releases the connection pool.
func (c *Client) Close() {
	if c != nil && c.pool != nil {
		c.pool.Close()
	}
}