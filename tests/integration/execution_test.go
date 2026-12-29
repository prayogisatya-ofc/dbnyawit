//go:debug x509negativeserial=1

package integration

import (
	"context"
	"encoding/csv"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/execution"
	"dbnyawit/internal/metadata"
	"dbnyawit/internal/sshtunnel"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
	"dbnyawit/internal/workspace"
)

type rig struct {
	t    *testing.T
	mgr  *connection.Manager
	exec *execution.Service
	meta *metadata.Service
	p    domain.Profile
	ms   bool
	hist chan execution.HistoryEntry
}

func newRig(t *testing.T, s Server, change func(*domain.Profile)) *rig {
	t.Helper()
	ensureDB(t, s)
	p := s.Profile
	if change != nil {
		change(&p)
	}
	r := &rig{t: t, mgr: connection.NewManager(sshtunnel.NewHosts(t.TempDir())), p: p, ms: p.Engine == domain.SQLServer, hist: make(chan execution.HistoryEntry, 100)}
	r.exec, r.meta = execution.New(r.mgr), metadata.New(r.mgr)
	r.exec.OnHistory = func(h execution.HistoryEntry) { r.hist <- h }
	r.mgr.OnClose = r.exec.CloseProfile
	if _, err := r.mgr.Connect(context.Background(), p, connection.Login{Password: Password}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.mgr.Close)
	return r
}

func (r *rig) pick(ms, my string) string {
	if r.ms {
		return ms
	}
	return my
}

func (r *rig) wait(id string) execution.Snapshot {
	r.t.Helper()
	for t := time.Now(); time.Since(t) < 30*time.Second; time.Sleep(10 * time.Millisecond) {
		j, err := r.exec.Job(id)
		if err != nil {
			r.t.Fatal(err)
		}
		if s := j.Snapshot(); s.State.Final() {
			return s
		}
	}
	r.t.Fatal("job did not finish")
	return execution.Snapshot{}
}

func (r *rig) req(tab, sql string) execution.Request {
	return execution.Request{TabID: tab, ProfileID: r.p.ID, Database: "dbn_test", SQL: sql, Mode: execution.ModeScript}
}

func (r *rig) run(tab, sql string) execution.Snapshot {
	r.t.Helper()
	q := r.req(tab, sql)
	res, err := r.exec.Start(q)
	if err == nil && res.Confirm != nil {
		q.Confirm = res.Confirm.Token
		res, err = r.exec.Start(q)
	}
	if err != nil {
		r.t.Fatalf("%s: %v", sql, err)
	}
	return r.wait(res.Job.ID)
}

func (r *rig) ok(tab, sql string) execution.Snapshot {
	r.t.Helper()
	s := r.run(tab, sql)
	if s.State != execution.Completed {
		r.t.Fatalf("%s: %s %v", sql, s.State, s.Error)
	}
	return s
}

func (r *rig) val(tab, sql string) string {
	r.t.Helper()
	s := r.ok(tab, sql)
	j, _ := r.exec.Job(s.ID)
	c, err := j.Cell(0, 0, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	return c.Text
}

func each(t *testing.T, change func(*domain.Profile), f func(*testing.T, *rig)) {
	t.Helper()
	on(t, Primary(), change, f)
}

// every runs on all nine servers, for SQL that may differ between versions.
func every(t *testing.T, f func(*testing.T, *rig)) {
	t.Helper()
	on(t, Servers(), nil, f)
}

func on(t *testing.T, servers []Server, change func(*domain.Profile), f func(*testing.T, *rig)) {
	Need(t)
	for _, s := range servers {
		t.Run(s.Key, func(t *testing.T) { t.Parallel(); f(t, newRig(t, s, change)) })
	}
}

func TestScriptsAndContext(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		other := r.pick("master", "information_schema")
		cur := r.pick("SELECT DB_NAME()", "SELECT DATABASE()")
		if r.val("a", cur) != "dbn_test" {
			t.Error("tab a is on the wrong database")
		}
		s := r.ok("b", "USE "+other)
		if s.Session.Database != other || r.val("a", cur) != "dbn_test" {
			t.Errorf("USE in tab b: %+v", s.Session)
		}
		// Tab b still claims dbn_test: refuse instead of running elsewhere.
		if _, err := r.exec.Start(r.req("b", "SELECT 1")); err == nil || domain.AsError(err).Code != domain.CodeConflict {
			t.Errorf("context mismatch not refused: %v", err)
		}
		if _, err := r.exec.SetDatabase("b", "dbn_test"); err != nil || r.val("b", cur) != "dbn_test" {
			t.Errorf("SetDatabase: %v", err)
		}

		sep := r.pick("\nGO\n", ";\n")
		r.ok("a", r.pick("DROP TABLE IF EXISTS scr", "DROP TABLE IF EXISTS scr")+sep+"CREATE TABLE scr (id int PRIMARY KEY)")
		s = r.run("a", "INSERT INTO scr VALUES (1)"+sep+"INSERT INTO scr VALUES (1)"+sep+"INSERT INTO scr VALUES (2)")
		if s.State != execution.Failed || s.UnitsDone != 1 || s.Error.Batch != 2 || r.val("a", "SELECT COUNT(*) FROM scr") != "1" {
			t.Errorf("stop on error: %+v %+v", s, s.Error)
		}
		s = r.ok("a", "INSERT INTO scr VALUES (10),(11),(12)")
		if len(s.Messages) != 1 || s.Messages[0].Text != "3 baris kena" {
			t.Errorf("affected rows: %+v", s.Messages)
		}
		s = r.run("a", "SELECT 1"+sep+"\n\nSELECT *\nFROM no_such_table")
		if s.State != execution.Failed || s.Error.Line < 4 || s.Error.EngineCode == 0 || len(s.Results) != 1 {
			t.Errorf("error location: %+v", s.Error)
		}
		// Nothing runs from a script that cannot be split.
		if _, err := r.exec.Start(r.req("a", "DELETE FROM scr WHERE id = 1"+sep+"SELECT 'open")); err == nil {
			t.Error("malformed script accepted")
		}
		if r.val("a", "SELECT COUNT(*) FROM scr") != "4" {
			t.Error("malformed script was partly executed")
		}
		res, err := r.exec.Start(r.req("a", "DELETE FROM scr"))
		if err != nil || res.Confirm == nil || res.Job != nil {
			t.Errorf("DELETE without WHERE must ask: %+v %v", res, err)
		}
	})
}

// waits tells how long the server takes for a wait of one second. CI once saw
// WAITFOR come back at once; this shows whether the server or the client did it.
func (r *rig) waits() string {
	at := time.Now()
	s := r.run("waits", r.pick("WAITFOR DELAY '00:00:01'", "SELECT SLEEP(1)"))
	return fmt.Sprintf("; a wait of 1 s: %s after %v", s.State, time.Since(at))
}

func TestCancelAndTimeout(t *testing.T) {
	each(t, func(p *domain.Profile) { p.QueryTimeout = 2 }, func(t *testing.T, r *rig) {
		long := r.pick("WAITFOR DELAY '00:00:20'", "SELECT SUM(SQRT(a.a + b.a + c.a + d.a)) FROM big a, big b, big c, big d")
		if !r.ms {
			r.ok("a", "CREATE TABLE IF NOT EXISTS big (a int)")
			r.ok("a", "INSERT INTO big VALUES (1)"+strings.Repeat(",(1)", 999))
		}
		id := r.val("a", r.pick("SELECT @@SPID", "SELECT CONNECTION_ID()"))
		res, err := r.exec.Start(r.req("a", long))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.exec.Start(r.req("a", "SELECT 1")); err == nil {
			t.Error("a busy tab accepted a second job")
		}
		time.Sleep(300 * time.Millisecond)
		at := time.Now()
		if err := r.exec.Cancel(res.Job.ID); err != nil || time.Since(at) > 100*time.Millisecond {
			t.Errorf("Cancel blocked for %v (%v)", time.Since(at), err)
		}
		s := r.wait(res.Job.ID)
		if s.State != execution.Cancelled || time.Since(at) > 3*time.Second {
			t.Errorf("cancel: %s after %v: %v", s.State, time.Since(at), s.Error)
		}
		if r.val("a", r.pick("SELECT @@SPID", "SELECT CONNECTION_ID()")) != id {
			t.Error("cancel lost the session")
		}
		if !r.ms {
			res, _ := r.exec.Start(r.req("a", "SELECT SLEEP(20)"))
			time.Sleep(300 * time.Millisecond)
			_ = r.exec.Cancel(res.Job.ID)
			if s := r.wait(res.Job.ID); s.State != execution.Completed || len(s.Messages) != 1 {
				t.Errorf("an early return after cancel must be explained: %s %+v", s.State, s.Messages)
			}
		}
		s = r.run("a", long)
		if s.State != execution.Failed || s.Error.Code != domain.CodeTimeout {
			t.Errorf("timeout: %s after %.0f ms: %+v%s", s.State, s.ElapsedMS, s.Error, r.waits())
		}
	})
}

func TestTransactions(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		r.ok("a", "DROP TABLE IF EXISTS txt")
		r.ok("a", "CREATE TABLE txt (id int PRIMARY KEY, v int)")
		r.ok("a", "INSERT INTO txt VALUES (1, 10)")
		count := "SELECT COUNT(*) FROM txt" + r.pick(" WITH (READPAST)", "")
		if s, err := r.exec.Tx("a", "begin"); err != nil || s.Tx != execution.TxActive {
			t.Fatalf("begin: %+v %v", s, err)
		}
		r.ok("a", "INSERT INTO txt VALUES (2, 20)")
		if r.val("b", count) != "1" {
			t.Error("tabs share a transaction")
		}
		if err := r.exec.CloseSession("a", false); domain.AsError(err) == nil || domain.AsError(err).Code != domain.CodeConfirm {
			t.Errorf("closing a tab with an open transaction: %v", err)
		}
		if len(r.exec.OpenTransactions("")) != 1 {
			t.Error("open transaction not listed")
		}
		if s, err := r.exec.Tx("a", "rollback"); err != nil || s.Tx != execution.TxNone || r.val("b", count) != "1" {
			t.Errorf("rollback: %+v %v", s, err)
		}
		if _, err := r.exec.Tx("a", "autocommit-off"); err != nil {
			t.Fatal(err)
		}
		if s := r.ok("a", "INSERT INTO txt VALUES (3, 30)"); s.Session.Tx != execution.TxActive || r.val("b", count) != "1" {
			t.Errorf("auto-commit off: %+v", s.Session)
		}
		if _, err := r.exec.Tx("a", "autocommit-on"); err == nil {
			t.Error("enabling auto-commit would commit silently")
		}
		if _, err := r.exec.Tx("a", "commit"); err != nil || r.val("b", count) != "2" {
			t.Errorf("commit: %v", err)
		}
		r.ok("a", "INSERT INTO txt VALUES (4, 40)")
		if err := r.exec.CloseSession("a", true); err != nil || r.val("b", count) != "2" {
			t.Errorf("force close must roll back: %v", err)
		}
	})
}

func TestReadOnlyAndUnlock(t *testing.T) {
	each(t, func(p *domain.Profile) { p.ReadOnly, p.Environment = true, domain.EnvProduction }, func(t *testing.T, r *rig) {
		blocked := func(sql string) {
			t.Helper()
			if _, err := r.exec.Start(r.req("a", sql)); err == nil || domain.AsError(err).Code != domain.CodeReadOnly {
				t.Errorf("%q not blocked: %v", sql, err)
			}
		}
		blocked("CREATE TABLE ro (id int)")
		blocked("SELECT 1" + r.pick("\nGO\n", ";") + "DELETE FROM ro WHERE id = 1")
		if r.val("a", "SELECT 1") != "1" {
			t.Error("reads must work")
		}
		if !r.ms {
			// The server enforces it too, even past the client-side guard.
			c, _ := r.mgr.Get(r.p.ID)
			conn, _ := c.AcquireSession(context.Background())
			_ = c.Adapter.SetReadOnly(context.Background(), conn, true)
			_ = c.Adapter.InitSession(context.Background(), conn, "dbn_test")
			if _, err := conn.ExecContext(context.Background(), "CREATE TABLE ro_bypass (id int)"); c.Adapter.MapError(err) == nil || c.Adapter.MapError(err).Code != domain.CodeReadOnly {
				t.Errorf("server did not refuse: %v", err)
			}
			c.ReleaseSession(conn)
		}
		if _, err := r.mgr.Unlock(r.p.ID, "wrong"); err == nil {
			t.Error("unlock without the right name")
		}
		if s, err := r.mgr.Unlock(r.p.ID, r.p.Name); err != nil || s.ReadOnly || s.UnlockedUntil == "" {
			t.Fatalf("unlock: %+v %v", s, err)
		}
		q := r.req("a", "CREATE TABLE ro (id int)")
		res, err := r.exec.Start(q)
		if err != nil || res.Confirm == nil || res.Confirm.Severity != "danger" || !strings.Contains(res.Confirm.Target, r.p.Name) {
			t.Fatalf("a production write must be confirmed: %+v %v", res, err)
		}
		q.SQL, q.Confirm = "DROP TABLE ro", res.Confirm.Token
		if res, _ := r.exec.Start(q); res.Job != nil {
			t.Error("a token was accepted for different SQL")
		}
		r.ok("a", "CREATE TABLE ro (id int)")
		r.ok("a", "DROP TABLE ro")
		if _, err := r.mgr.Lock(r.p.ID); err != nil {
			t.Fatal(err)
		}
		blocked("CREATE TABLE ro (id int)")
	})
}

// proxy lets a test cut the network under a running statement.
func proxy(t *testing.T, target string) (port int, cut func()) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conns := make(chan net.Conn, 100)
	go func() {
		for {
			a, err := l.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", target)
			if err != nil {
				a.Close()
				continue
			}
			conns <- a
			conns <- b
			go func() { buf := make([]byte, 32<<10); copyBuf(b, a, buf) }()
			go func() { buf := make([]byte, 32<<10); copyBuf(a, b, buf) }()
		}
	}()
	t.Cleanup(func() { l.Close() })
	return l.Addr().(*net.TCPAddr).Port, func() {
		for len(conns) > 0 {
			(<-conns).Close()
		}
	}
}

func copyBuf(dst, src net.Conn, buf []byte) {
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, e := dst.Write(buf[:n]); e != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func TestConnectionLoss(t *testing.T) {
	var cuts = map[string]func(){}
	Need(t)
	for _, s := range Primary() {
		port, cut := proxy(t, net.JoinHostPort("127.0.0.1", itoa(s.Profile.Port)))
		cuts[s.Key] = cut
		t.Run(s.Key, func(t *testing.T) {
			r := newRig(t, s, func(p *domain.Profile) { p.Port = port })
			r.ok("a", "DROP TABLE IF EXISTS lost")
			r.ok("a", "CREATE TABLE lost (id int)")
			go func() { time.Sleep(700 * time.Millisecond); cut() }()
			s := r.run("a", r.pick("WAITFOR DELAY '00:00:03'; INSERT INTO lost VALUES (1)", "INSERT INTO lost SELECT SLEEP(3)"))
			if s.State != execution.UnknownOutcome || s.Error.Code != domain.CodeUnknown || s.Session.Open {
				t.Fatalf("lost write: %s after %.0f ms: %+v %+v%s", s.State, s.ElapsedMS, s.Error, s.Session, r.waits())
			}
			t.Log(s.Error.Message)
			time.Sleep(3500 * time.Millisecond)
			if n := r.val("a", "SELECT COUNT(*) FROM lost"); n != "0" && n != "1" {
				t.Errorf("the write ran %s times", n)
			}
			go func() { time.Sleep(700 * time.Millisecond); cut() }()
			if s := r.run("a", r.pick("WAITFOR DELAY '00:00:03'", "SELECT SLEEP(3)")); s.State != execution.Failed && s.State != execution.UnknownOutcome {
				t.Errorf("lost read: %s %+v", s.State, s.Error)
			}
			if r.val("a", "SELECT 1") != "1" {
				t.Error("no new session after the loss")
			}
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestResultCapsAndRelease(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		seed(r)
		q := r.req("a", "SELECT * FROM seed ORDER BY id")
		q.MaxRows = 50
		res, err := r.exec.Start(q)
		if err != nil {
			t.Fatal(err)
		}
		s := r.wait(res.Job.ID)
		if s.State != execution.Completed || s.Results[0].RowCount != 50 || s.Results[0].Truncated != "batas baris" {
			t.Errorf("cap: %+v", s.Results)
		}
		q.SQL = "SELECT * FROM seed WHERE id <= 50"
		res, _ = r.exec.Start(q)
		if s := r.wait(res.Job.ID); s.Results[0].Truncated != "" {
			t.Error("a complete result is reported as truncated")
		}
		j, _ := r.exec.Job(res.Job.ID)
		if p, _ := j.ReadPage(0, 45, 100); len(p.Rows) != 5 || p.Rows[0][0].Text != "46" {
			t.Errorf("page: %+v", p)
		}
		// Memory limit: 60 rows of 1 MB.
		s = r.ok("a", r.pick("SELECT TOP 60 REPLICATE(CONVERT(varchar(max),'x'), 1000000) v FROM seed", "SELECT REPEAT('x', 1000000) v FROM seed LIMIT 60"))
		if s.Results[0].Truncated != "batas memori" || s.Results[0].RowCount > 33 {
			t.Errorf("memory cap: %+v", s.Results)
		}
		r.exec.Release(s.ID)
		_ = r.exec.CloseSession("seed", false)
		if err := r.exec.CloseSession("a", false); err != nil {
			t.Fatal(err)
		}
		if jobs, sessions, _ := r.exec.Counts(); jobs != 0 || sessions != 0 {
			t.Errorf("leak: %d jobs, %d sessions", jobs, sessions)
		}
		c, _ := r.mgr.Get(r.p.ID)
		if c.Sessions() != 0 {
			t.Error("session slot leaked")
		}
	})
}

func seed(r *rig) domain.ObjectRef {
	r.t.Helper()
	r.ok("seed", "DROP TABLE IF EXISTS seed")
	r.ok("seed", r.pick("CREATE TABLE seed (id bigint PRIMARY KEY, name nvarchar(50) NULL, amount decimal(20,4), at datetime2(3), raw varbinary(8), note ntext)",
		"CREATE TABLE seed (id bigint PRIMARY KEY, name varchar(50) NULL, amount decimal(20,4), at datetime(3), raw varbinary(8), note text)"))
	var v []string
	n := r.pick("N", "")
	for i := 1; i <= 500; i++ {
		name := n + "'name " + itoa(i) + "'"
		switch {
		case i%10 == 0:
			name = "NULL"
		case i%10 == 1:
			name = "''"
		case i == 7:
			name = n + "'=1+1'"
		case i == 8:
			name = n + "'100%_[x]! \"q\", 漢字'"
		}
		v = append(v, "("+itoa(i)+","+name+","+itoa(i)+".5000,'2026-01-01 00:00:00.123',"+r.pick("0x00FF", "x'00FF'")+","+n+"'n'"+")")
	}
	r.ok("seed", "INSERT INTO seed VALUES "+strings.Join(v, ","))
	r.ok("seed", "INSERT INTO seed (id, name) VALUES (9007199254740993, 'big')")
	ref := domain.ObjectRef{Database: "dbn_test", Name: "seed", Kind: domain.ObjTable}
	if r.ms {
		ref.Schema = "dbo"
	}
	return ref
}

func (r *rig) browse(q tabledata.Request) (execution.Snapshot, *execution.Job, tabledata.Statement, error) {
	r.t.Helper()
	c, _ := r.mgr.Get(r.p.ID)
	st, err := r.meta.Structure(context.Background(), r.p.ID, q.Ref, true)
	if err != nil {
		r.t.Fatal(err)
	}
	b, err := tabledata.Browse(c.Adapter, st, q)
	if err != nil {
		return execution.Snapshot{}, nil, b, err
	}
	s, err := r.exec.StartQuery("browse", "t", r.p.ID, "dbn_test", b.SQL, b.Args, q.Size)
	if err != nil {
		r.t.Fatal(err)
	}
	s = r.wait(s.ID)
	if s.Error != nil {
		r.t.Fatalf("%s: %v", b.SQL, s.Error)
	}
	j, _ := r.exec.Job(s.ID)
	return s, j, b, nil
}

func TestBrowse(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ref := seed(r)
		s, j, b, _ := r.browse(tabledata.Request{Ref: ref, Page: 1, Size: 200})
		if p, _ := j.ReadPage(0, 0, 1); s.Results[0].RowCount != 200 || p.Rows[0][0].Text != "201" || s.Results[0].Truncated == "" || b.Unstable {
			t.Errorf("page 2: %+v", s.Results[0])
		}
		n := func(f ...tabledata.Filter) int {
			t.Helper()
			s, _, _, err := r.browse(tabledata.Request{Ref: ref, Size: 1000, Filters: f})
			if err != nil {
				t.Fatal(err)
			}
			return s.Results[0].RowCount
		}
		type F = tabledata.Filter
		for name, c := range map[string]struct {
			want int
			f    []F
		}{
			"null":                 {50, []F{{Column: "name", Op: tabledata.IsNull}}},
			"empty is not null":    {50, []F{{Column: "name", Op: tabledata.Eq, Value: ""}}},
			"not null":             {451, []F{{Column: "name", Op: tabledata.NotNull}}},
			"bigint is exact":      {1, []F{{Column: "id", Op: tabledata.Eq, Value: "9007199254740993"}}},
			"bigint neighbour":     {0, []F{{Column: "id", Op: tabledata.Eq, Value: "9007199254740992"}}},
			"decimal":              {1, []F{{Column: "amount", Op: tabledata.Eq, Value: "12.5"}}},
			"between":              {11, []F{{Column: "id", Op: tabledata.Between, Value: "10", Value2: "20"}}},
			"datetime":             {500, []F{{Column: "at", Op: tabledata.Eq, Value: "2026-01-01 00:00:00.123"}}},
			"binary":               {500, []F{{Column: "raw", Op: tabledata.Eq, Value: "0x00FF"}}},
			"legacy text":          {500, []F{{Column: "note", Op: tabledata.Eq, Value: "n"}}},
			"wildcards are text":   {1, []F{{Column: "name", Op: tabledata.Contains, Value: "%_[x]!"}}},
			"unicode":              {1, []F{{Column: "name", Op: tabledata.Contains, Value: "漢字"}}},
			"injection is a value": {0, []F{{Column: "name", Op: tabledata.Eq, Value: "' OR 1=1 --"}}},
			"combined":             {4, []F{{Column: "id", Op: tabledata.Lt, Value: "46"}, {Column: "name", Op: tabledata.IsNull}}},
		} {
			if got := n(c.f...); got != c.want {
				t.Errorf("%s: %d rows, want %d", name, got, c.want)
			}
		}
		for _, f := range []F{{Column: "id; DROP TABLE seed", Op: tabledata.Eq, Value: "1"}, {Column: "id", Op: "= 1 OR", Value: "1"}, {Column: "id", Op: tabledata.Eq, Value: "1 OR 1=1"}} {
			if _, _, _, err := r.browse(tabledata.Request{Ref: ref, Size: 10, Filters: []F{f}}); err == nil {
				t.Errorf("accepted %+v", f)
			}
		}
		_, j, _, _ = r.browse(tabledata.Request{Ref: ref, Size: 10, Sorts: []tabledata.Sort{{Column: "id", Desc: true}}})
		if c, _ := j.Cell(0, 0, 0); c.Text != "9007199254740993" {
			t.Error("sort descending")
		}
		r.ok("seed", "DROP TABLE IF EXISTS nokey")
		r.ok("seed", "CREATE TABLE nokey (a int)")
		ref.Name = "nokey"
		if _, _, b, _ := r.browse(tabledata.Request{Ref: ref, Size: 10}); !b.Unstable {
			t.Error("paging without a key must warn")
		}
	})
}

func TestExportCSV(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ref := seed(r)
		c, _ := r.mgr.Get(r.p.ID)
		st, _ := r.meta.Structure(context.Background(), r.p.ID, ref, true)
		all, err := tabledata.All(c.Adapter, st, tabledata.Request{Ref: ref, Sorts: []tabledata.Sort{{Column: "id"}}})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan transfer.Status, 1)
		x := transfer.New(workspace.NewID)
		x.Emit = func(s transfer.Status) {
			if s.State != "running" {
				done <- s
			}
		}
		path := filepath.Join(t.TempDir(), "out.csv")
		if _, err := x.Table(c, path, all, "seed", transfer.Options{Header: true, Null: `\N`}, nil); err != nil {
			t.Fatal(err)
		}
		s := <-done
		if s.State != "completed" || s.Rows != 501 || s.Guarded != 1 {
			t.Fatalf("%+v", s)
		}
		f, _ := os.Open(path)
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil || len(rows) != 502 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		if rows[1][1] != "" || rows[10][1] != `\N` || rows[7][1] != "'=1+1" || rows[8][1] != "100%_[x]! \"q\", 漢字" || rows[501][0] != "9007199254740993" || rows[1][2] != "1.5000" || rows[1][4] != "0x00FF" {
			t.Errorf("content: %q %q %q %q", rows[1], rows[7], rows[8], rows[501])
		}
	})
}
