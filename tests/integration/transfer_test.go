package integration

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
	"dbnyawit/internal/workspace"
)

type xfer struct {
	*transfer.Service
	t    *testing.T
	done chan transfer.Status
}

func newXfer(t *testing.T) *xfer {
	x := &xfer{transfer.New(workspace.NewID), t, make(chan transfer.Status, 1)}
	x.Emit = func(s transfer.Status) {
		if s.State != "running" {
			x.done <- s
		}
	}
	t.Cleanup(x.Close)
	return x
}

func (x *xfer) wait(_ transfer.Status, err error) transfer.Status {
	x.t.Helper()
	if err != nil {
		x.t.Fatal(err)
	}
	select {
	case s := <-x.done:
		return s
	case <-time.After(time.Minute):
		x.t.Fatal("the transfer did not end")
		panic("")
	}
}

func TestTransferRoundTrips(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ctx, dir, x := context.Background(), t.TempDir(), newXfer(t)
		c, _ := r.mgr.Get(r.p.ID)
		ref := domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "xf_src", Kind: domain.ObjTable}
		cols := r.pick("id BIGINT IDENTITY(1,1) PRIMARY KEY, txt NVARCHAR(MAX) NULL, d DECIMAL(38,10) NULL, f FLOAT NULL, bin VARBINARY(MAX) NULL, at DATETIME2(6) NULL, old DATETIME NULL, day DATE NULL, tm TIME(3) NULL, flag BIT NULL, need INT NOT NULL, twice AS need * 2",
			"id BIGINT AUTO_INCREMENT PRIMARY KEY, txt LONGTEXT NULL, d DECIMAL(38,10) NULL, f DOUBLE NULL, bin LONGBLOB NULL, at DATETIME(6) NULL, old TIMESTAMP NULL, day DATE NULL, tm TIME(3) NULL, flag TINYINT(1) NULL, need INT NOT NULL, twice BIGINT AS (need * 2) VIRTUAL")
		for _, n := range []string{"xf_src", "xf_dst"} {
			r.run("t", "DROP TABLE IF EXISTS "+n)
			r.ok("t", "CREATE TABLE "+n+" ("+cols+")")
		}
		n := r.pick("N", "")
		bs := r.pick(`\`, `\\`)
		r.ok("t", `INSERT INTO xf_src (txt, d, f, bin, at, old, day, tm, flag, need) VALUES
			(`+n+`'O''Brien `+bs+` "q", 漢字 🌾 <&> _x0041_', 1234567890123456789012345678.0123456789, 0.1, 0x00FF10, '2026-12-28T23:59:59.123456', '2026-02-03T04:05:06', '0001-01-01', '23:59:59.123', 1, 1),
			('', -0.5, 1e300, `+r.pick("0x", "''")+`, NULL, NULL, '9999-12-31', '00:00:00', 0, 2),
			(NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 3),
			('=1+1', 10.25, -7, 0x41, '1970-01-01T00:00:00', '2026-02-03T04:05:06', '2026-05-06', '01:02:03', 1, 4),
			('  spaces ', 1, 1, 0x20, '2026-01-01T00:00:00', NULL, NULL, NULL, NULL, 5),
			('NULL', 1, 1, 0x20, '2026-01-01T00:00:00', NULL, NULL, NULL, NULL, 6)`)
		r.ok("t", "INSERT INTO xf_src (txt, need) VALUES (CONCAT('a', "+"CHAR(13), CHAR(10), CHAR(10), CHAR(9), CHAR(1), ';--', "+r.pick("REPLICATE(CAST('x' AS NVARCHAR(MAX)), 20000)", "REPEAT('x', 20000)")+"), 7)")
		structure := func(name string) *domain.Structure {
			k := ref
			k.Name = name
			st, err := r.meta.Structure(ctx, r.p.ID, k, true)
			if err != nil {
				t.Fatal(err)
			}
			return st
		}
		export := func(c *connection.Conn, st *domain.Structure, file string, o transfer.Options) transfer.Status {
			t.Helper()
			q, err := tabledata.All(c.Adapter, st, tabledata.Request{Ref: st.Ref, Sorts: []tabledata.Sort{{Column: "id"}}})
			if err != nil {
				t.Fatal(err)
			}
			var g *transfer.Target
			if o.Format == "sql" {
				if g, err = transfer.NewTarget(ctx, c, st); err != nil {
					t.Fatal(err)
				}
			}
			s := x.wait(x.Table(c, file, q, "t", o, g))
			if s.State != "completed" {
				t.Fatalf("%s: %+v", file, s.Error)
			}
			return s
		}
		content := func(st *domain.Structure) string {
			f := filepath.Join(dir, "compare.csv")
			export(c, st, f, transfer.Options{Raw: true, Header: true})
			b, _ := os.ReadFile(f)
			return string(b)
		}
		src := structure("xf_src")
		want := content(src)
		var mapping []transfer.Mapping
		for i, col := range src.Columns {
			if !col.Computed {
				mapping = append(mapping, transfer.Mapping{Source: i, Column: col.Name})
			}
		}
		for _, k := range []struct {
			ext string
			o   transfer.Options
			s   transfer.Source
		}{
			{"csv", transfer.Options{Header: true}, transfer.Source{Header: true, Unguard: true}},
			{"tsv", transfer.Options{Header: true, Delimiter: "tab", Null: `\N`, Raw: true, BOM: true}, transfer.Source{Format: "csv", Delimiter: "tab", Header: true, Null: `\N`}},
			{"json", transfer.Options{Format: "json"}, transfer.Source{}},
			{"xlsx", transfer.Options{Format: "xlsx", Header: true}, transfer.Source{Header: true}},
		} {
			file := filepath.Join(dir, "data."+k.ext)
			if s := export(c, src, file, k.o); s.Rows != 7 || s.Shortened != 0 {
				t.Errorf("%s: %+v", k.ext, s)
			}
			for _, im := range []transfer.Import{{Check: true}, {Atomic: true}, {Batch: 3}} {
				r.ok("t", "TRUNCATE TABLE xf_dst")
				im.Source, im.Mapping = k.s, mapping
				s := x.wait(x.Import(c, structure("xf_dst"), file, im))
				if s.State != "completed" || s.Rows != 7 || s.Failed != 0 {
					t.Fatalf("%s: %+v %+v", k.ext, s, s.Error)
				}
				got := content(structure("xf_dst"))
				if im.Check {
					if strings.Count(got, "\r\n") != 1 {
						t.Errorf("%s: a check wrote rows", k.ext)
					}
				} else if got != want {
					t.Errorf("%s changed the data:\n%.900q\n%.900q", k.ext, got, want)
				}
			}
		}

		// SQL: structure and data into another database, through the script runner.
		file := filepath.Join(dir, "dump.sql")
		export(c, src, file, transfer.Options{Format: "sql", Structure: true, Data: true})
		r.run("t", "DROP DATABASE IF EXISTS dbn_copy")
		r.ok("t", "CREATE DATABASE dbn_copy")
		defer r.run("t", "DROP DATABASE IF EXISTS dbn_copy")
		sc := transfer.Script{Path: file, Database: "dbn_copy"}
		scan := x.wait(x.ScanScript(c, sc))
		if scan.State != "completed" || scan.Scan.Danger != 0 || scan.Scan.Writes == 0 {
			t.Fatalf("%+v %+v %+v", scan, scan.Scan, scan.Error)
		}
		if _, err := x.RunScript(c, transfer.Script{Path: file, Database: "dbn_test"}, scan.Scan.Token); domain.AsError(err).Code != domain.CodeConfirm {
			t.Errorf("another target was accepted: %v", err)
		}
		scan = x.wait(x.ScanScript(c, sc))
		if s := x.wait(x.RunScript(c, sc, scan.Scan.Token)); s.State != "completed" || s.Rows != scan.Scan.Units {
			t.Fatalf("%+v %+v", s, s.Error)
		}
		k := ref
		k.Database = "dbn_copy"
		st, err := r.meta.Structure(ctx, r.p.ID, k, true)
		if err != nil {
			t.Fatal(err)
		}
		if got := content(st); got != want {
			t.Errorf("sql changed the data:\n%.900q\n%.900q", got, want)
		}
	})
}

func TestImportFailures(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		dir, x := t.TempDir(), newXfer(t)
		c, _ := r.mgr.Get(r.p.ID)
		r.run("t", "DROP TABLE IF EXISTS imp")
		r.ok("t", "CREATE TABLE imp (id INT PRIMARY KEY, name "+r.pick("NVARCHAR", "VARCHAR")+"(5) NOT NULL, extra INT NULL)")
		ref := domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "imp", Kind: domain.ObjTable}
		st, err := r.meta.Structure(context.Background(), r.p.ID, ref, true)
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		b.WriteString("id,name\n")
		for i := 1; i <= 1000; i++ {
			switch i {
			case 300:
				b.WriteString("x,bad number\n")
			case 500:
				b.WriteString("500,too long name\n") // only the server knows
			case 600:
				b.WriteString("1,dup\n")
			case 700:
				b.WriteString("700,\n") // NULL is not allowed
			case 800:
				b.WriteString("800,a,b\n")
			default:
				fmt.Fprintf(&b, "%d,\"n%d\"\n", i, i)
			}
		}
		file := filepath.Join(dir, "a.csv")
		if err := os.WriteFile(file, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		im := transfer.Import{Source: transfer.Source{Header: true}, Mapping: []transfer.Mapping{{Source: 0, Column: "id"}, {Source: 1, Column: "name"}}, Batch: 100}
		lines := func(s transfer.Status) string {
			var out []string
			for _, p := range s.Problems {
				out = append(out, fmt.Sprint(p.Line))
			}
			return strings.Join(out, " ")
		}
		for _, k := range []struct {
			set          func(*transfer.Import)
			state, count string
			failed       string
		}{
			{func(i *transfer.Import) { i.Check = true }, "completed", "0", "301 701 801"},
			{func(i *transfer.Import) { i.Atomic = true }, "failed", "0", "301"},
			{func(*transfer.Import) {}, "failed", "299", "301"},
			{func(i *transfer.Import) { i.Skip = true }, "completed", "995", "301 501 601 701 801"},
		} {
			r.ok("t", "DELETE FROM imp")
			q := im
			k.set(&q)
			s := x.wait(x.Import(c, st, file, q))
			if s.State != k.state || lines(s) != k.failed || r.val("t", "SELECT COUNT(*) FROM imp") != k.count || (k.state == "failed" && s.Error == nil) || (!q.Check && fmt.Sprint(s.Rows) != k.count) {
				t.Errorf("%+v: %s, %d rows, problems %s, %+v", q, s.State, s.Rows, lines(s), s.Error)
			}
		}
		im.Mapping = im.Mapping[:1]
		if _, err := x.Import(c, st, file, im); err == nil || !strings.Contains(err.Error(), "name") {
			t.Errorf("a missing required column was accepted: %v", err)
		}
	})
}

func TestScriptFiles(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		dir, x := t.TempDir(), newXfer(t)
		c, _ := r.mgr.Get(r.p.ID)
		r.run("t", "DROP TABLE IF EXISTS scr")
		r.ok("t", "CREATE TABLE scr (id INT PRIMARY KEY)")
		sep := r.pick("\nGO\n", ";\n")
		file := filepath.Join(dir, "s.sql")
		write := func(parts ...string) {
			if err := os.WriteFile(file, []byte(strings.Join(parts, sep)+sep), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run := func(x2 transfer.Script) transfer.Status {
			t.Helper()
			s := x.wait(x.ScanScript(c, x2))
			if s.State != "completed" {
				return s
			}
			return x.wait(x.RunScript(c, x2, s.Scan.Token))
		}
		sc := transfer.Script{Path: file, Database: "dbn_test"}
		count := func() string { return r.val("t", "SELECT COUNT(*) FROM scr") }

		write("INSERT INTO scr VALUES (1)", "INSERT INTO scr VALUES (1)", "INSERT INTO scr VALUES (2)")
		if s := run(sc); s.State != "failed" || s.Rows != 1 || s.Error.Line != r.lineOf(2) || count() != "1" {
			t.Errorf("stop: %+v %+v", s, s.Error)
		}
		r.ok("t", "DELETE FROM scr")
		sc.Continue = true
		if s := run(sc); s.State != "completed" || s.Failed != 1 || len(s.Problems) != 1 || count() != "2" {
			t.Errorf("continue: %+v %+v", s, s.Error)
		}
		sc.Continue = false
		write("DELETE FROM scr", "DROP TABLE scr", "SELECT 'open")
		if s := run(sc); s.State != "failed" || count() != "2" {
			t.Errorf("a script with an open quote was run: %+v", s)
		}
		write(r.pick("BEGIN TRAN", "BEGIN"), "DELETE FROM scr")
		if s := run(sc); s.State != "completed" || len(s.Notes) != 1 || count() != "2" {
			t.Errorf("open transaction: %+v %+v", s, s.Error)
		}
		write("DELETE FROM scr")
		s := x.wait(x.ScanScript(c, sc))
		if s.Scan == nil || s.Scan.Danger != 1 {
			t.Fatalf("%+v", s)
		}
		write("DROP TABLE scr -- changed")
		if _, err := x.RunScript(c, sc, s.Scan.Token); domain.AsError(err).Code != domain.CodeConfirm || count() != "2" {
			t.Errorf("a changed file was run: %v", err)
		}
		// Cancelling stops on the server.
		write("INSERT INTO scr VALUES (9)", r.pick("WAITFOR DELAY '00:00:30'", "SELECT SLEEP(30)"), "INSERT INTO scr VALUES (10)")
		s = x.wait(x.ScanScript(c, sc))
		first, err := x.RunScript(c, sc, s.Scan.Token)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(400 * time.Millisecond)
		start := time.Now()
		x.Cancel(first.ID)
		if s := x.wait(first, nil); s.State != "cancelled" || time.Since(start) > 6*time.Second || count() != "3" {
			t.Errorf("cancel: %+v after %v", s, time.Since(start))
		}
	})
}

func (r *rig) lineOf(n int) int {
	if r.ms {
		return n*2 - 1
	}
	return n
}
