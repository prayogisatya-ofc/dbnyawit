// Package mssql implements the adapter for Microsoft SQL Server. Catalog
// queries avoid features newer than SQL Server 2014.
package mssql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-sql/sqlexp"
	ms "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

type Adapter struct{ live sync.Map }

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Engine() domain.Engine { return domain.SQLServer }

type dialer func(ctx context.Context, network, addr string) (net.Conn, error)

func (d dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d(ctx, network, addr)
}

func (a *Adapter) Open(p domain.Profile, password string, opt adapter.Options) (*sql.DB, error) {
	t, err := adapter.TLSConfig(p)
	if err != nil {
		return nil, err
	}
	c := msdsn.Config{
		Host: p.Host, Port: uint64(p.Port), Database: p.Database, User: p.User, Password: password,
		AppName: "DBNyawit", Workstation: "DBNyawit", DisableRetry: true, NoTraceID: true,
		DialTimeout: time.Duration(p.ConnectTimeout) * time.Second, KeepAlive: 30 * time.Second, PacketSize: 4096,
		Protocols: []string{"tcp"}, Parameters: map[string]string{}, ProtocolParameters: map[string]any{},
		Encryption: msdsn.EncryptionDisabled,
	}
	if p.Instance != "" {
		c.Instance, c.Port, c.BrowserMessage = p.Instance, 0, msdsn.BrowserAllInstances // the driver asks the browser service
	}
	if t != nil {
		// See msdsn.SetupTLS: SQL Server expects one TCP segment per TDS package.
		t.DynamicRecordSizingDisabled = true
		c.Encryption, c.TLSConfig = msdsn.EncryptionRequired, t
		c.HostInCertificateProvided = p.TLSServerName != ""
		c.TrustServerCertificate = p.TLSMode == domain.TLSInsecure
	}
	conn := ms.NewConnectorConfig(c)
	dial := dialer((&net.Dialer{Timeout: c.DialTimeout, KeepAlive: c.KeepAlive}).DialContext)
	if opt.Dial != nil {
		dial = opt.Dial
	}
	conn.Dialer = watchDialer(dial)
	return sql.OpenDB(connector{conn, &a.live}), nil
}

func (a *Adapter) Info(ctx context.Context, db *sql.DB, p domain.Profile) (domain.ServerInfo, error) {
	in := domain.ServerInfo{Engine: domain.SQLServer, Encrypted: p.TLSMode != domain.TLSDisabled}
	var banner, level, edition string
	err := db.QueryRowContext(ctx, `SELECT CAST(SERVERPROPERTY('ProductVersion') AS nvarchar(128)), CAST(SERVERPROPERTY('ProductLevel') AS nvarchar(128)),
		CAST(SERVERPROPERTY('Edition') AS nvarchar(128)), @@VERSION, SUSER_SNAME(), DB_NAME()`).Scan(&in.Version, &level, &edition, &banner, &in.User, &in.Database)
	if err != nil {
		return in, err
	}
	in.Product, _, _ = strings.Cut(banner, " (")
	in.Product = strings.TrimSpace(in.Product + " " + level + ", " + edition)
	in.Capabilities = domain.Capabilities{Schemas: true, Dialect: domain.DialectTSQL, TransactionState: true, Routines: true}
	return in, nil
}

func (a *Adapter) MapError(err error) *domain.Error {
	if err == nil {
		return nil
	}
	var me ms.Error
	if errors.As(err, &me) {
		code := domain.CodeSQL
		switch me.Number {
		case 18456, 18452, 18470, 18486, 18487, 18488:
			code = domain.CodeAuth
		case 229, 230, 262, 297, 300, 371, 916, 4060, 15247, 15562:
			code = domain.CodePermission
		case 3906:
			code = domain.CodeReadOnly
		}
		e := domain.WrapError(code, err, "%s", me.Message)
		e.EngineCode, e.Line = int(me.Number), int(me.LineNo)
		e.Help = adapter.Explain(domain.DialectTSQL, e.EngineCode)
		return e
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "server does not support encryption"):
		return domain.WrapError(domain.CodeTLS, err, "Server tidak mendukung koneksi terenkripsi")
	case errors.Is(err, driver.ErrBadConn), errors.Is(err, sql.ErrConnDone), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return domain.WrapError(domain.CodeNetwork, err, "Koneksi ke server terputus")
	}
	if e := adapter.MapCommon(err); e != nil {
		return e
	}
	return domain.AsError(err)
}

// ---- dialect ----

func (a *Adapter) QuoteIdentifier(part string) (string, error) {
	if err := adapter.CheckIdentifier(part, 128); err != nil {
		return "", err
	}
	return "[" + strings.ReplaceAll(part, "]", "]]") + "]", nil
}

func (a *Adapter) QuoteRef(ref domain.ObjectRef) (string, error) {
	var out []string
	for _, p := range []string{ref.Database, ref.Schema, ref.Name} {
		q, err := a.QuoteIdentifier(p)
		if err != nil {
			return "", err
		}
		out = append(out, q)
	}
	return strings.Join(out, "."), nil
}

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (a *Adapter) Param(col domain.Column, text string, n int) (string, any, error) {
	ph := "@p" + strconv.Itoa(n)
	switch col.Kind {
	case domain.KindInteger, domain.KindDecimal, domain.KindFloat:
		if err := adapter.ValidateNumber(col.Kind, text); err != nil {
			return "", nil, err
		}
		return "CONVERT(" + col.Type + ", " + ph + ")", ms.VarChar(strings.TrimSpace(text)), nil
	case domain.KindBool:
		t := strings.ToLower(strings.TrimSpace(text))
		if t != "0" && t != "1" && t != "true" && t != "false" {
			return "", nil, domain.NewError(domain.CodeValidation, "%q bukan nilai bit yang valid (0 atau 1)", text)
		}
		return "CONVERT(bit, " + ph + ")", ms.VarChar(t), nil
	case domain.KindDate, domain.KindDateTime, domain.KindTime:
		// Style 121 does not depend on the login's language or DATEFORMAT.
		return "CONVERT(" + col.Type + ", " + ph + ", 121)", ms.VarChar(strings.TrimSpace(text)), nil
	case domain.KindUUID:
		return "CONVERT(uniqueidentifier, " + ph + ")", ms.VarChar(strings.TrimSpace(text)), nil
	case domain.KindBinary:
		b, err := adapter.ParseHex(text)
		return ph, b, err
	}
	switch col.BaseType {
	case "char", "varchar", "text":
		// nvarchar parameters would disable index seeks on varchar columns.
		if ascii(text) {
			return ph, ms.VarChar(text), nil
		}
	}
	return ph, text, nil
}

func (a *Adapter) Comparable(col domain.Column, quoted string) string {
	switch col.BaseType {
	case "text":
		return "CONVERT(varchar(max), " + quoted + ")"
	case "ntext", "xml":
		return "CONVERT(nvarchar(max), " + quoted + ")"
	case "image":
		return "CONVERT(varbinary(max), " + quoted + ")"
	case "geometry", "geography", "hierarchyid", "sql_variant":
		return ""
	}
	return quoted
}

func (a *Adapter) Collate(l, r domain.Column) string {
	if l.Collation == "" || r.Collation == "" || l.Collation == r.Collation {
		return ""
	}
	return " COLLATE DATABASE_DEFAULT"
}

func (a *Adapter) Page(selectFrom, orderBy string, limit, offset int) string {
	if orderBy == "" {
		orderBy = "(SELECT NULL)"
	}
	return fmt.Sprintf("%s ORDER BY %s OFFSET %d ROWS FETCH NEXT %d ROWS ONLY", selectFrom, orderBy, offset, limit)
}

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_", "[", "![")

func (a *Adapter) Contains(quoted, text string, n int) (string, any) {
	return fmt.Sprintf("CONVERT(nvarchar(max), %s) LIKE @p%d ESCAPE '!'", quoted, n), "%" + likeEscaper.Replace(text) + "%"
}

// CountBig marks that COUNT(*) would overflow at 2^31 rows.
func (a *Adapter) CountBig() {}

// ---- values ----

func kindOf(typ string) domain.Kind {
	switch strings.ToUpper(typ) {
	case "TINYINT", "SMALLINT", "INT", "BIGINT":
		return domain.KindInteger
	case "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		return domain.KindDecimal
	case "REAL", "FLOAT":
		return domain.KindFloat
	case "BIT":
		return domain.KindBool
	case "CHAR", "VARCHAR", "NCHAR", "NVARCHAR", "TEXT", "NTEXT", "XML", "SYSNAME":
		return domain.KindText
	case "BINARY", "VARBINARY", "IMAGE", "TIMESTAMP", "ROWVERSION":
		return domain.KindBinary
	case "DATETIME", "DATETIME2", "SMALLDATETIME", "DATETIMEOFFSET":
		return domain.KindDateTime
	case "DATE":
		return domain.KindDate
	case "TIME":
		return domain.KindTime
	case "UNIQUEIDENTIFIER":
		return domain.KindUUID
	case "JSON":
		return domain.KindJSON
	}
	return domain.KindUnknown
}

func (a *Adapter) ResultColumn(ct *sql.ColumnType) domain.ResultColumn {
	t := ct.DatabaseTypeName()
	return domain.ResultColumn{Name: ct.Name(), Type: strings.ToLower(t), Kind: kindOf(t)}
}

func (a *Adapter) ConvertCell(v any, typ string, limit int) domain.Cell {
	if f, ok := v.(float64); ok && typ == "REAL" {
		return domain.TextCell(strconv.FormatFloat(f, 'g', -1, 32))
	}
	if c, ok := adapter.BasicCell(v, limit); ok {
		return c
	}
	switch x := v.(type) {
	case time.Time:
		var s string
		switch typ {
		case "DATE":
			s = x.Format("2006-01-02")
		case "TIME":
			s = adapter.FormatTime(x, "15:04:05.0000000", true)
		case "SMALLDATETIME":
			s = x.Format("2006-01-02 15:04:05")
		case "DATETIME":
			s = x.Round(time.Millisecond).Format("2006-01-02 15:04:05.000")
		case "DATETIMEOFFSET":
			s = adapter.FormatTime(x, "2006-01-02 15:04:05.0000000", true) + x.Format(" -07:00")
		default:
			s = adapter.FormatTime(x, "2006-01-02 15:04:05.0000000", true)
		}
		return domain.TextCell(s)
	case []byte:
		switch typ {
		case "DECIMAL", "MONEY", "SMALLMONEY", "SQL_VARIANT":
			return adapter.LimitText(string(x), limit)
		case "UNIQUEIDENTIFIER":
			var u ms.UniqueIdentifier
			if u.Scan(x) == nil {
				return domain.TextCell(u.String())
			}
		}
		return adapter.BinaryCell(x, limit)
	}
	return adapter.LimitText(fmt.Sprint(v), limit)
}

// ---- sessions ----

func (a *Adapter) InitSession(ctx context.Context, c *sql.Conn, database string) error {
	if database == "" {
		return nil
	}
	q, err := a.QuoteIdentifier(database)
	if err != nil {
		return err
	}
	_, err = c.ExecContext(ctx, "USE "+q)
	return err
}

// SetReadOnly does nothing: SQL Server has no read-only session mode, so only
// the statement guard and the login's grants apply.
func (a *Adapter) SetReadOnly(context.Context, *sql.Conn, bool) error { return nil }

func (a *Adapter) SessionID(ctx context.Context, c *sql.Conn) (string, error) {
	var id string
	err := c.QueryRowContext(ctx, "SELECT CAST(@@SPID AS varchar(10))").Scan(&id)
	return id, err
}

// Interrupt is done by the driver: cancelling the context sends a TDS
// attention and keeps the session.
func (a *Adapter) Interrupt(context.Context, *sql.DB, string) error { return adapter.ErrUseContext }

func (a *Adapter) Run(ctx context.Context, c *sql.Conn, req adapter.RunRequest, sink adapter.Sink) error {
	msgs := &sqlexp.ReturnMessage{}
	rows, err := c.QueryContext(ctx, req.SQL, append([]any{msgs}, req.Args...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	alive, stop := a.aliveContext(ctx, c)
	defer stop()
	var first error
	for active := true; active; {
		switch m := msgs.Message(alive).(type) {
		case sqlexp.MsgNotice:
			if e, ok := m.Message.(ms.Error); ok {
				sink.Message("info", e.Message, int(e.Number), int(e.LineNo))
			} else {
				sink.Message("info", m.Message.String(), 0, 0)
			}
		case sqlexp.MsgError:
			if first == nil {
				first = m.Error
			} else if e := a.MapError(m.Error); e != nil {
				sink.Message("error", e.Message, e.EngineCode, e.Line)
			}
		case sqlexp.MsgRowsAffected:
			sink.Affected(m.Count)
		case sqlexp.MsgNextResultSet:
			active = rows.NextResultSet()
		case sqlexp.MsgNext:
			sc, cols, err := adapter.NewScanner(rows, a)
			if err != nil {
				return err
			}
			sink.Columns(cols)
			full := false
			for rows.Next() {
				if full {
					continue
				}
				cells, err := sc.Scan(rows, a, req.CellLimit)
				if err != nil {
					return err
				}
				if !sink.Row(cells) {
					full = true
					if req.Abandon {
						req.OnAbandon()
						return adapter.ErrAbandon
					}
				}
			}
			sink.EndResult()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil && alive.Err() != nil {
		return err // the connection died: more important than an earlier error
	}
	if first != nil {
		return first
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if alive.Err() != nil {
		return driver.ErrBadConn
	}
	return nil
}

func (a *Adapter) State(ctx context.Context, c *sql.Conn) (adapter.SessionState, error) {
	var s adapter.SessionState
	var n int
	if err := c.QueryRowContext(ctx, "SELECT DB_NAME(), @@TRANCOUNT").Scan(&s.Database, &n); err != nil {
		return s, err
	}
	in := n > 0
	s.InTransaction = &in
	return s, nil
}
