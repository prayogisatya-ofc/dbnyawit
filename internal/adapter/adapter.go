// Package adapter defines what every database engine must provide. Services
// depend on these interfaces only, never on a concrete driver.
package adapter

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dbnyawit/internal/domain"
)

// Options tune how a pool is opened.
type Options struct {
	// FoundRows makes UPDATE report matched rather than changed rows, which
	// grid edits need to verify that exactly one row was hit.
	FoundRows bool
	// Dial replaces the TCP dialer (SSH tunnel).
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Sink receives the output of one unit, in server order.
type Sink interface {
	Columns(cols []domain.ResultColumn)
	// Row returns false when the sink will not store more rows.
	Row(cells []domain.Cell) bool
	EndResult()
	Affected(n int64)
	// Message severity is "info", "warning" or "error".
	Message(severity, text string, code, line int)
}

// RunRequest is one unit to execute on a pinned session.
type RunRequest struct {
	SQL  string
	Args []any
	// Abandon allows leaving the remaining rows unread once the sink is full.
	// It must be false when later work in the unit would be skipped.
	Abandon bool
	// OnAbandon stops the server side before the result is closed, so that
	// closing does not have to read every remaining row.
	OnAbandon func()
	// UseExec asks for the affected-row count of a statement without rows.
	UseExec   bool
	CellLimit int
}

type SessionState struct {
	Database string
	// InTransaction is nil when the server does not expose it.
	InTransaction *bool
	Warnings      []string
	SQLMode       string
}

type Adapter interface {
	Engine() domain.Engine
	Dialect
	Catalog
	Runner

	Open(p domain.Profile, password string, opt Options) (*sql.DB, error)
	Info(ctx context.Context, db *sql.DB, p domain.Profile) (domain.ServerInfo, error)
	MapError(err error) *domain.Error
}

// Dialect builds SQL text. Values always travel as parameters.
type Dialect interface {
	QuoteIdentifier(part string) (string, error)
	QuoteRef(ref domain.ObjectRef) (string, error)
	// Param returns the placeholder expression and driver argument for a
	// textual value compared with, or stored in, col. n is 1-based.
	Param(col domain.Column, text string, n int) (expr string, arg any, err error)
	// Comparable returns the expression to compare a column, or "" if the type
	// cannot be compared.
	Comparable(col domain.Column, quoted string) string
	// Collate returns what to add to one side when two text columns are compared
	// that the server would refuse to compare as they are, or "".
	Collate(a, b domain.Column) string
	Page(selectFrom, orderBy string, limit, offset int) string
	// Contains returns a LIKE pattern expression with escaping applied.
	Contains(quoted string, text string, n int) (string, any)
}

// Matchable reports whether the shown value of a column can be compared
// exactly. Floats and special types cannot.
func Matchable(d interface {
	Comparable(domain.Column, string) string
}, c domain.Column) bool {
	return c.Kind != domain.KindFloat && c.Kind != domain.KindJSON && c.Kind != domain.KindUnknown && c.BaseType != "xml" && d.Comparable(c, "x") != ""
}

type Catalog interface {
	Databases(ctx context.Context, db *sql.DB) ([]string, error)
	Schemas(ctx context.Context, db *sql.DB, database string) ([]string, error)
	Objects(ctx context.Context, db *sql.DB, database, schema string, kind domain.ObjectKind) ([]domain.Object, error)
	Structure(ctx context.Context, db *sql.DB, ref domain.ObjectRef) (*domain.Structure, error)
	// Relations lists the foreign keys that start or end in a database.
	Relations(ctx context.Context, db *sql.DB, database string) ([]domain.Relation, error)
	// Definition returns the DDL and a note about its origin or limits.
	Definition(ctx context.Context, db *sql.DB, ref domain.ObjectRef) (ddl, note string, err error)
}

type Runner interface {
	InitSession(ctx context.Context, c *sql.Conn, database string) error
	SetReadOnly(ctx context.Context, c *sql.Conn, on bool) error
	SessionID(ctx context.Context, c *sql.Conn) (string, error)
	// Interrupt asks the server to stop the running statement while keeping
	// the session. ErrUseContext means context cancellation does that.
	Interrupt(ctx context.Context, db *sql.DB, sessionID string) error
	Run(ctx context.Context, c *sql.Conn, req RunRequest, sink Sink) error
	State(ctx context.Context, c *sql.Conn) (SessionState, error)
	ConvertCell(v any, typ string, limit int) domain.Cell
	ResultColumn(ct *sql.ColumnType) domain.ResultColumn
}

var (
	ErrUseContext = errors.New("cancel through the context")
	// ErrAbandon is returned by Run when it stopped early because the sink was
	// full. The rows were not read to the end; this is not a failure.
	ErrAbandon = errors.New("remaining rows abandoned")
)

// TLSConfig builds the client configuration for a profile, or nil for plaintext.
func TLSConfig(p domain.Profile) (*tls.Config, error) {
	if p.TLSMode == domain.TLSDisabled {
		return nil, nil
	}
	c := &tls.Config{ServerName: p.TLSServerName, MinVersion: tls.VersionTLS12, InsecureSkipVerify: p.TLSMode == domain.TLSInsecure} //nolint:gosec // explicit per-profile exception
	if c.ServerName == "" {
		c.ServerName = p.Host
	}
	if p.TLSCompat != domain.TLSModern {
		for _, s := range tls.CipherSuites() {
			c.CipherSuites = append(c.CipherSuites, s.ID)
		}
		c.CipherSuites = append(c.CipherSuites, tls.TLS_RSA_WITH_AES_256_GCM_SHA384, tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_RSA_WITH_AES_128_CBC_SHA256, tls.TLS_RSA_WITH_AES_256_CBC_SHA, tls.TLS_RSA_WITH_AES_128_CBC_SHA)
	}
	if p.TLSCompat == domain.TLS10 {
		c.MinVersion = tls.VersionTLS10 //nolint:gosec // explicit per-profile exception
	}
	if p.TLSCAFile != "" {
		pem, err := os.ReadFile(p.TLSCAFile)
		if err != nil {
			return nil, domain.WrapError(domain.CodeTLS, err, "File sertifikat CA tidak bisa dibaca")
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, domain.NewError(domain.CodeTLS, "File CA itu tidak berisi sertifikat PEM")
		}
		c.RootCAs = pool
	}
	return c, nil
}

// MapCommon recognizes errors that are not engine specific; nil if unknown.
func MapCommon(err error) *domain.Error {
	var de *domain.Error
	if errors.As(err, &de) {
		return de
	}
	var (
		unk  x509.UnknownAuthorityError
		host x509.HostnameError
		inv  x509.CertificateInvalidError
		ne   net.Error
	)
	msg := err.Error()
	switch {
	case errors.Is(err, context.Canceled):
		return domain.WrapError(domain.CodeCancelled, err, "Dibatalkan")
	case errors.Is(err, context.DeadlineExceeded):
		return domain.WrapError(domain.CodeTimeout, err, "Kelamaan, jadi dihentikan")
	case errors.As(err, &unk) || strings.Contains(msg, "signed by unknown authority"):
		e := domain.WrapError(domain.CodeTLS, err, "Sertifikat server tidak ditandatangani otoritas yang dipercaya")
		e.Hint = "Pilih sertifikat CA yang menandatanganinya di tab SSL/TLS."
		return e
	case errors.As(err, &host) || strings.Contains(msg, "certificate is valid for") || strings.Contains(msg, "certificate is not valid for any names"):
		e := domain.WrapError(domain.CodeTLS, err, "Sertifikat server tidak cocok dengan nama host")
		e.Hint = "Isi nama server sesuai sertifikatnya di tab SSL/TLS."
		return e
	case errors.As(err, &inv) || strings.Contains(msg, "x509:"):
		return domain.WrapError(domain.CodeTLS, err, "Sertifikat server tidak valid: %s", tail(msg, "x509: "))
	case strings.Contains(msg, "tls: ") || strings.Contains(msg, "TLS Handshake failed"):
		e := domain.WrapError(domain.CodeTLS, err, "Negosiasi TLS gagal: %s", tail(msg, "tls: "))
		e.Hint = "Paling aman, update servernya. Kalau tidak bisa, pilih tingkat kompatibilitas untuk profil ini di tab SSL/TLS."
		return e
	case errors.As(err, &ne) && ne.Timeout():
		return domain.WrapError(domain.CodeTimeout, err, "Server tidak menjawab tepat waktu")
	case errors.As(err, &ne):
		return domain.WrapError(domain.CodeNetwork, err, "Server tidak bisa dihubungi: %s", tail(msg, ": "))
	}
	return nil
}

func tail(s, sep string) string {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[i+len(sep):]
	}
	return s
}

// Scanner reads rows generically.
type Scanner struct {
	vals, ptrs []any
	types      []string
}

func NewScanner(rows *sql.Rows, r Runner) (*Scanner, []domain.ResultColumn, error) {
	cts, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, err
	}
	s := &Scanner{vals: make([]any, len(cts)), ptrs: make([]any, len(cts)), types: make([]string, len(cts))}
	cols := make([]domain.ResultColumn, len(cts))
	for i, ct := range cts {
		s.ptrs[i] = &s.vals[i]
		s.types[i] = ct.DatabaseTypeName()
		cols[i] = r.ResultColumn(ct)
	}
	return s, cols, nil
}

func (s *Scanner) Scan(rows *sql.Rows, r Runner, limit int) ([]domain.Cell, error) {
	clear(s.vals)
	if err := rows.Scan(s.ptrs...); err != nil {
		return nil, err
	}
	out := make([]domain.Cell, len(s.vals))
	for i, v := range s.vals {
		out[i] = r.ConvertCell(v, s.types[i], limit)
	}
	return out, nil
}

// LimitText shortens text to limit bytes on a rune boundary; 0 means no limit.
func LimitText(s string, limit int) domain.Cell {
	c := domain.TextCell(s)
	if limit > 0 && len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		c.Text, c.Truncated = strings.Clone(s[:cut]), true
	}
	return c
}

// BinaryCell renders bytes as 0x hex; limit counts output characters.
func BinaryCell(b []byte, limit int) domain.Cell {
	c := domain.Cell{Size: len(b)}
	if limit > 0 && len(b)*2+2 > limit {
		b, c.Truncated = b[:(limit-2)/2], true
	}
	c.Text = "0x" + strings.ToUpper(hex.EncodeToString(b))
	return c
}

// BasicCell converts the driver-independent Go types.
func BasicCell(v any, limit int) (domain.Cell, bool) {
	switch x := v.(type) {
	case nil:
		return domain.NullCell(), true
	case int64:
		return domain.TextCell(strconv.FormatInt(x, 10)), true
	case uint64:
		return domain.TextCell(strconv.FormatUint(x, 10)), true
	case float32:
		return domain.TextCell(strconv.FormatFloat(float64(x), 'g', -1, 32)), true
	case float64:
		return domain.TextCell(strconv.FormatFloat(x, 'g', -1, 64)), true
	case bool:
		if x {
			return domain.TextCell("1"), true
		}
		return domain.TextCell("0"), true
	case string:
		return LimitText(x, limit), true
	}
	return domain.Cell{}, false
}

// FormatTime prints a time without inventing or dropping precision.
func FormatTime(t time.Time, layout string, trim bool) string {
	s := t.Format(layout)
	if trim && strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// ParseHex reads 0x-prefixed hex.
func ParseHex(s string) ([]byte, error) {
	h, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	if !ok {
		return nil, domain.NewError(domain.CodeValidation, "Nilai biner harus ditulis 0x lalu digit heksa")
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil, domain.NewError(domain.CodeValidation, "Nilai heksadesimal tidak valid")
	}
	return b, nil
}

// CheckIdentifier rejects names no engine accepts.
func CheckIdentifier(part string, maxLen int) error {
	if part == "" {
		return domain.NewError(domain.CodeValidation, "Ada nama yang kosong")
	}
	if !utf8.ValidString(part) || strings.ContainsRune(part, 0) || utf8.RuneCountInString(part) > maxLen {
		return domain.NewError(domain.CodeValidation, "Nama tidak valid")
	}
	return nil
}

// ValidateNumber checks numeric text before it is used as a parameter.
func ValidateNumber(kind domain.Kind, text string) error {
	t := strings.TrimSpace(text)
	ok := t != ""
	if kind == domain.KindFloat {
		_, err := strconv.ParseFloat(t, 64)
		ok = err == nil
	} else {
		digits, dot := 0, 0
		for i, r := range t {
			switch {
			case r >= '0' && r <= '9':
				digits++
			case r == '.' && kind == domain.KindDecimal:
				dot++
			case (r == '-' || r == '+') && i == 0:
			default:
				ok = false
			}
		}
		ok = ok && digits > 0 && dot <= 1
	}
	if !ok {
		return domain.NewError(domain.CodeValidation, "%q bukan nilai %s yang valid", text, kind)
	}
	return nil
}

// Strings runs a query returning one text column.
func Strings(ctx context.Context, db *sql.DB, q string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Placeholder errors shared by adapters.
func Unsupported(what string) error {
	return domain.NewError(domain.CodeUnsupported, "%s", fmt.Sprintf("%s tidak didukung server ini", what))
}
