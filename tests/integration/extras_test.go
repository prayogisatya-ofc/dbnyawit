package integration

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbnyawit/internal/admin"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlscript"
	"dbnyawit/internal/sshtunnel"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
)

// The containers have no SQL Server Browser service, so a stand-in answers the
// lookup with the port of the real server.
func TestNamedInstance(t *testing.T) {
	Need(t)
	pc, err := net.ListenPacket("udp", "127.0.0.1:1434")
	if err != nil {
		t.Skip(err)
	}
	defer pc.Close()
	for _, srv := range Servers() {
		if srv.Key != "mssql2022" {
			continue
		}
		go func() {
			b := make([]byte, 64)
			for {
				_, from, err := pc.ReadFrom(b)
				if err != nil {
					return
				}
				s := fmt.Sprintf("ServerName;BOX;InstanceName;SQLEXPRESS;IsClustered;No;Version;16.0.1000.6;tcp;%d;;", srv.Profile.Port)
				_, _ = pc.WriteTo(append(binary.LittleEndian.AppendUint16([]byte{5}, uint16(len(s))), s...), from)
			}
		}()
		m := connection.NewManager(sshtunnel.NewHosts(t.TempDir()))
		p := srv.Profile
		p.Host, p.TLSServerName, p.Port, p.Instance = "127.0.0.1", "localhost", 1, "sqlexpress"
		if _, err := m.Test(context.Background(), p, connection.Login{Password: Password}); err != nil {
			t.Errorf("%+v", domain.AsError(err))
		}
		p.Instance, p.ConnectTimeout = "OTHER", 3
		if _, err := m.Test(context.Background(), p, connection.Login{Password: Password}); err == nil {
			t.Error("an unknown instance connected")
		} else {
			t.Log(domain.AsError(err).Message)
		}
	}
}

func TestFindTemplatesAndQueryExport(t *testing.T) {
	Need(t)
	for _, srv := range Servers() {
		t.Run(srv.Key, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, srv, nil)
			c, _ := r.mgr.Get(r.p.ID)
			ctx := context.Background()
			r.run("t", "DROP TABLE IF EXISTS ex_100%_a")
			for _, n := range []string{"ex_find", "exXfind"} {
				r.run("t", "DROP TABLE IF EXISTS "+n)
				r.ok("t", "CREATE TABLE "+n+" (id INT PRIMARY KEY, name VARCHAR(20) NOT NULL DEFAULT 'x', n DECIMAL(30,10) NULL)")
			}
			found, err := admin.Find(ctx, c, "dbn_test", "ex_fi")
			if err != nil || len(found) != 1 || found[0].Name != "ex_find" || found[0].Database != "dbn_test" || found[0].Kind != domain.ObjTable {
				t.Errorf("%v %+v", err, found)
			}
			st, err := r.meta.Structure(ctx, r.p.ID, found[0], true)
			if err != nil {
				t.Fatal(err)
			}
			r.ok("t", "INSERT INTO ex_find VALUES (1, 'a', 12345678901234567890.0123456789)")
			for _, verb := range []string{"update", "delete", "insert"} {
				q, err := tabledata.ChangeTemplate(c.Adapter, st, verb)
				if err != nil {
					t.Fatal(err)
				}
				if u, err := sqlscript.Split(q, srv.Profile.Engine.Dialect()); err != nil || len(u) != 1 {
					t.Errorf("%s: %v", q, err)
				}
				if verb != "insert" {
					r.ok("t", strings.ReplaceAll(q, "NULL /* varchar(20), has a default */", "'b'"))
				}
			}
			if got := r.val("t", "SELECT name FROM ex_find"); got != "a" {
				t.Errorf("an unfinished template changed a row: %q", got)
			}
			// Exporting a query runs it again in its own database.
			x := newXfer(t)
			f := filepath.Join(t.TempDir(), "q.csv")
			s, err := x.Table(c, f, tabledata.Statement{SQL: "SELECT name, n FROM ex_find", Database: "dbn_test"}, "q", transfer.Options{Header: true}, nil)
			if s = x.wait(s, err); s.State != "completed" {
				t.Fatalf("%+v", s.Error)
			}
			if b, _ := os.ReadFile(f); string(b) != "name,n\r\na,12345678901234567890.0123456789\r\n" {
				t.Errorf("%q", b)
			}
			// Copied INSERT statements run and keep the values.
			cols := []domain.ResultColumn{{Name: "id", Kind: domain.KindInteger}, {Name: "name", Kind: domain.KindText}, {Name: "n", Kind: domain.KindDecimal}}
			tg := &transfer.Target{TSQL: r.ms, Quote: c.Adapter.QuoteIdentifier, Name: "ex_find", Columns: st.Columns}
			text, err := transfer.Copy(cols, [][]domain.Cell{{{Text: "7"}, {Text: `it's \ é`}, {Null: true}}}, "insert", tg)
			if err != nil {
				t.Fatal(err)
			}
			r.ok("t", text)
			if got := r.val("t", "SELECT name FROM ex_find WHERE id = 7 AND n IS NULL"); got != `it's \ é` && !(r.ms && strings.HasPrefix(got, `it's \ `)) {
				t.Errorf("%q", got)
			}
		})
	}
}
