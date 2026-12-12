// Package store reads the published content the CMS writes. It only ever runs
// SELECTs, and keeps each payload in memory for a few seconds so a busy site
// does not become a busy database.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
	ttl  time.Duration

	mu    sync.Mutex
	cache map[string]entry
}

type entry struct {
	body    json.RawMessage // nil means "known to be missing"
	expires time.Time
}

func New(ctx context.Context, url string, ttl time.Duration) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 8
	// Read-only whatever the role can do.
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool, ttl: ttl, cache: map[string]entry{}}, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Page returns one published page's payload, or ErrNotFound.
func (s *Store) Page(ctx context.Context, slug string) (json.RawMessage, error) {
	return s.get(ctx, "page:"+slug, `SELECT cms.public_page_payload($1)::text`, slug)
}

// Site returns the site-wide settings, menus and footer.
func (s *Store) Site(ctx context.Context) (json.RawMessage, error) {
	return s.get(ctx, "site", `SELECT cms.public_site_payload()::text`)
}

func (s *Store) get(ctx context.Context, key, sql string, args ...any) (json.RawMessage, error) {
	s.mu.Lock()
	if e, ok := s.cache[key]; ok && time.Now().Before(e.expires) {
		s.mu.Unlock()
		if e.body == nil {
			return nil, ErrNotFound
		}
		return e.body, nil
	}
	s.mu.Unlock()

	var text *string
	if err := s.pool.QueryRow(ctx, sql, args...).Scan(&text); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var body json.RawMessage
	if text != nil {
		body = json.RawMessage(*text)
	}

	s.mu.Lock()
	if len(s.cache) > 500 { // slugs come from callers; do not let them grow the map forever
		s.cache = map[string]entry{}
	}
	s.cache[key] = entry{body: body, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()

	if body == nil {
		return nil, ErrNotFound
	}
	return body, nil
}
