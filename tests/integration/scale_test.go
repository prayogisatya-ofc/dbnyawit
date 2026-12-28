package integration

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/execution"
	"dbnyawit/internal/sshtunnel"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
	"dbnyawit/internal/workspace"
)

// Needs the table filled by: dbn-seed -rows 1000000
func TestExportMillionRows(t *testing.T) {
	each(t, func(p *domain.Profile) { p.Database = "nyawit_big" }, func(t *testing.T, r *rig) {
		from := r.pick("nyawit_big.dbo.events", "nyawit_big.events")
		n, err := strconv.Atoi(r.val("n", "SELECT COUNT(*) FROM "+from))
		if err != nil || n < 1_000_000 {
			t.Skipf("nyawit_big.events has %d rows; run dbn-seed -rows 1000000", n)
		}
		sum := r.val("n", "SELECT SUM(id) FROM "+from)
		ref := domain.ObjectRef{Database: "nyawit_big", Schema: r.pick("dbo", ""), Name: "events", Kind: domain.ObjTable}
		c, _ := r.mgr.Get(r.p.ID)
		st, err := r.meta.Structure(context.Background(), r.p.ID, ref, true)
		if err != nil {
			t.Fatal(err)
		}
		all, err := tabledata.All(c.Adapter, st, tabledata.Request{Ref: ref})
		if err != nil {
			t.Fatal(err)
		}
		x := transfer.New(workspace.NewID)
		done := make(chan transfer.Status, 1)
		x.Emit = func(s transfer.Status) {
			if s.State != "running" {
				done <- s
			}
		}
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		base, peak := m.HeapInuse, uint64(0)
		dir := t.TempDir()
		path := filepath.Join(dir, "events.csv")
		start := time.Now()
		if _, err := x.Table(c, path, all, "events", transfer.Options{Header: true}, nil); err != nil {
			t.Fatal(err)
		}
		var s transfer.Status
		for s.State == "" {
			select {
			case s = <-done:
			case <-time.After(20 * time.Millisecond):
				runtime.ReadMemStats(&m)
				peak = max(peak, m.HeapInuse)
			}
		}
		took := time.Since(start)
		if s.State != "completed" || s.Rows != int64(n) {
			t.Fatalf("%+v", s)
		}
		// Count and add the ids again from the file.
		f, _ := os.Open(path)
		defer f.Close()
		lines, total := 0, 0
		for sc := bufio.NewScanner(f); sc.Scan(); lines++ {
			if lines > 0 {
				id, _, _ := bytes.Cut(sc.Bytes(), []byte(","))
				v, _ := strconv.Atoi(string(id))
				total += v
			}
		}
		if lines != n+1 || strconv.Itoa(total) != sum {
			t.Fatalf("file has %d lines, id sum %d, want %s", lines, total, sum)
		}
		grown := (int64(peak) - int64(base)) >> 20
		t.Logf("MEASURED %s: %d rows, %d MiB in %.1fs (%.0f MiB/s), heap grew at most %d MiB", r.p.Name, n, s.Bytes>>20, took.Seconds(), float64(s.Bytes>>20)/took.Seconds(), grown)
		if grown > 32 {
			t.Errorf("export is not bounded: heap grew by %d MiB", grown)
		}
		// A cancelled export leaves nothing behind.
		path = filepath.Join(dir, "cancelled.csv")
		st2, err := x.Table(c, path, all, "events", transfer.Options{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
		x.Cancel(st2.ID)
		if s = <-done; s.State != "cancelled" {
			t.Fatalf("%+v", s)
		}
		if left, _ := os.ReadDir(dir); len(left) != 1 {
			t.Errorf("files left: %v", left)
		}
	})
}

func TestHundredCyclesDoNotLeak(t *testing.T) {
	Need(t)
	for _, srv := range Primary() { // one at a time: goroutines and memory are counted process-wide
		r := newRig(t, srv, nil)
		r.exec.OnHistory = func(execution.HistoryEntry) {}
		cycle := func(i int) {
			tab := fmt.Sprintf("cycle%d", i)
			s := r.ok(tab, "SELECT 1 AS a; SELECT 2 AS b")
			r.exec.Release(s.ID)
			if err := r.exec.CloseSession(tab, true); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 10 {
			cycle(i)
		}
		runtime.GC()
		before := runtime.NumGoroutine()
		_, _, held0 := r.exec.Counts()
		for i := range 100 {
			cycle(100 + i)
		}
		time.Sleep(200 * time.Millisecond)
		runtime.GC()
		jobs, sessions, held := r.exec.Counts()
		c, _ := r.mgr.Get(r.p.ID)
		after := runtime.NumGoroutine()
		t.Logf("MEASURED %s: goroutines %d -> %d, jobs %d, sessions %d, bytes held %d", r.p.Name, before, after, jobs, sessions, held-held0)
		if jobs != 0 || sessions != 0 || held != held0 || c.Sessions() != 0 || after > before+4 {
			t.Errorf("something leaks (pool sessions %d)", c.Sessions())
		}
	}
}

// A server that accepts and then says nothing must not hang the dialog.
func TestSilentServerTimesOut(t *testing.T) {
	Need(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			if _, err := l.Accept(); err != nil {
				return
			}
		}
	}()
	for _, s := range Primary() {
		p := s.Profile
		p.Host, p.Port, p.ConnectTimeout = "127.0.0.1", l.Addr().(*net.TCPAddr).Port, 1
		start := time.Now()
		_, err := connection.NewManager(sshtunnel.NewHosts(t.TempDir())).Test(context.Background(), p, connection.Login{Password: Password})
		var e *domain.Error
		t.Logf("%s: %v after %.1fs", s.Key, err, time.Since(start).Seconds())
		if !errors.As(err, &e) || (e.Code != domain.CodeTimeout && e.Code != domain.CodeNetwork) || time.Since(start) > 4*time.Second {
			t.Errorf("%s: %v after %v", s.Key, err, time.Since(start))
		}
	}
}
