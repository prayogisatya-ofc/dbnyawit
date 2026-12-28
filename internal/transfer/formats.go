package transfer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
)

func itoa(n int) string { return strconv.Itoa(n) }

// ---- JSON ----

// jsonWriter writes an array of objects. Numbers that a double cannot hold
// exactly are written as strings, so that no reader rounds them.
type jsonWriter struct {
	w     *bufio.Writer
	names []string
	kinds []domain.Kind
	any   bool
}

func quoteJSON(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func newJSON(w io.Writer, cols []domain.ResultColumn) *jsonWriter {
	j := &jsonWriter{w: bufio.NewWriterSize(w, 256<<10)}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = c.Name
		j.kinds = append(j.kinds, c.Kind)
	}
	for _, n := range unique(names) {
		j.names = append(j.names, quoteJSON(n))
	}
	_, _ = j.w.WriteString("[")
	return j
}

// digits counts significant digits, or 99 when s is not a plain number.
func digits(s string) int {
	n, lead := 0, true
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			if r != '0' {
				lead = false
			}
			if !lead {
				n++
			}
		case r == '.' || (r == '-' && i == 0):
		default:
			return 99
		}
	}
	return n
}

func (j *jsonWriter) Row(cells []domain.Cell) error {
	if j.any {
		_, _ = j.w.WriteString(",")
	}
	j.any = true
	_, _ = j.w.WriteString("\n{")
	for i, c := range cells {
		if i > 0 {
			_, _ = j.w.WriteString(", ")
		}
		_, _ = j.w.WriteString(j.names[i] + ": ")
		v := quoteJSON(c.Text)
		switch k := j.kinds[i]; {
		case c.Null:
			v = "null"
		case k == domain.KindBool && (c.Text == "0" || c.Text == "1"):
			v = strconv.FormatBool(c.Text == "1")
		case (k == domain.KindInteger || k == domain.KindDecimal) && digits(c.Text) <= 15 && json.Valid([]byte(c.Text)),
			k == domain.KindFloat && json.Valid([]byte(c.Text)),
			k == domain.KindJSON && !c.Truncated && json.Valid([]byte(c.Text)):
			v = c.Text
		}
		_, _ = j.w.WriteString(v)
	}
	_, err := j.w.WriteString("}")
	return err
}

func (j *jsonWriter) Close() error {
	_, _ = j.w.WriteString("\n]\n")
	return j.w.Flush()
}

// ---- SQL ----

// Target is the table a SQL export recreates.
type Target struct {
	TSQL    bool
	Name    string // quoted, without the database
	DDL     string
	Columns []domain.Column
	Quote   func(string) (string, error)
}

// NewTarget reads what a SQL export of a table needs.
func NewTarget(ctx context.Context, c *connection.Conn, st *domain.Structure) (*Target, error) {
	ddl, _, err := c.Adapter.Definition(ctx, c.DB, st.Ref)
	if err != nil {
		return nil, c.Adapter.MapError(err)
	}
	t := &Target{TSQL: c.Profile.Engine.Dialect() == domain.DialectTSQL, DDL: ddl, Columns: st.Columns, Quote: c.Adapter.QuoteIdentifier}
	if t.Name, err = t.Quote(st.Ref.Name); err != nil {
		return nil, err
	}
	if t.TSQL {
		s, err := t.Quote(st.Ref.Schema)
		if err != nil {
			return nil, err
		}
		t.Name = s + "." + t.Name
	}
	return t, nil
}

type sqlWriter struct {
	w     *bufio.Writer
	t     *Target
	use   []int // positions of the exported columns
	head  string
	ident bool
	rows  int
	size  int
}

func newSQL(w io.Writer, cols []domain.ResultColumn, o Options, t *Target, st *Status) (*sqlWriter, error) {
	if !o.Structure && !o.Data {
		return nil, domain.NewError(domain.CodeValidation, "Choose structure, data or both")
	}
	s := &sqlWriter{w: bufio.NewWriterSize(w, 256<<10), t: t}
	var names, skipped []string
	for i, c := range t.Columns {
		if c.Identity {
			s.ident = t.TSQL
		} else if why := c.Lock(); why != "" {
			skipped = append(skipped, c.Name+" "+why)
			continue
		}
		q, err := t.Quote(c.Name)
		if err != nil {
			return nil, err
		}
		s.use, names = append(s.use, i), append(names, q)
	}
	s.head = "INSERT INTO " + t.Name + " (" + strings.Join(names, ", ") + ") VALUES\n"
	put := func(x string) { _, _ = s.w.WriteString(x) }
	put("-- " + strings.ReplaceAll(t.Name, "\n", " ") + ", exported by DBNyawit. Triggers, permissions and other tables are not included.\n")
	if len(skipped) > 0 && o.Data {
		put("-- Columns without data: " + strings.ReplaceAll(strings.Join(skipped, "; "), "\n", " ") + "\n")
		st.Notes = append(st.Notes, "Columns without data: "+strings.Join(skipped, "; "))
	}
	if !t.TSQL {
		put("SET NAMES utf8mb4;\nSET SESSION sql_mode = CONCAT(REPLACE(@@SESSION.sql_mode, 'NO_BACKSLASH_ESCAPES', ''), ',NO_AUTO_VALUE_ON_ZERO');\n")
	}
	if o.Structure {
		put(strings.TrimRight(strings.TrimSpace(t.DDL), ";") + s.end())
	}
	if o.Data && cols != nil && s.ident {
		put("SET IDENTITY_INSERT " + t.Name + " ON" + s.end())
	} else {
		s.ident = false
	}
	return s, nil
}

// Copy renders loaded rows as text for the clipboard: csv, json or insert.
// t is needed for insert only; its columns match cols by position.
func Copy(cols []domain.ResultColumn, rows [][]domain.Cell, format string, t *Target) (string, error) {
	var b bytes.Buffer
	var w rowWriter
	var err error
	if format == "insert" {
		s := &sqlWriter{w: bufio.NewWriter(&b), t: t}
		var names []string
		for i, c := range t.Columns {
			if !c.Identity && c.Lock() != "" {
				continue
			}
			q, err := t.Quote(c.Name)
			if err != nil {
				return "", err
			}
			s.use, names = append(s.use, i), append(names, q)
		}
		s.head = "INSERT INTO " + t.Name + " (" + strings.Join(names, ", ") + ") VALUES\n"
		w = s
	} else if w, err = newWriter(&b, cols, Options{Format: format, Header: true, Raw: true}, nil, &Status{}); err != nil {
		return "", err
	}
	for _, r := range rows {
		for i, c := range r {
			if c.Truncated {
				return "", domain.NewError(domain.CodeUnsupported, "%s holds a value that was not loaded completely. Export the table instead.", cols[i].Name)
			}
		}
		if err := w.Row(r); err != nil {
			return "", err
		}
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (s *sqlWriter) end() string {
	if s.t.TSQL {
		return ";\nGO\n"
	}
	return ";\n"
}

func (s *sqlWriter) literal(c domain.Column, v domain.Cell) string {
	if v.Null {
		return "NULL"
	}
	switch c.Kind {
	case domain.KindInteger, domain.KindDecimal, domain.KindBool:
		return v.Text
	case domain.KindFloat:
		if s.t.TSQL && !strings.ContainsAny(v.Text, "eE") {
			return v.Text + "e0"
		}
		return v.Text
	case domain.KindBinary:
		if v.Text == "0x" && !s.t.TSQL {
			return "''"
		}
		return v.Text
	}
	x := strings.ReplaceAll(v.Text, "'", "''")
	if s.t.TSQL {
		if c.Kind == domain.KindDateTime {
			x = strings.Replace(x, " ", "T", 1) // independent of the login's date format
		}
		return "N'" + x + "'"
	}
	return "'" + strings.NewReplacer(`\`, `\\`, "\x00", `\0`, "\x1a", `\Z`).Replace(x) + "'"
}

func (s *sqlWriter) Row(cells []domain.Cell) error {
	put := func(x string) { n, _ := s.w.WriteString(x); s.size += n }
	if s.rows == 0 {
		put(s.head)
	} else {
		put(",\n")
	}
	put("(")
	for i, k := range s.use {
		if i > 0 {
			put(", ")
		}
		put(s.literal(s.t.Columns[k], cells[k]))
	}
	put(")")
	if s.rows++; s.rows == 200 || s.size > 512<<10 {
		s.flush()
	}
	return nil
}

func (s *sqlWriter) flush() {
	if s.rows > 0 {
		_, _ = s.w.WriteString(s.end())
	}
	s.rows, s.size = 0, 0
}

func (s *sqlWriter) Close() error {
	s.flush()
	if s.ident {
		_, _ = s.w.WriteString("SET IDENTITY_INSERT " + s.t.Name + " OFF" + s.end())
	}
	return s.w.Flush()
}
