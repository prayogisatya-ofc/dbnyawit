package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestActivity(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() // Windows does not delete an open file
	p, err := s.SaveProfile(domain.Profile{Name: "a", Engine: domain.MySQL, Host: "h", User: "u"})
	if err != nil {
		t.Fatal(err)
	}
	jakarta := time.FixedZone("WIB", 7*3600)
	add := func(status string, at time.Time) {
		t.Helper()
		if err := s.AddHistory(History{ProfileID: p.ID, StartedAt: at.UTC().Format("2006-01-02T15:04:05.000Z07:00"), Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().In(jakarta) // entries older than 30 days are deleted
	midnight := time.Date(now.Year(), now.Month(), now.Day()-3, 0, 0, 0, 0, jakarta)
	add("completed", midnight.Add(-time.Millisecond))
	add("completed", midnight)
	add("failed", midnight.Add(time.Hour))
	add("unknown-outcome", midnight.Add(23*time.Hour))
	add("cancelled", midnight.Add(24*time.Hour))
	add("completed", midnight.Add(-48*time.Hour)) // before the first day
	var days []string
	for i := -1; i < 2; i++ {
		days = append(days, midnight.AddDate(0, 0, i).UTC().Format("2006-01-02T15:04:05.000Z"))
	}
	got, err := s.Activity(days)
	if err != nil || len(got) != 3 || got[0].Count != 1 || got[1].Count != 3 || got[1].Failed != 2 || got[2].Count != 1 || got[2].Failed != 0 || got[1].Start != days[1] {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := s.Activity([]string{"kemarin"}); err == nil {
		t.Error("a wrong day was accepted")
	}
}
