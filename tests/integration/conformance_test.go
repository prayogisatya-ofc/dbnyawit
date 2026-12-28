package integration

import (
	"context"
	"database/sql"
	"testing"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/adapter/registry"
	"dbnyawit/internal/conformance"
	"dbnyawit/internal/domain"
)

func open(t testing.TB, p domain.Profile) (adapter.Adapter, *sql.DB) {
	t.Helper()
	a, err := registry.For(p.Engine)
	if err != nil {
		t.Fatal(err)
	}
	db, err := a.Open(p, Password, adapter.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return a, db
}

// ensureDB creates the scratch database through the server's default one.
func ensureDB(t testing.TB, s Server) {
	t.Helper()
	p := s.Profile
	p.Database = ""
	_, db := open(t, p)
	q := "CREATE DATABASE IF NOT EXISTS dbn_test"
	if p.Engine == domain.SQLServer {
		q = "IF DB_ID('dbn_test') IS NULL CREATE DATABASE dbn_test"
	}
	if _, err := db.ExecContext(context.Background(), q); err != nil {
		t.Fatal(err)
	}
}

func TestConformance(t *testing.T) {
	Need(t)
	for _, s := range Servers() {
		t.Run(s.Key, func(t *testing.T) {
			t.Parallel()
			ensureDB(t, s)
			info, res := conformance.Run(context.Background(), s.Profile, Password)
			t.Logf("%s %s encrypted=%v", info.Product, info.Version, info.Encrypted)
			if info.Engine != s.Profile.Engine {
				t.Errorf("detected engine %s", info.Engine)
			}
			if info.Encrypted != (s.Profile.TLSMode != domain.TLSDisabled) {
				t.Errorf("encrypted=%v with mode %s", info.Encrypted, s.Profile.TLSMode)
			}
			for _, r := range res {
				if r.Err != nil {
					t.Errorf("%s: %v", r.Name, r.Err)
				} else {
					t.Logf("ok %-44s %4d ms %s", r.Name, r.Elapsed.Milliseconds(), r.Detail)
				}
			}
		})
	}
}

// A bad certificate must fail; nothing may fall back to a weaker mode.
func TestTLS(t *testing.T) {
	Need(t)
	ping := func(p domain.Profile) *domain.Error {
		a, db := open(t, p)
		if err := db.PingContext(context.Background()); err != nil {
			return a.MapError(err)
		}
		return nil
	}
	for _, s := range Servers() {
		p := s.Profile
		p.Database = ""
		t.Run(s.Key, func(t *testing.T) {
			t.Parallel()
			want := func(name string, code domain.Code, change func(*domain.Profile)) {
				q := p
				change(&q)
				err := ping(q)
				got := domain.Code("ok")
				if err != nil {
					got = err.Code
				}
				if got != code {
					t.Errorf("%s: got %s (%v), want %s", name, got, err, code)
				} else if err != nil {
					t.Logf("%s: %s", name, err.Message)
				}
			}
			want("verify without the CA", domain.CodeTLS, func(q *domain.Profile) { q.TLSMode, q.TLSCAFile = domain.TLSVerify, "" })
			if s.Key == "mysql57" {
				want("no silent downgrade", domain.CodeTLS, func(q *domain.Profile) { q.TLSCompat = domain.TLSModern })
			}
			if !s.HasCA {
				return
			}
			want("verify with the CA", "ok", func(q *domain.Profile) {})
			want("wrong CA", domain.CodeTLS, func(q *domain.Profile) { q.TLSCAFile = FixturePath("certs/wrong-ca.pem") })
			want("wrong host name", domain.CodeTLS, func(q *domain.Profile) { q.Host = "127.0.0.1" })
			want("explicit server name", "ok", func(q *domain.Profile) { q.Host, q.TLSServerName = "127.0.0.1", "localhost" })
			want("explicit exception", "ok", func(q *domain.Profile) { q.TLSMode, q.TLSCAFile = domain.TLSInsecure, "" })
		})
	}
}

func TestErrorMapping(t *testing.T) {
	Need(t)
	for _, s := range Primary() {
		t.Run(s.Key, func(t *testing.T) {
			for name, c := range map[string]struct {
				change func(*domain.Profile)
				pass   string
				want   domain.Code
			}{
				"password": {func(p *domain.Profile) {}, "wrong-secret-value", domain.CodeAuth},
				"port":     {func(p *domain.Profile) { p.Port = 1 }, Password, domain.CodeNetwork},
				"host":     {func(p *domain.Profile) { p.Host = "no-such-host.invalid" }, Password, domain.CodeNetwork},
			} {
				p := s.Profile
				c.change(&p)
				a, _ := registry.For(p.Engine)
				db, err := a.Open(p, c.pass, adapter.Options{})
				if err != nil {
					t.Fatal(err)
				}
				e := a.MapError(db.PingContext(context.Background()))
				db.Close()
				if e == nil || e.Code != c.want {
					t.Errorf("%s: %+v", name, e)
				} else {
					t.Logf("%s: [%s] %s", name, e.Code, e.Message)
				}
			}
		})
	}
}
