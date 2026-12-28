// Package admin reads server information for display: sessions and estimated
// execution plans. It never changes anything on the server.
package admin

import (
	"context"
	"database/sql"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlscript"
)

type Table struct {
	Columns []domain.ResultColumn `json:"columns"`
	Rows    [][]domain.Cell       `json:"rows"`
	Note    string                `json:"note"`
}

const maxRows = 2000

const mssqlSessions = `SELECT s.session_id AS [Session], s.login_name AS [Login], s.host_name AS [Client], s.program_name AS [Program], DB_NAME(COALESCE(r.database_id, p.dbid)) AS [Database],
	COALESCE(r.status, s.status) AS [Status], r.command AS [Command], CONVERT(decimal(18,1), r.total_elapsed_time / 1000.0) AS [Running s], NULLIF(r.blocking_session_id, 0) AS [Blocked by],
	r.wait_type AS [Wait], s.open_transaction_count AS [Open tx], CONVERT(nvarchar(1000), t.text) AS [SQL]
	FROM sys.dm_exec_sessions s LEFT JOIN sys.dm_exec_requests r ON r.session_id = s.session_id
	LEFT JOIN sys.sysprocesses p ON p.spid = s.session_id AND p.ecid = 0
	OUTER APPLY sys.dm_exec_sql_text(r.sql_handle) t WHERE s.is_user_process = 1 ORDER BY s.session_id`

// Sessions lists what the login may see.
func Sessions(ctx context.Context, c *connection.Conn) (Table, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := c.DB.Conn(ctx)
	if err != nil {
		return Table{}, c.Adapter.MapError(err)
	}
	defer conn.Close()
	q, note := "SHOW FULL PROCESSLIST", "Without the PROCESS privilege only your own sessions are listed. Time is in seconds."
	if c.Profile.Engine.Dialect() == domain.DialectTSQL {
		q, note = mssqlSessions, "Without the VIEW SERVER STATE permission only your own session is listed."
	}
	r, err := conn.QueryContext(ctx, q)
	if err != nil {
		return Table{}, c.Adapter.MapError(err)
	}
	defer r.Close()
	t, err := read(c, r)
	t.Note = note
	return t, err
}

func read(c *connection.Conn, r *sql.Rows) (Table, error) {
	t := Table{Rows: [][]domain.Cell{}}
	sc, cols, err := adapter.NewScanner(r, c.Adapter)
	if err != nil {
		return t, c.Adapter.MapError(err)
	}
	t.Columns = cols
	for r.Next() && len(t.Rows) < maxRows {
		cells, err := sc.Scan(r, c.Adapter, 4000)
		if err != nil {
			return t, c.Adapter.MapError(err)
		}
		t.Rows = append(t.Rows, cells)
	}
	if err := r.Err(); err != nil {
		return t, c.Adapter.MapError(err)
	}
	return t, nil
}

var explainable = map[string]bool{"SELECT": true, "WITH": true, "INSERT": true, "UPDATE": true, "DELETE": true, "REPLACE": true, "MERGE": true, "TABLE": true, "VALUES": true}

// Explain returns the estimated plan of one statement without running it.
func Explain(ctx context.Context, c *connection.Conn, database, text string, cursor int) (Table, error) {
	d := c.Profile.Engine.Dialect()
	u, err := sqlscript.Locate(text, d, sqlscript.UTF16ToByte(text, cursor))
	if err != nil {
		return Table{}, err
	}
	i := sqlscript.Classify(u.Text, d)
	// EXPLAIN ANALYZE and version comments would execute the statement.
	if d == domain.DialectMySQL && (i.Class == sqlscript.Unknown || !explainable[i.Verb]) {
		return Table{}, domain.NewError(domain.CodeUnsupported, "Only SELECT, INSERT, UPDATE, DELETE and REPLACE have an estimated plan")
	}
	if c.ReadOnly() && !i.AllowedReadOnly() {
		return Table{}, domain.NewError(domain.CodeReadOnly, "%s is read-only, so only plans of reading statements are available", c.Profile.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	conn, err := c.DB.Conn(ctx)
	if err != nil {
		return Table{}, c.Adapter.MapError(err)
	}
	defer connection.Discard(conn)
	if err := c.Adapter.InitSession(ctx, conn, database); err != nil {
		return Table{}, c.Adapter.MapError(err)
	}
	q := "EXPLAIN " + u.Text
	if d == domain.DialectTSQL {
		// With SHOWPLAN on, the server compiles batches but runs nothing.
		if _, err := conn.ExecContext(ctx, "SET SHOWPLAN_ALL ON"); err != nil {
			return Table{}, c.Adapter.MapError(err)
		}
		q = u.Text
	}
	r, err := conn.QueryContext(ctx, q)
	if err != nil {
		return Table{}, c.Adapter.MapError(err)
	}
	defer r.Close()
	t, err := read(c, r)
	if err != nil {
		return t, err
	}
	t.Note = "Estimated plan. The statement was not run."
	if d == domain.DialectTSQL {
		keep := map[string]bool{"StmtText": true, "EstimateRows": true, "EstimateIO": true, "EstimateCPU": true, "TotalSubtreeCost": true, "Warnings": true, "Argument": true}
		t = pick(t, keep)
	}
	return t, nil
}

func pick(t Table, keep map[string]bool) Table {
	out := Table{Note: t.Note, Rows: make([][]domain.Cell, len(t.Rows))}
	for i, c := range t.Columns {
		if !keep[c.Name] {
			continue
		}
		out.Columns = append(out.Columns, c)
		for k, r := range t.Rows {
			out.Rows[k] = append(out.Rows[k], r[i])
		}
	}
	return out
}
