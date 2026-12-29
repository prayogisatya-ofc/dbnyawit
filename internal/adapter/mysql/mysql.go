// Package mysql implements the adapter for MySQL and MariaDB. The two are told
// apart by the server version, never by the profile label.
package mysql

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
	"time"

	my "github.com/go-sql-driver/mysql"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

type Adapter struct{ engine domain.Engine }

func New(e domain.Engine) *Adapter { return &Adapter{engine: e} }

func (a *Adapter) Engine() domain.Engine { return a.engine }

type quiet struct{}

func (quiet) Print(...any) {}

func (a *Adapter) Open(p domain.Profile, password string, opt adapter.Options) (*sql.DB, error) {
	c := my.NewConfig()
	c.User, c.Passwd, c.DBName = p.User, password, p.Database
	c.Net, c.Addr = "tcp", net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	c.Timeout = time.Duration(p.ConnectTimeout) * time.Second
	c.Logger = quiet{}
	c.ClientFoundRows = opt.FoundRows
	c.ConnectionAttributes = "program_name:DBNyawit"
	c.DialFunc = opt.Dial
	t, err := adapter.TLSConfig(p)
	if err != nil {
		return nil, err
	}
	c.TLS = t
	if err := c.Apply(my.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}
	conn, err := my.NewConnector(c)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(conn), nil
}

func isMaria(version string) bool { return strings.Contains(strings.ToLower(version), "mariadb") }

func (a *Adapter) Info(ctx context.Context, db *sql.DB, p domain.Profile) (domain.ServerInfo, error) {
	var in domain.ServerInfo
	var cur sql.NullString
	var comment, name string
	if err := db.QueryRowContext(ctx, "SELECT VERSION(), @@version_comment, CURRENT_USER(), DATABASE()").Scan(&in.Version, &comment, &in.User, &cur); err != nil {
		return in, err
	}
	in.Database = cur.String
	in.Engine, in.Product = domain.MySQL, "MySQL"
	if isMaria(in.Version) || isMaria(comment) {
		in.Engine, in.Product = domain.MariaDB, "MariaDB"
	}
	if err := db.QueryRowContext(ctx, "SHOW SESSION STATUS LIKE 'Ssl_cipher'").Scan(&name, &in.Cipher); err == nil {
		in.Encrypted = in.Cipher != ""
	}
	in.Capabilities = domain.Capabilities{Dialect: domain.DialectMySQL, ServerReadOnly: true, Routines: true,
		TransactionState: in.Engine == domain.MariaDB}
	return in, nil
}

func (a *Adapter) MapError(err error) *domain.Error {
	if err == nil {
		return nil
	}
	var me *my.MySQLError
	if errors.As(err, &me) {
		code := domain.CodeSQL
		switch me.Number {
		case 1045, 1698, 1862:
			code = domain.CodeAuth
		case 1044, 1142, 1143, 1227, 1370, 1410, 1419:
			code = domain.CodePermission
		case 1317:
			code = domain.CodeCancelled
		case 3024, 1969:
			code = domain.CodeTimeout
		case 1792:
			code = domain.CodeReadOnly
		case 1053, 1077, 1079:
			code = domain.CodeNetwork
		}
		e := domain.WrapError(code, err, "%s", me.Message)
		e.EngineCode, e.SQLState = int(me.Number), strings.Trim(string(me.SQLState[:]), "\x00")
		e.Help = adapter.Explain(domain.DialectMySQL, e.EngineCode)
		return e
	}
	switch {
	case errors.Is(err, my.ErrNoTLS):
		e := domain.WrapError(domain.CodeTLS, err, "Server tidak mendukung koneksi terenkripsi")
		e.Hint = "Nyalakan TLS di server, atau matikan enkripsi untuk profil ini."
		return e
	case errors.Is(err, my.ErrInvalidConn), errors.Is(err, driver.ErrBadConn), errors.Is(err, sql.ErrConnDone),
		errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return domain.WrapError(domain.CodeNetwork, err, "Koneksi ke server terputus")
	case errors.Is(err, my.ErrPktTooLarge):
		return domain.WrapError(domain.CodeSQL, err, "Perintahnya lebih besar dari max_allowed_packet di server")
	}
	if e := adapter.MapCommon(err); e != nil {
		return e
	}
	return domain.AsError(err)
}

// ---- dialect ----

func (a *Adapter) QuoteIdentifier(part string) (string, error) {
	if err := adapter.CheckIdentifier(part, 64); err != nil {
		return "", err
	}
	return "`" + strings.ReplaceAll(part, "`", "``") + "`", nil
}

func (a *Adapter) QuoteRef(ref domain.ObjectRef) (string, error) {
	d, err := a.QuoteIdentifier(ref.Database)
	if err != nil {
		return "", err
	}
	n, err := a.QuoteIdentifier(ref.Name)
	return d + "." + n, err
}

func (a *Adapter) Param(col domain.Column, text string, _ int) (string, any, error) {
	switch col.Kind {
	case domain.KindInteger:
		if err := adapter.ValidateNumber(col.Kind, text); err != nil {
			return "", nil, err
		}
		t := strings.TrimSpace(text)
		if i, err := strconv.ParseInt(t, 10, 64); err == nil {
			return "?", i, nil
		}
		u, err := strconv.ParseUint(t, 10, 64)
		if err != nil {
			return "", nil, domain.NewError(domain.CodeValidation, "%q di luar jangkauan", text)
		}
		return "?", u, nil
	case domain.KindDecimal:
		if err := adapter.ValidateNumber(col.Kind, text); err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("CAST(? AS DECIMAL(%d,%d))", max(col.Prec, 1), col.Scale), strings.TrimSpace(text), nil
	case domain.KindFloat:
		if err := adapter.ValidateNumber(col.Kind, text); err != nil {
			return "", nil, err
		}
		f, _ := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return "?", f, nil
	case domain.KindBinary:
		b, err := adapter.ParseHex(text)
		return "?", b, err
	}
	return "?", text, nil
}

func (a *Adapter) Comparable(col domain.Column, quoted string) string {
	switch col.BaseType {
	case "json":
		return "CAST(" + quoted + " AS CHAR)"
	case "geometry", "point", "linestring", "polygon", "multipoint", "multilinestring", "multipolygon", "geometrycollection", "geomcollection", "vector":
		return ""
	}
	return quoted
}

// Collate only acts within one character set. The server converts between a
// Unicode and another character set by itself.
func (a *Adapter) Collate(l, r domain.Column) string {
	set := func(c domain.Column) string { s, _, _ := strings.Cut(c.Collation, "_"); return s }
	if l.Collation == "" || l.Collation == r.Collation || set(l) != set(r) {
		return ""
	}
	return " COLLATE " + r.Collation
}

func (a *Adapter) Page(selectFrom, orderBy string, limit, offset int) string {
	if orderBy != "" {
		selectFrom += " ORDER BY " + orderBy
	}
	return fmt.Sprintf("%s LIMIT %d OFFSET %d", selectFrom, limit, offset)
}

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (a *Adapter) Contains(quoted, text string, _ int) (string, any) {
	return "CAST(" + quoted + " AS CHAR) LIKE ? ESCAPE '!'", "%" + likeEscaper.Replace(text) + "%"
}

// ---- values ----

func kindOf(typ string) domain.Kind {
	t := strings.TrimPrefix(strings.ToUpper(typ), "UNSIGNED ")
	switch t {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT", "YEAR", "BIT":
		return domain.KindInteger
	case "DECIMAL":
		return domain.KindDecimal
	case "FLOAT", "DOUBLE":
		return domain.KindFloat
	case "JSON":
		return domain.KindJSON
	case "DATE":
		return domain.KindDate
	case "DATETIME", "TIMESTAMP":
		return domain.KindDateTime
	case "TIME":
		return domain.KindTime
	case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "GEOMETRY", "VECTOR",
		"POINT", "LINESTRING", "POLYGON", "MULTIPOINT", "MULTILINESTRING", "MULTIPOLYGON", "GEOMETRYCOLLECTION", "GEOMCOLLECTION":
		return domain.KindBinary
	case "CHAR", "VARCHAR", "TINYTEXT", "TEXT", "MEDIUMTEXT", "LONGTEXT", "ENUM", "SET", "INET4", "INET6":
		return domain.KindText
	case "UUID":
		return domain.KindUUID
	}
	return domain.KindUnknown
}

func (a *Adapter) ResultColumn(ct *sql.ColumnType) domain.ResultColumn {
	t := ct.DatabaseTypeName()
	return domain.ResultColumn{Name: ct.Name(), Type: strings.ToLower(t), Kind: kindOf(t)}
}

func (a *Adapter) ConvertCell(v any, typ string, limit int) domain.Cell {
	if c, ok := adapter.BasicCell(v, limit); ok {
		return c
	}
	b, ok := v.([]byte)
	if !ok {
		return adapter.LimitText(fmt.Sprint(v), limit)
	}
	if typ == "BIT" && len(b) <= 8 {
		var n uint64
		for _, x := range b {
			n = n<<8 | uint64(x)
		}
		return domain.TextCell(strconv.FormatUint(n, 10))
	}
	if kindOf(typ) == domain.KindBinary {
		return adapter.BinaryCell(b, limit)
	}
	return adapter.LimitText(string(b), limit)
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

func (a *Adapter) SetReadOnly(ctx context.Context, c *sql.Conn, on bool) error {
	mode := "WRITE"
	if on {
		mode = "ONLY"
	}
	_, err := c.ExecContext(ctx, "SET SESSION TRANSACTION READ "+mode)
	return err
}

func (a *Adapter) SessionID(ctx context.Context, c *sql.Conn) (string, error) {
	var id string
	err := c.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&id)
	return id, err
}

func (a *Adapter) Interrupt(ctx context.Context, db *sql.DB, id string) error {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, fmt.Sprintf("KILL QUERY %d", n))
	return err
}

func (a *Adapter) Run(ctx context.Context, c *sql.Conn, req adapter.RunRequest, sink adapter.Sink) error {
	if req.UseExec {
		r, err := c.ExecContext(ctx, req.SQL, req.Args...)
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err == nil {
			sink.Affected(n)
		}
		return nil
	}
	rows, err := c.QueryContext(ctx, req.SQL, req.Args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for {
		sc, cols, err := adapter.NewScanner(rows, a)
		if err != nil {
			return err
		}
		if len(cols) > 0 {
			sink.Columns(cols)
			full := false
			for rows.Next() {
				if full {
					continue // drain: later results of this unit still matter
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
		if err := rows.Err(); err != nil {
			return err
		}
		if !rows.NextResultSet() {
			return rows.Err()
		}
	}
}

func (a *Adapter) State(ctx context.Context, c *sql.Conn) (adapter.SessionState, error) {
	var s adapter.SessionState
	// Warnings first: any other statement clears them.
	if rows, err := c.QueryContext(ctx, "SHOW WARNINGS LIMIT 20"); err == nil {
		for rows.Next() {
			var level, msg string
			var code int
			if rows.Scan(&level, &code, &msg) == nil && level != "Error" {
				s.Warnings = append(s.Warnings, fmt.Sprintf("%s %d: %s", level, code, msg))
			}
		}
		rows.Close()
	}
	var db sql.NullString
	if err := c.QueryRowContext(ctx, "SELECT DATABASE(), @@sql_mode").Scan(&db, &s.SQLMode); err != nil {
		return s, err
	}
	s.Database = db.String
	var in int
	if err := c.QueryRowContext(ctx, "SELECT @@in_transaction").Scan(&in); err == nil { // MariaDB only
		b := in == 1
		s.InTransaction = &b
	}
	return s, nil
}
