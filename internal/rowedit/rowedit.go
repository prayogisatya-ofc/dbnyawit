// Package rowedit turns pending grid changes into parameterized statements
// and applies them as one transaction. Every updated or deleted row must be
// identified by a unique key and must still hold the values the user saw.
package rowedit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
)

const MaxChanges = 500

type Kind string

const (
	Insert Kind = "insert"
	Update Kind = "update"
	Delete Kind = "delete"
)

// Value is a column with its text; nil is SQL NULL.
type Value struct {
	Column string  `json:"column"`
	Text   *string `json:"text"`
}

type Change struct {
	Kind Kind `json:"kind"`
	// Original holds the values the user saw. It must contain the whole key;
	// values that were shown shortened are left out.
	Original []Value `json:"original"`
	Set      []Value `json:"set"`
}

type Request struct {
	Ref     domain.ObjectRef `json:"ref"`
	Changes []Change         `json:"changes"`
}

type Preview struct {
	Token    string   `json:"token"`
	Target   string   `json:"target"`
	SQL      []string `json:"sql"` // readable form; values are really sent as parameters
	Warnings []string `json:"warnings"`
}

type statement struct {
	sql, check, show string
	args, checkArgs  []any
}

type builder struct {
	a    adapter.Adapter
	ms   bool
	args []any
}

func (b *builder) quote(name string) (string, error) { return b.a.QuoteIdentifier(name) }

func (b *builder) param(c domain.Column, text string) (string, error) {
	e, arg, err := b.a.Param(c, text, len(b.args)+1)
	if err != nil {
		return "", domain.NewError(domain.CodeValidation, "%s: %s", c.Name, domain.AsError(err).Message)
	}
	b.args = append(b.args, arg)
	return e, nil
}

func (b *builder) literal(c domain.Column, v *string) string {
	if v == nil {
		return "NULL"
	}
	s := *v
	if utf8.RuneCountInString(s) > 200 {
		s = string([]rune(s)[:200]) + "…"
	}
	switch c.Kind {
	case domain.KindInteger, domain.KindDecimal, domain.KindFloat, domain.KindBool, domain.KindBinary:
		return s
	}
	s = strings.ReplaceAll(s, "'", "''")
	if b.ms {
		return "N'" + s + "'"
	}
	return "'" + strings.ReplaceAll(s, `\`, `\\`) + "'"
}

// checked reports whether the original value of a column can be compared
// exactly. Floats and special types are left out: the key still identifies
// the row.
func checked(c domain.Column) bool {
	return c.Kind != domain.KindFloat && c.Kind != domain.KindJSON && c.Kind != domain.KindUnknown && c.BaseType != "xml"
}

// where matches the key and, exactly, the given original values.
func (b *builder) where(st *domain.Structure, key []string, orig map[string]*string, also func(string) bool) (string, string, error) {
	var cond, show []string
	isKey := map[string]bool{}
	for _, k := range key {
		isKey[k] = true
		if v, ok := orig[k]; !ok || v == nil {
			return "", "", domain.NewError(domain.CodeValidation, "Key lengkap baris ini tidak diketahui. Refresh, lalu coba lagi")
		}
	}
	for _, c := range st.Columns {
		v, known := orig[c.Name]
		if !known || !(isKey[c.Name] || (also(c.Name) && checked(c))) {
			continue
		}
		q, err := b.quote(c.Name)
		if err != nil {
			return "", "", err
		}
		if v == nil {
			cond, show = append(cond, q+" IS NULL"), append(show, q+" IS NULL")
			continue
		}
		left := b.a.Comparable(c, q)
		if left == "" {
			continue
		}
		p, err := b.param(c, *v)
		if err != nil {
			return "", "", err
		}
		if c.Kind == domain.KindText && !isKey[c.Name] {
			// Column collations often ignore case; a changed letter case is a change.
			if b.ms {
				left, p = "CONVERT(nvarchar(max), "+left+") COLLATE Latin1_General_100_BIN2", "CONVERT(nvarchar(max), "+p+")"
			} else {
				left = "CAST(" + left + " AS CHAR CHARACTER SET utf8mb4) COLLATE utf8mb4_bin"
			}
		}
		cond, show = append(cond, left+" = "+p), append(show, q+" = "+b.literal(c, v))
	}
	return strings.Join(cond, " AND "), strings.Join(show, " AND "), nil
}

func build(a adapter.Adapter, st *domain.Structure, ch Change) (statement, error) {
	var out statement
	bad := func(f string, x ...any) (statement, error) {
		return out, domain.NewError(domain.CodeValidation, f, x...)
	}
	key := st.RowIdentity()
	b := &builder{a: a, ms: a.Engine().Dialect() == domain.DialectTSQL}
	table, err := a.QuoteRef(st.Ref)
	if err != nil {
		return out, err
	}
	orig, set := map[string]*string{}, map[string]*string{}
	for _, v := range ch.Original {
		orig[v.Column] = v.Text
	}
	for _, v := range ch.Set {
		c, ok := st.Column(v.Column)
		if !ok {
			return bad("Kolom %q sudah tidak ada. Refresh dulu tabelnya", v.Column)
		}
		if why := c.Lock(); why != "" {
			return bad("Kolom %s %s", c.Name, why)
		}
		if v.Text == nil && !c.Nullable {
			return bad("Kolom %s tidak boleh NULL", c.Name)
		}
		if _, twice := set[v.Column]; twice {
			return bad("Kolom %s diisi dua kali", c.Name)
		}
		set[v.Column] = v.Text
	}
	if ch.Kind != Insert && len(key) == 0 {
		return out, domain.NewError(domain.CodeUnsupported, "%s tidak punya primary key atau unique key di kolom wajib, jadi tiap baris tidak bisa diubah dengan aman", st.Ref)
	}
	var names, exprs, shown, pairs, pairsShown []string
	add := func() error {
		for _, c := range st.Columns {
			v, ok := set[c.Name]
			if !ok {
				continue
			}
			q, err := b.quote(c.Name)
			if err != nil {
				return err
			}
			e := "NULL"
			if v != nil {
				if e, err = b.param(c, *v); err != nil {
					return err
				}
			}
			names, exprs, shown = append(names, q), append(exprs, e), append(shown, b.literal(c, v))
			pairs, pairsShown = append(pairs, q+" = "+e), append(pairsShown, q+" = "+b.literal(c, v))
		}
		return nil
	}
	switch ch.Kind {
	case Insert:
		if err := add(); err != nil {
			return out, err
		}
		if len(names) == 0 {
			out.sql = "INSERT INTO " + table + " () VALUES ()"
			if b.ms {
				out.sql = "INSERT INTO " + table + " DEFAULT VALUES"
			}
			out.show = out.sql
			return out, nil
		}
		head := "INSERT INTO " + table + " (" + strings.Join(names, ", ") + ") VALUES ("
		out.sql, out.args, out.show = head+strings.Join(exprs, ", ")+")", b.args, head+strings.Join(shown, ", ")+")"
	case Update, Delete:
		also := func(string) bool { return true }
		if ch.Kind == Update {
			if len(set) == 0 {
				return bad("Tidak ada yang diubah")
			}
			also = func(n string) bool { _, ok := set[n]; return ok }
		}
		// The locked check and the change use the same condition.
		c := &builder{a: a, ms: b.ms}
		cond, _, err := c.where(st, key, orig, also)
		if err != nil {
			return out, err
		}
		out.check, out.checkArgs = "SELECT COUNT(*) FROM "+table+" WHERE "+cond+" FOR UPDATE", c.args
		if b.ms {
			out.check = "SELECT COUNT(*) FROM " + table + " WITH (UPDLOCK, HOLDLOCK) WHERE " + cond
		}
		if ch.Kind == Update {
			if err := add(); err != nil {
				return out, err
			}
		}
		cond, show, err := b.where(st, key, orig, also)
		if err != nil {
			return out, err
		}
		if ch.Kind == Update {
			out.sql = "UPDATE " + table + " SET " + strings.Join(pairs, ", ") + " WHERE " + cond
			out.show = "UPDATE " + table + " SET " + strings.Join(pairsShown, ", ") + " WHERE " + show
		} else {
			out.sql, out.show = "DELETE FROM "+table+" WHERE "+cond, "DELETE FROM "+table+" WHERE "+show
		}
		out.args = b.args
	default:
		return bad("Perubahan %q tidak dikenal", ch.Kind)
	}
	return out, nil
}

func plan(c *connection.Conn, st *domain.Structure, r Request) ([]statement, error) {
	switch {
	case st.Ref.Kind != domain.ObjTable:
		return nil, domain.NewError(domain.CodeUnsupported, "Cuma tabel yang bisa diubah")
	case len(r.Changes) == 0:
		return nil, domain.NewError(domain.CodeValidation, "Tidak ada perubahan")
	case len(r.Changes) > MaxChanges:
		return nil, domain.NewError(domain.CodeValidation, "Maksimal %d perubahan sekali simpan", MaxChanges)
	}
	if c.ReadOnly() {
		return nil, domain.NewError(domain.CodeReadOnly, "%s hanya baca. Buka kuncinya buat menyimpan perubahan.", c.Profile.Name)
	}
	out := make([]statement, len(r.Changes))
	for i, ch := range r.Changes {
		s, err := build(c.Adapter, st, ch)
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

func token(c *connection.Conn, r Request) string {
	b, _ := json.Marshal(r)
	h := sha256.Sum256(append([]byte(c.Profile.ID+"\x00"), b...))
	return hex.EncodeToString(h[:16])
}

// Transactional reports whether the table's storage engine can roll back.
func Transactional(ctx context.Context, c *connection.Conn, ref domain.ObjectRef) (bool, string) {
	if c.Profile.Engine.Dialect() == domain.DialectTSQL {
		return true, ""
	}
	var engine, tx sql.NullString
	err := c.DB.QueryRowContext(ctx, `SELECT t.ENGINE, e.TRANSACTIONS FROM information_schema.TABLES t LEFT JOIN information_schema.ENGINES e ON e.ENGINE = t.ENGINE
		WHERE t.TABLE_SCHEMA = ? AND t.TABLE_NAME = ?`, ref.Database, ref.Name).Scan(&engine, &tx)
	return err == nil && tx.String == "YES", engine.String
}

// Review builds what Apply will do. Nothing is executed.
func Review(ctx context.Context, c *connection.Conn, st *domain.Structure, r Request) (Preview, error) {
	ss, err := plan(c, st, r)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Token: token(c, r), Target: fmt.Sprintf("%s (%s:%d), %s", c.Profile.Name, c.Profile.Host, c.Profile.Port, st.Ref), Warnings: []string{}}
	for _, s := range ss {
		p.SQL = append(p.SQL, s.show)
	}
	if ok, engine := Transactional(ctx, c, st.Ref); !ok {
		p.Warnings = append(p.Warnings, fmt.Sprintf("Storage engine %s tidak bisa rollback. Kalau satu perubahan gagal, yang sebelumnya tetap tersimpan.", engine))
	}
	return p, nil
}

// Apply runs all changes in one transaction. On any problem nothing is kept,
// except on storage engines without transactions, which the error says.
func Apply(ctx context.Context, c *connection.Conn, st *domain.Structure, r Request, tok string) (int, error) {
	ss, err := plan(c, st, r)
	if err != nil {
		return 0, err
	}
	if tok != token(c, r) {
		return 0, domain.NewError(domain.CodeConfirm, "Perubahannya beda dari yang tadi dicek. Cek lagi dulu")
	}
	atomic, engine := Transactional(ctx, c, st.Ref)
	limit := time.Duration(c.Profile.QueryTimeout) * time.Second
	if limit == 0 {
		limit = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	conn, err := c.DB.Conn(ctx)
	if err != nil {
		return 0, c.Adapter.MapError(err)
	}
	defer connection.Discard(conn) // the session settings below must not leak into the pool
	setup := "SET SESSION sql_mode = CONCAT(@@SESSION.sql_mode, ',STRICT_ALL_TABLES')"
	if c.Profile.Engine.Dialect() == domain.DialectTSQL {
		setup = "SET XACT_ABORT ON"
	}
	if _, err := conn.ExecContext(ctx, setup); err != nil {
		return 0, c.Adapter.MapError(err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, c.Adapter.MapError(err)
	}
	fail := func(i int, e *domain.Error) (int, error) {
		rolled := tx.Rollback()
		x := *e
		x.Message = fmt.Sprintf("Perubahan %d dari %d: %s", i+1, len(ss), e.Message)
		switch {
		case !atomic && i > 0:
			x.Hint = fmt.Sprintf("Tabel %s tidak bisa rollback: %d perubahan pertama sudah tersimpan. Refresh dulu sebelum lanjut.", engine, i)
		case rolled != nil && x.Code == domain.CodeNetwork:
			x.Hint = "Koneksi terputus sebelum commit, jadi server membuang perubahannya. Refresh buat memastikan."
		default:
			x.Hint = strings.TrimSpace("Tidak ada perubahan yang disimpan. " + x.Hint)
		}
		return 0, &x
	}
	for i, s := range ss {
		if s.check != "" {
			var n int64
			if err := tx.QueryRowContext(ctx, s.check, s.checkArgs...).Scan(&n); err != nil {
				return fail(i, c.Adapter.MapError(err))
			}
			if n != 1 {
				msg := "Baris ini sudah diubah atau dihapus orang lain sejak dimuat"
				if n > 1 {
					msg = fmt.Sprintf("Key ini cocok dengan %d baris", n)
				}
				return fail(i, domain.NewError(domain.CodeConflict, "%s", msg))
			}
		}
		if _, err := tx.ExecContext(ctx, s.sql, s.args...); err != nil {
			return fail(i, c.Adapter.MapError(err))
		}
	}
	if err := tx.Commit(); err != nil {
		e := c.Adapter.MapError(err)
		if e.Code == domain.CodeSQL {
			return 0, e
		}
		return 0, &domain.Error{Code: domain.CodeUnknown, Message: "Koneksi terputus waktu commit. Perubahannya bisa jadi tersimpan, bisa jadi tidak.", Hint: "Refresh tabelnya buat lihat kondisi terbaru sebelum coba lagi."}
	}
	return len(ss), nil
}
