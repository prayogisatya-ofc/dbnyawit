package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"dbnyawit/internal/domain"
)

func TestStore(t *testing.T) {
	d := t.TempDir()
	s, err := Open(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProfile(domain.Profile{Name: "Prod", Engine: domain.SQLServer, Host: "db", User: "sa", Environment: domain.EnvProduction, ReadOnly: true})
	if err != nil || p.ID == "" || p.Port != 1433 || p.TLSMode != domain.TLSVerify {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.SaveProfile(domain.Profile{Name: "x", Engine: "oracle", Host: "h", User: "u"}); err == nil {
		t.Error("invalid profile saved")
	}
	secret := "SELECT 'very private'"
	if err := s.AddHistory(History{ProfileID: p.ID, StartedAt: domain.NowUTC(), Status: "completed", SQL: &secret}); err != nil {
		t.Fatal(err)
	}
	h, _ := s.History(10)
	if len(h) != 1 || h[0].SQL != nil {
		t.Errorf("SQL text stored without opt-in: %+v", h)
	}
	c, _ := s.Settings()
	c.HistorySQL, c.FontSize = true, 999
	if c, err = s.SaveSettings(c); err != nil || c.FontSize != 20 {
		t.Errorf("%+v %v", c, err)
	}
	_ = s.AddHistory(History{ProfileID: p.ID, StartedAt: domain.NowUTC(), Status: "completed", SQL: &secret})
	if h, _ = s.History(10); h[0].SQL == nil || *h[0].SQL != secret {
		t.Error("opted-in SQL text missing")
	}
	if err := s.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	// Reopening keeps data and reruns no migration; cleared text is gone from disk.
	if s, err = Open(d); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ps, _ := s.Profiles(); len(ps) != 1 || !ps[0].ReadOnly {
		t.Errorf("%+v", ps)
	}
	files, _ := filepath.Glob(filepath.Join(d, "*"))
	for _, f := range files {
		if b, _ := os.ReadFile(f); bytes.Contains(b, []byte("very private")) {
			t.Errorf("cleared history is still in %s", f)
		}
	}
}
