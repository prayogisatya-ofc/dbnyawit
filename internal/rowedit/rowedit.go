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
	"slices"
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
	// Key names the columns the user chose to tell rows apart. It counts only
	// for a table without a key of its own, and nothing proves it unique, so
	// every row is counted before it is changed.
	Key []string `json:"key"`
	// restore marks the undoing of a save. Only then may an insert name the
	// number of the row itself. The interface cannot set it.
	restore bool
}

// Applied is the outcome of a save. Undo is nil when it cannot be taken back,
// and Why says the reason.
type Applied struct {
	Count int
	Undo  *Undo
	Why   string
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
	chosen           []string // check also counts the rows that share this key
}

type builder struct {
	a      adapter.Adapter
	ms     bool
	chosen bool // the key was chosen by the user
	args   []any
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

// where matches the key and, exactly, the given original values.
func (b *builder) where(st *domain.Structure, key []string, orig map[string]*string, also func(string) bool) (string, string, error) {
	isKey := map[string]bool{}
	for _, k := range key {
		isKey[k] = true
		switch v, ok := orig[k]; {
		case !ok && b.chosen:
			return "", "", domain.NewError(domain.CodeValidation, "Isi kolom acuan %s di baris ini terlalu panjang buat dipakai. Pilih kolom acuan lain", k)
		case !ok || (v == nil && !b.chosen):
			return "", "", domain.NewError(domain.CodeValidation, "Key lengkap baris ini tidak diketahui. Refresh, lalu coba lagi")
		}
	}
	return b.match(st, isKey, orig, func(c domain.Column) bool { return isKey[c.Name] || (also(c.Name) && adapter.Matchable(b.a, c)) })
}

// match compares the columns in use with their original values.
func (b *builder) match(st *domain.Structure, isKey map[string]bool, orig map[string]*string, use func(domain.Column) bool) (string, string, error) {
	var cond, show []string
	for _, c := range st.Columns {
		v, known := orig[c.Name]
		if !known || !use(c) {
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
		if c.Kind == domain.KindText && (b.chosen || !isKey[c.Name]) {
			if isKey[c.Name] { // the plain comparison as well, because it can use an index
				cond = append(cond, left+" = "+p)
				if p, err = b.param(c, *v); err != nil {
					return "", "", err
				}
			}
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

// chosenKey checks columns a user picked as row key. A table's own key wins.
func chosenKey(a adapter.Adapter, st *domain.Structure, names []string) ([]string, error) {
	if len(names) == 0 || len(st.RowIdentity()) > 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	for _, n := range names {
		c, ok := st.Column(n)
		switch {
		case !ok:
			return nil, domain.NewError(domain.CodeValidation, "Kolom acuan %q sudah tidak ada. Pilih lagi kolom acuannya", n)
		case seen[n]:
			return nil, domain.NewError(domain.CodeValidation, "Kolom acuan %s dipilih dua kali", n)
		case !adapter.Matchable(a, c):
			return nil, domain.NewError(domain.CodeValidation, "Kolom %s bertipe %s, jadi tidak bisa jadi acuan", n, c.Type)
		}
		seen[n] = true
	}
	return names, nil
}

func build(a adapter.Adapter, st *domain.Structure, ch Change, chosen []string, restore bool) (statement, error) {
	var out statement
	bad := func(f string, x ...any) (statement, error) {
		return out, domain.NewError(domain.CodeValidation, f, x...)
	}
	key, byUser := st.RowIdentity(), len(chosen) > 0
	if byUser {
		key = chosen
	}
	b := &builder{a: a, ms: a.Engine().Dialect() == domain.DialectTSQL, chosen: byUser}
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
		if why := c.Lock(); why != "" && !(restore && c.Identity && !c.Computed) && !(restore && v.Text == nil) {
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
		return out, domain.NewError(domain.CodeUnsupported, "%s tidak punya primary key atau unique key di kolom wajib, jadi pilih dulu kolom acuannya", st.Ref)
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
		if b.ms && slices.ContainsFunc(st.Columns, func(c domain.Column) bool { _, named := set[c.Name]; return named && c.Identity }) {
			on, off := "SET IDENTITY_INSERT "+table+" ON; ", "; SET IDENTITY_INSERT "+table+" OFF"
			out.sql, out.show = on+out.sql+off, on+out.show+off
		}
	case Update, Delete:
		also := func(string) bool { return true }
		if ch.Kind == Update {
			if len(set) == 0 {
				return bad("Tidak ada yang diubah")
			}
			if !byUser { // a chosen key proves little, so there the whole row must be as it was
				also = func(n string) bool { _, ok := set[n]; return ok }
			}
		}
		// The locked check and the change use the same condition.
		c := &builder{a: a, ms: b.ms, chosen: byUser}
		cond, _, err := c.where(st, key, orig, also)
		if err != nil {
			return out, err
		}
		what := "COUNT(*)"
		if byUser {
			// Count the rows with this key, and those among them that are unchanged.
			c.args = nil
			isKey := map[string]bool{}
			for _, k := range key {
				isKey[k] = true
			}
			rest, _, err := c.match(st, isKey, orig, func(x domain.Column) bool { return !isKey[x.Name] && adapter.Matchable(a, x) })
			if err != nil {
				return out, err
			}
			if cond, _, err = c.match(st, isKey, orig, func(x domain.Column) bool { return isKey[x.Name] }); err != nil {
				return out, err
			}
			out.chosen = key
			what = "COUNT(*), COUNT(*)"
			if rest != "" {
				what = "COUNT(*), COALESCE(SUM(CASE WHEN " + rest + " THEN 1 ELSE 0 END), 0)"
			}
		}
		out.check, out.checkArgs = "SELECT "+what+" FROM "+table+" WHERE "+cond+" FOR UPDATE", c.args
		if b.ms {
			out.check = "SELECT " + what + " FROM " + table + " WITH (UPDLOCK, HOLDLOCK) WHERE " + cond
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
		top, limit := "", ""
		if byUser { // no unique index stands behind the check, so the server gets a limit too
			if b.ms {
				top = "TOP (1) "
			} else {
				limit = " LIMIT 1"
			}
		}
		if ch.Kind == Update {
			head := "UPDATE " + top + table + " SET "
			out.sql = head + strings.Join(pairs, ", ") + " WHERE " + cond + limit
			out.show = head + strings.Join(pairsShown, ", ") + " WHERE " + show + limit
		} else {
			head := "DELETE " + top + "FROM " + table + " WHERE "
			out.sql, out.show = head+cond+limit, head+show+limit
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
	chosen, err := chosenKey(c.Adapter, st, r.Key)
	if err != nil {
		return nil, err
	}
	out := make([]statement, len(r.Changes))
	for i, ch := range r.Changes {
		s, err := build(c.Adapter, st, ch, chosen, r.restore)
		if err != nil {
			return nil, err
		}
		out[i] = s
	}
	return out, nil
}

func token(c *connection.Conn, r Request) string {
	b, _ := json.Marshal(r)
	h := sha256.Sum256(append([]byte(fmt.Sprintf("%s\x00%t\x00", c.Profile.ID, r.restore)), b...))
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
	var chosen []string
	for _, s := range ss {
		p.SQL = append(p.SQL, s.show)
		if s.chosen != nil {
			chosen = s.chosen
		}
	}
	if chosen != nil {
		p.Warnings = append(p.Warnings, fmt.Sprintf("Tabel ini tidak punya primary key, jadi barisnya dicari lewat kolom acuan pilihanmu: %s. Kalau ada baris lain dengan acuan yang sama, penyimpanan ditolak.", strings.Join(chosen, ", ")))
	}
	if ok, engine := Transactional(ctx, c, st.Ref); !ok {
		p.Warnings = append(p.Warnings, fmt.Sprintf("Storage engine %s tidak bisa rollback. Kalau satu perubahan gagal, yang sebelumnya tetap tersimpan.", engine))
	}
	return p, nil
}

// Apply runs all changes in one transaction. On any problem nothing is kept,
// except on storage engines without transactions, which the error says.
func Apply(ctx context.Context, c *connection.Conn, st *domain.Structure, r Request, tok string) (Applied, error) {
	ss, err := plan(c, st, r)
	if err != nil {
		return Applied{}, err
	}
	if tok != token(c, r) {
		return Applied{}, domain.NewError(domain.CodeConfirm, "Perubahannya beda dari yang tadi dicek. Cek lagi dulu")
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
		return Applied{}, c.Adapter.MapError(err)
	}
	defer connection.Discard(conn) // the session settings below must not leak into the pool
	setup := "SET SESSION sql_mode = CONCAT(@@SESSION.sql_mode, ',STRICT_ALL_TABLES')"
	if c.Profile.Engine.Dialect() == domain.DialectTSQL {
		setup = "SET XACT_ABORT ON"
	}
	if _, err := conn.ExecContext(ctx, setup); err != nil {
		return Applied{}, c.Adapter.MapError(err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return Applied{}, c.Adapter.MapError(err)
	}
	fail := func(i int, e *domain.Error) (Applied, error) {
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
		return Applied{}, &x
	}
	chosen, _ := chosenKey(c.Adapter, st, r.Key) // plan checked it
	// Noting the old values may take a quarter of the time a save has.
	rec, err := newRecorder(c.Adapter, st, chosen, time.Now().Add(limit/4))
	if err != nil {
		_ = tx.Rollback()
		return Applied{}, err
	}
	if r.restore {
		rec.stop("ini sudah pengurungan")
	}
	numbered := slices.ContainsFunc(st.Columns, func(c domain.Column) bool { return c.Identity })
	for i, s := range ss {
		if s.check != "" {
			var n, same int64
			into := []any{&n}
			if s.chosen != nil {
				into = []any{&same, &n}
			}
			if err := tx.QueryRowContext(ctx, s.check, s.checkArgs...).Scan(into...); err != nil {
				return fail(i, c.Adapter.MapError(err))
			}
			if same > 1 {
				return fail(i, domain.NewError(domain.CodeKeyNotUnique, "Ada %d baris dengan acuan yang sama (%s). Tambah atau ganti kolom acuannya", same, strings.Join(s.chosen, ", ")))
			}
			if n != 1 {
				msg := "Baris ini sudah diubah atau dihapus orang lain sejak dimuat"
				if n > 1 {
					msg = fmt.Sprintf("Key ini cocok dengan %d baris", n)
				}
				return fail(i, domain.NewError(domain.CodeConflict, "%s", msg))
			}
		}
		// An error while noting may have ended the transaction, so it fails the save.
		old, err := rec.before(ctx, tx, r.Changes[i])
		if err != nil {
			return fail(i, c.Adapter.MapError(err))
		}
		var id string
		if r.Changes[i].Kind == Insert {
			id, err = insert(ctx, tx, s, rec.ms(), numbered && rec.why == "")
		} else {
			_, err = tx.ExecContext(ctx, s.sql, s.args...)
		}
		if err != nil {
			return fail(i, c.Adapter.MapError(err))
		}
		if err := rec.after(ctx, tx, r.Changes[i], old, id); err != nil {
			return fail(i, c.Adapter.MapError(err))
		}
	}
	if err := tx.Commit(); err != nil {
		e := c.Adapter.MapError(err)
		if e.Code == domain.CodeSQL {
			return Applied{}, e
		}
		return Applied{}, &domain.Error{Code: domain.CodeUnknown, Message: "Koneksi terputus waktu commit. Perubahannya bisa jadi tersimpan, bisa jadi tidak.", Hint: "Refresh tabelnya buat lihat kondisi terbaru sebelum coba lagi."}
	}
	undo, why := rec.result(r)
	return Applied{len(ss), undo, why}, nil
}
