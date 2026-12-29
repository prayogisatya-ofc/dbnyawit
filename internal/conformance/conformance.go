// Package conformance checks an adapter against a live, non-production server.
// It creates and drops tables named dbn_poc_* in the profile's database.
package conformance

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/adapter/registry"
	"dbnyawit/internal/domain"
)

type Result struct {
	Name    string
	Err     error
	Detail  string
	Elapsed time.Duration
}

type resultSet struct {
	cols []domain.ResultColumn
	rows [][]domain.Cell
}

// Capture is a Sink that keeps everything up to Max rows per result.
type Capture struct {
	Max      int
	Sets     []*resultSet
	Counts   []int64
	Messages []string
}

func (c *Capture) Columns(cols []domain.ResultColumn) {
	c.Sets = append(c.Sets, &resultSet{cols: cols})
}
func (c *Capture) Row(cells []domain.Cell) bool {
	s := c.Sets[len(c.Sets)-1]
	s.rows = append(s.rows, cells)
	return c.Max == 0 || len(s.rows) < c.Max
}
func (c *Capture) EndResult()                             {}
func (c *Capture) Affected(n int64)                       { c.Counts = append(c.Counts, n) }
func (c *Capture) Message(sev, text string, code, ln int) { c.Messages = append(c.Messages, text) }

type env struct {
	a  adapter.Adapter
	db *sql.DB
	p  domain.Profile
	ms bool
}

func (e *env) q(name string) string {
	ref := domain.ObjectRef{Database: e.p.Database, Name: name}
	if e.ms {
		ref.Schema = "dbo"
	}
	s, _ := e.a.QuoteRef(ref)
	return s
}

func (e *env) run(ctx context.Context, c *sql.Conn, q string) (*Capture, error) {
	s := &Capture{}
	return s, e.a.Run(ctx, c, adapter.RunRequest{SQL: q}, s)
}

func (e *env) session(ctx context.Context) (*sql.Conn, error) {
	c, err := e.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return c, e.a.InitSession(ctx, c, e.p.Database)
}

func pick(ms bool, a, b string) string {
	if ms {
		return a
	}
	return b
}

// Run executes every check and never stops early.
func Run(ctx context.Context, p domain.Profile, password string) (domain.ServerInfo, []Result) {
	p.Normalize()
	var info domain.ServerInfo
	a, err := registry.For(p.Engine)
	if err != nil {
		return info, []Result{{Name: "engine", Err: err}}
	}
	db, err := a.Open(p, password, adapter.Options{})
	if err != nil {
		return info, []Result{{Name: "open", Err: a.MapError(err)}}
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	e := &env{a: a, db: db, p: p, ms: p.Engine == domain.SQLServer}
	var out []Result
	check := func(name string, f func(ctx context.Context) (string, error)) bool {
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		t := time.Now()
		d, err := f(cctx)
		if err != nil {
			err = a.MapError(err)
		}
		out = append(out, Result{Name: name, Err: err, Detail: d, Elapsed: time.Since(t)})
		return err == nil
	}
	if !check("connect and detect version", func(ctx context.Context) (string, error) {
		info, err = a.Info(ctx, db, p)
		return fmt.Sprintf("%s %s encrypted=%v", info.Product, info.Version, info.Encrypted), err
	}) {
		return info, out
	}
	check("metadata", e.metadata)
	check("type fidelity", e.types)
	check("parameterized write", e.params)
	check("transaction rollback and isolation", e.transaction)
	check("session affinity", e.affinity)
	check("cancel stops the server", e.cancel)
	check("multiple result sets in order", e.multi)
	check("pagination", e.paging)
	check("abandoned result keeps the session usable", e.abandon)
	return info, out
}

func (e *env) table(ctx context.Context, name, body string) (func(), error) {
	drop := func() {
		_, _ = e.db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE "+e.q(name))
	}
	drop()
	_, err := e.db.ExecContext(ctx, "CREATE TABLE "+e.q(name)+" ("+body+")")
	return drop, err
}

func (e *env) metadata(ctx context.Context) (string, error) {
	drop, err := e.table(ctx, "dbn_poc_meta", "a int NOT NULL, b varchar(20) NOT NULL DEFAULT 'x', c decimal(38,10) NULL, PRIMARY KEY (a, b)")
	if err != nil {
		return "", err
	}
	defer drop()
	ref := domain.ObjectRef{Database: e.p.Database, Name: "dbn_poc_meta", Kind: domain.ObjTable}
	if e.ms {
		ref.Schema = "dbo"
	}
	dbs, err := e.a.Databases(ctx, e.db)
	if err != nil {
		return "", err
	}
	objs, err := e.a.Objects(ctx, e.db, ref.Database, ref.Schema, domain.ObjTable)
	if err != nil {
		return "", err
	}
	found := false
	for _, o := range objs {
		found = found || o.Name == ref.Name
	}
	if !found {
		return "", fmt.Errorf("table not listed")
	}
	st, err := e.a.Structure(ctx, e.db, ref)
	if err != nil {
		return "", err
	}
	if len(st.Columns) != 3 || st.Columns[2].Type != "decimal(38,10)" || !st.Columns[2].Nullable || st.Columns[0].Nullable || strings.Join(st.RowIdentity(), ",") != "a,b" || st.Columns[1].Default == nil {
		return "", fmt.Errorf("wrong structure: %+v", st)
	}
	ddl, _, err := e.a.Definition(ctx, e.db, ref)
	if err != nil || !strings.Contains(ddl, "PRIMARY KEY") {
		return "", fmt.Errorf("definition: %v %q", err, ddl)
	}
	return fmt.Sprintf("%d databases, %d tables", len(dbs), len(objs)), nil
}

type fidelity struct{ typ, literal, want string }

func (e *env) types(ctx context.Context) (string, error) {
	uni := "Sawit 🌴 ñ 漢字 العربية"
	list := []fidelity{
		{"bigint", "9223372036854775807", "9223372036854775807"},
		{"bigint", "-9007199254740993", "-9007199254740993"},
		{"decimal(38,10)", "-1234567890123456789012345678.0123456789", "-1234567890123456789012345678.0123456789"},
		{"decimal(38,0)", "99999999999999999999999999999999999999", "99999999999999999999999999999999999999"},
		{"varchar(10)", "''", ""},
		{"varchar(10)", "NULL", "<NULL>"},
		{"date", "'0001-01-01'", "0001-01-01"},
	}
	if e.ms {
		list = append(list,
			fidelity{"nvarchar(100)", "N'" + uni + "'", uni},
			fidelity{"ntext", "N'" + uni + "'", uni},
			fidelity{"text", "'legacy text'", "legacy text"},
			fidelity{"nvarchar(max)", "REPLICATE(CONVERT(nvarchar(max), N'é'), 9000)", strings.Repeat("é", 9000)},
			fidelity{"varbinary(10)", "0x00FF10", "0x00FF10"},
			fidelity{"binary(4)", "0x01", "0x01000000"},
			fidelity{"image", "0xDEADBEEF", "0xDEADBEEF"},
			fidelity{"datetime2(7)", "'9999-12-31 23:59:59.9999999'", "9999-12-31 23:59:59.9999999"},
			fidelity{"datetime2(3)", "'2026-12-28 10:20:30.120'", "2026-12-28 10:20:30.12"},
			fidelity{"datetime", "'2026-12-28T10:20:30.997'", "2026-12-28 10:20:30.997"},
			fidelity{"smalldatetime", "'2026-12-28T10:20:00'", "2026-12-28 10:20:00"},
			fidelity{"datetimeoffset(7)", "'2026-12-28 10:20:30.1234567 +07:00'", "2026-12-28 10:20:30.1234567 +07:00"},
			fidelity{"time(7)", "'23:59:59.9999999'", "23:59:59.9999999"},
			fidelity{"money", "922337203685477.5807", "922337203685477.5807"},
			fidelity{"uniqueidentifier", "'6F9619FF-8B86-D011-B42D-00C04FC964FF'", "6F9619FF-8B86-D011-B42D-00C04FC964FF"},
			fidelity{"bit", "1", "1"}, fidelity{"real", "3.14", "3.14"}, fidelity{"float", "0.1", "0.1"},
			fidelity{"xml", "'<a>1</a>'", "<a>1</a>"},
			fidelity{"sql_variant", "CONVERT(decimal(10,3), 1.500)", "1.500"})
	} else {
		list = append(list,
			fidelity{"bigint unsigned", "18446744073709551615", "18446744073709551615"},
			fidelity{"decimal(65,30)", "12345678901234567890123456789012345.123456789012345678901234567890", "12345678901234567890123456789012345.123456789012345678901234567890"},
			fidelity{"varchar(100)", "'" + uni + "'", uni},
			fidelity{"longtext", "REPEAT('é', 9000)", strings.Repeat("é", 9000)},
			fidelity{"varbinary(10)", "x'00FF10'", "0x00FF10"},
			fidelity{"binary(4)", "x'01'", "0x01000000"},
			fidelity{"longblob", "x'DEADBEEF'", "0xDEADBEEF"},
			fidelity{"datetime(6)", "'2026-12-28 10:20:30.123456'", "2026-12-28 10:20:30.123456"},
			fidelity{"time(6)", "'-838:59:58.999999'", "-838:59:58.999999"},
			fidelity{"json", `'{"a": 9007199254740993}'`, `{"a": 9007199254740993}`},
			fidelity{"json", "'null'", "null"},
			fidelity{"bit(9)", "b'100000001'", "257"},
			fidelity{"float", "3.14", "3.14"}, fidelity{"double", "0.1", "0.1"},
			fidelity{"enum('a','b')", "'b'", "b"}, fidelity{"year", "2026", "2026"})
	}
	var defs, vals []string
	for i, f := range list {
		defs = append(defs, fmt.Sprintf("c%d %s NULL", i, f.typ))
		vals = append(vals, f.literal)
	}
	drop, err := e.table(ctx, "dbn_poc_types", strings.Join(defs, ", "))
	if err != nil {
		return "", err
	}
	defer drop()
	if _, err := e.db.ExecContext(ctx, "INSERT INTO "+e.q("dbn_poc_types")+" VALUES ("+strings.Join(vals, ", ")+")"); err != nil {
		return "", err
	}
	c, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close()
	verify := func(how string, row []domain.Cell) error {
		for i, f := range list {
			got := row[i].Text
			if row[i].Null {
				got = "<NULL>"
			}
			if got != f.want {
				return fmt.Errorf("%s: %s: got %.80q, want %.80q", how, f.typ, got, f.want)
			}
		}
		return nil
	}
	s, err := e.run(ctx, c, "SELECT * FROM "+e.q("dbn_poc_types"))
	if err != nil {
		return "", err
	}
	if err := verify("plain query", s.Sets[0].rows[0]); err != nil {
		return "", err
	}
	// Browsing uses parameters, which is a different wire protocol on MySQL.
	rows, err := c.QueryContext(ctx, "SELECT * FROM "+e.q("dbn_poc_types")+" WHERE 1 = "+pick(e.ms, "@p1", "?"), 1)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	sc, cols, err := adapter.NewScanner(rows, e.a)
	if err != nil {
		return "", err
	}
	for i, c := range cols {
		if c.Kind == domain.KindUnknown && list[i].typ != "sql_variant" {
			return "", fmt.Errorf("%s has unknown kind (%s)", list[i].typ, c.Type)
		}
	}
	if !rows.Next() {
		return "", fmt.Errorf("no row")
	}
	row, err := sc.Scan(rows, e.a, 0)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d types, both protocols", len(list)), verify("parameterized query", row)
}

func (e *env) params(ctx context.Context) (string, error) {
	drop, err := e.table(ctx, "dbn_poc_param", "id int PRIMARY KEY, v "+pick(e.ms, "nvarchar(200)", "varchar(200)"))
	if err != nil {
		return "", err
	}
	defer drop()
	evil := `'); DROP TABLE dbn_poc_param; -- \' " 🌴`
	if _, err := e.db.ExecContext(ctx, "INSERT INTO "+e.q("dbn_poc_param")+" VALUES ("+pick(e.ms, "@p1, @p2", "?, ?")+")", 1, evil); err != nil {
		return "", err
	}
	var got string
	if err := e.db.QueryRowContext(ctx, "SELECT v FROM "+e.q("dbn_poc_param")).Scan(&got); err != nil {
		return "", err
	}
	if got != evil {
		return "", fmt.Errorf("got %q", got)
	}
	return "", nil
}

func (e *env) transaction(ctx context.Context) (string, error) {
	drop, err := e.table(ctx, "dbn_poc_tx", "id int PRIMARY KEY")
	if err != nil {
		return "", err
	}
	defer drop()
	a, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer a.Close()
	if _, err := e.run(ctx, a, pick(e.ms, "BEGIN TRANSACTION", "START TRANSACTION")); err != nil {
		return "", err
	}
	if _, err := e.run(ctx, a, "INSERT INTO dbn_poc_tx VALUES (1)"); err != nil {
		return "", err
	}
	st, err := e.a.State(ctx, a)
	if err != nil {
		return "", err
	}
	detail := "transaction state not exposed by server"
	if st.InTransaction != nil {
		detail = "transaction state exposed"
		if !*st.InTransaction {
			return "", fmt.Errorf("server reports no open transaction")
		}
	}
	// Another session must not see the row (READPAST avoids blocking on SQL Server).
	n := -1
	if err := e.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+e.q("dbn_poc_tx")+pick(e.ms, " WITH (READPAST)", "")).Scan(&n); err != nil {
		return "", err
	}
	if n != 0 {
		return "", fmt.Errorf("uncommitted row visible to another session")
	}
	if _, err := e.run(ctx, a, "ROLLBACK"); err != nil {
		return "", err
	}
	if err := e.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+e.q("dbn_poc_tx")).Scan(&n); err != nil || n != 0 {
		return "", fmt.Errorf("rollback left %d rows: %v", n, err)
	}
	return detail, nil
}

func (e *env) affinity(ctx context.Context) (string, error) {
	c, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close()
	id, err := e.a.SessionID(ctx, c)
	if err != nil {
		return "", err
	}
	tmp := pick(e.ms, "#dbn_poc", "dbn_poc_tmp")
	for _, q := range []string{"CREATE " + pick(e.ms, "", "TEMPORARY ") + "TABLE " + tmp + " (a int)", "INSERT INTO " + tmp + " VALUES (7)"} {
		if _, err := e.run(ctx, c, q); err != nil {
			return "", err
		}
	}
	// Concurrent pool traffic must not steal the session.
	for range 5 {
		if err := e.db.PingContext(ctx); err != nil {
			return "", err
		}
	}
	s, err := e.run(ctx, c, "SELECT a FROM "+tmp)
	if err != nil {
		return "", err
	}
	id2, err := e.a.SessionID(ctx, c)
	if err != nil || id != id2 || s.Sets[0].rows[0][0].Text != "7" {
		return "", fmt.Errorf("session changed from %s to %s (%v)", id, id2, err)
	}
	return "session " + id, nil
}

func (e *env) cancel(ctx context.Context) (string, error) {
	c, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close()
	id, err := e.a.SessionID(ctx, c)
	if err != nil {
		return "", err
	}
	qctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := e.run(qctx, c, pick(e.ms, "WAITFOR DELAY '00:00:25'", "SELECT SLEEP(25)"))
		done <- err
	}()
	time.Sleep(500 * time.Millisecond)
	t := time.Now()
	if err := e.a.Interrupt(ctx, e.db, id); err == adapter.ErrUseContext {
		stop()
	} else if err != nil {
		return "", err
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return "", fmt.Errorf("statement still running 5 s after cancel")
	}
	took := time.Since(t)
	// The same session must survive, and be the same server session.
	id2, err := e.a.SessionID(ctx, c)
	if err != nil || id2 != id {
		return "", fmt.Errorf("session lost after cancel: %v", err)
	}
	return fmt.Sprintf("stopped in %d ms, session kept", took.Milliseconds()), nil
}

func (e *env) multi(ctx context.Context) (string, error) {
	c, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close()
	q := "PRINT 'before'; SELECT 1 AS a, 2 AS a; PRINT 'between'; SELECT 'x' AS b UNION ALL SELECT 'y'"
	if !e.ms {
		_, _ = c.ExecContext(ctx, "DROP PROCEDURE IF EXISTS dbn_poc_multi")
		if _, err := c.ExecContext(ctx, "CREATE PROCEDURE dbn_poc_multi() BEGIN SELECT 1 AS a, 2 AS a; SELECT 'x' AS b UNION ALL SELECT 'y'; END"); err != nil {
			return "", err
		}
		defer c.ExecContext(ctx, "DROP PROCEDURE dbn_poc_multi") //nolint:errcheck // cleanup
		q = "CALL dbn_poc_multi()"
	}
	s, err := e.run(ctx, c, q)
	if err != nil {
		return "", err
	}
	if len(s.Sets) != 2 || len(s.Sets[1].rows) != 2 || s.Sets[0].rows[0][1].Text != "2" || (e.ms && strings.Join(s.Messages, ",") != "before,between") {
		return "", fmt.Errorf("got %d result sets, messages %q", len(s.Sets), s.Messages)
	}
	return "duplicate column names kept by position", nil
}

func (e *env) paging(ctx context.Context) (string, error) {
	drop, err := e.table(ctx, "dbn_poc_page", "id int PRIMARY KEY")
	if err != nil {
		return "", err
	}
	defer drop()
	var v []string
	for i := range 25 {
		v = append(v, fmt.Sprintf("(%d)", i))
	}
	if _, err := e.db.ExecContext(ctx, "INSERT INTO "+e.q("dbn_poc_page")+" VALUES "+strings.Join(v, ",")); err != nil {
		return "", err
	}
	got, err := adapter.Strings(ctx, e.db, e.a.Page("SELECT id FROM "+e.q("dbn_poc_page"), "id", 10, 20))
	if err != nil || strings.Join(got, ",") != "20,21,22,23,24" {
		return "", fmt.Errorf("got %v %v", got, err)
	}
	return "", nil
}

func (e *env) abandon(ctx context.Context) (string, error) {
	c, err := e.session(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close()
	id, err := e.a.SessionID(ctx, c)
	if err != nil {
		return "", err
	}
	drop, err := e.table(ctx, "dbn_poc_big", "pad varchar(500)")
	if err != nil {
		return "", err
	}
	defer drop()
	if _, err := e.db.ExecContext(ctx, "INSERT INTO "+e.q("dbn_poc_big")+" VALUES "+strings.TrimSuffix(strings.Repeat("('"+strings.Repeat("x", 500)+"'),", 250), ",")); err != nil {
		return "", err
	}
	// 15 million rows of 1.5 kB: reading them all would take minutes.
	big := "SELECT a.pad, b.pad, c.pad FROM dbn_poc_big a CROSS JOIN dbn_poc_big b CROSS JOIN dbn_poc_big c"
	for range 5 {
		qctx, stop := context.WithCancel(ctx)
		s := &Capture{Max: 10}
		var t time.Time // from here on: MySQL 8 may need seconds of disk work before the first row
		err = e.a.Run(qctx, c, adapter.RunRequest{SQL: big, Abandon: true, CellLimit: 100, OnAbandon: func() {
			t = time.Now()
			if e.a.Interrupt(ctx, e.db, id) == adapter.ErrUseContext {
				stop()
			}
		}}, s)
		stop()
		if err != adapter.ErrAbandon || len(s.Sets[0].rows) != 10 {
			return "", fmt.Errorf("run: %v", err)
		}
		if d := time.Since(t); d > 8*time.Second {
			return "", fmt.Errorf("abandoning took %v", d)
		}
		if id2, err := e.a.SessionID(ctx, c); err != nil || id2 != id {
			return "", fmt.Errorf("session after abandon: %v", err)
		}
	}
	return "", nil
}
