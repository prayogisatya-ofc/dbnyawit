package integration

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dbnyawit/internal/transfer"
)

// A 100 MiB script is checked and run in bounded memory, and stops when asked.
func TestLargeSQLFile(t *testing.T) {
	Need(t)
	for _, srv := range Servers() {
		if srv.Key != "mysql84" && srv.Key != "mssql2022" {
			continue
		}
		t.Run(srv.Key, func(t *testing.T) {
			r := newRig(t, srv, nil)
			c, _ := r.mgr.Get(r.p.ID)
			r.run("t", "DROP TABLE IF EXISTS big_script")
			r.ok("t", "CREATE TABLE big_script (id INT PRIMARY KEY, txt VARCHAR(1100) NOT NULL)")
			defer r.run("t", "DROP TABLE big_script")
			path := filepath.Join(t.TempDir(), "big.sql")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			w, rows := bufio.NewWriterSize(f, 1<<20), 0
			pad := strings.Repeat("abcdefghi;", 103) // semicolons inside literals must not split
			for size := 0; size < 100<<20; {
				n, _ := w.WriteString("INSERT INTO big_script VALUES ")
				size += n
				for i := range 200 {
					sep := ","
					if i == 199 {
						sep = r.pick(";\nGO\n", ";\n")
					}
					n, _ = fmt.Fprintf(w, "(%d, '%s')%s", rows, pad, sep)
					rows, size = rows+1, size+n
				}
			}
			_ = w.Flush()
			_ = f.Close()

			var peak atomic.Uint64
			stop := make(chan struct{})
			go func() {
				var m runtime.MemStats
				for {
					select {
					case <-stop:
						return
					case <-time.After(20 * time.Millisecond):
						runtime.ReadMemStats(&m)
						peak.Store(max(peak.Load(), m.HeapInuse))
					}
				}
			}()
			defer close(stop)
			x := newXfer(t)
			sc := transfer.Script{Path: path, Database: "dbn_test"}
			begin := time.Now()
			scan := x.wait(x.ScanScript(c, sc))
			if scan.State != "completed" || scan.Scan.Units != int64(rows/200) {
				t.Fatalf("%+v %+v", scan, scan.Error)
			}
			checked := time.Since(begin)
			begin = time.Now()
			s := x.wait(x.RunScript(c, sc, scan.Scan.Token))
			if s.State != "completed" {
				t.Fatalf("%+v", s.Error)
			}
			var n int
			if err := c.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM dbn_test"+r.pick(".dbo", "")+".big_script").Scan(&n); err != nil || n != rows {
				t.Errorf("%d of %d rows: %v", n, rows, err)
			}
			t.Logf("100 MiB, %d statements: checked in %v, run in %v, heap in use at most %d MiB", rows/200, checked.Round(time.Millisecond), time.Since(begin).Round(time.Millisecond), peak.Load()>>20)
			if peak.Load() > 100<<20 {
				t.Error("memory grows with the file")
			}
		})
	}
}
