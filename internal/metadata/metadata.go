// Package metadata caches catalog lookups per connection.
package metadata

import (
	"context"
	"strings"
	"sync"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
)

const (
	TTL     = 5 * time.Minute
	timeout = 30 * time.Second
)

type entry struct {
	val any
	at  time.Time
}

type Service struct {
	mgr   *connection.Manager
	mu    sync.Mutex
	cache map[string]entry
}

func New(m *connection.Manager) *Service { return &Service{mgr: m, cache: map[string]entry{}} }

// Listing keeps the previous items when a refresh fails, marked as stale.
type Listing[T any] struct {
	Items []T           `json:"items"`
	Stale bool          `json:"stale"`
	Error *domain.Error `json:"error"`
}

func key(parts ...string) string { return strings.Join(parts, "\x00") + "\x00" }

func load[T any](ctx context.Context, s *Service, profileID, k string, refresh bool, f func(context.Context, *connection.Conn) (T, error)) (v T, stale bool, err error) {
	s.mu.Lock()
	e, ok := s.cache[k]
	s.mu.Unlock()
	if ok && !refresh && time.Since(e.at) < TTL {
		return e.val.(T), false, nil
	}
	c, err := s.mgr.Get(profileID)
	if err != nil {
		return v, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	v, err = f(ctx, c)
	if err != nil {
		err = c.Adapter.MapError(err)
		if ok {
			return e.val.(T), true, err
		}
		return v, false, err
	}
	s.mu.Lock()
	s.cache[k] = entry{v, time.Now()}
	s.mu.Unlock()
	return v, false, nil
}

func listing[T any](v []T, stale bool, err error) (Listing[T], error) {
	if err != nil && !stale {
		return Listing[T]{Items: []T{}}, err
	}
	return Listing[T]{Items: v, Stale: stale, Error: domain.AsError(err)}, nil
}

func (s *Service) Databases(ctx context.Context, profileID string, refresh bool) (Listing[string], error) {
	return listing(load(ctx, s, profileID, key(profileID, "databases"), refresh, func(ctx context.Context, c *connection.Conn) ([]string, error) {
		return c.Adapter.Databases(ctx, c.DB)
	}))
}

func (s *Service) Schemas(ctx context.Context, profileID, db string, refresh bool) (Listing[string], error) {
	return listing(load(ctx, s, profileID, key(profileID, "db", db, "schemas"), refresh, func(ctx context.Context, c *connection.Conn) ([]string, error) {
		return c.Adapter.Schemas(ctx, c.DB, db)
	}))
}

func (s *Service) Objects(ctx context.Context, profileID, db, schema string, kind domain.ObjectKind, refresh bool) (Listing[domain.Object], error) {
	return listing(load(ctx, s, profileID, key(profileID, "db", db, "objects", schema, string(kind)), refresh, func(ctx context.Context, c *connection.Conn) ([]domain.Object, error) {
		return c.Adapter.Objects(ctx, c.DB, db, schema, kind)
	}))
}

// Structure never returns stale data: statements are built from it.
func (s *Service) Structure(ctx context.Context, profileID string, ref domain.ObjectRef, refresh bool) (*domain.Structure, error) {
	v, _, err := load(ctx, s, profileID, key(profileID, "db", ref.Database, "structure", ref.Schema, ref.Name), refresh, func(ctx context.Context, c *connection.Conn) (*domain.Structure, error) {
		st, err := c.Adapter.Structure(ctx, c.DB, ref)
		if err != nil {
			return nil, err
		}
		st.Key = append([]string{}, st.RowIdentity()...)
		for i := range st.Columns {
			st.Columns[i].Locked = st.Columns[i].Lock()
			st.Columns[i].Matchable = adapter.Matchable(c.Adapter, st.Columns[i])
		}
		return st, nil
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// Relations lists the foreign keys that start or end in a database.
func (s *Service) Relations(ctx context.Context, profileID, db string, refresh bool) (Listing[domain.Relation], error) {
	return listing(load(ctx, s, profileID, key(profileID, "db", db, "relations"), refresh, func(ctx context.Context, c *connection.Conn) ([]domain.Relation, error) {
		return c.Adapter.Relations(ctx, c.DB, db)
	}))
}

type Definition struct {
	DDL  string `json:"ddl"`
	Note string `json:"note"`
}

func (s *Service) Definition(ctx context.Context, profileID string, ref domain.ObjectRef) (Definition, error) {
	c, err := s.mgr.Get(profileID)
	if err != nil {
		return Definition{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ddl, note, err := c.Adapter.Definition(ctx, c.DB, ref)
	if err != nil {
		return Definition{}, c.Adapter.MapError(err)
	}
	return Definition{ddl, note}, nil
}

// Invalidate forgets everything cached for a profile.
func (s *Service) Invalidate(profileID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.cache {
		if strings.HasPrefix(k, key(profileID)) {
			delete(s.cache, k)
		}
	}
}
