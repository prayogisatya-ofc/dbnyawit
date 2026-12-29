package rowedit

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

// MaxUndoBytes bounds the old values kept for one save.
const MaxUndoBytes = 16 << 20

// Undo holds what is needed to take one save back. It contains table rows, so
// it stays in memory and is never written to disk or to the log.
type Undo struct {
	Request Request
	Bytes   int
}

// Deletes reports whether taking it back puts deleted rows in again.
func (u *Undo) Deletes() bool {
	return slices.ContainsFunc(u.Request.Changes, func(c Change) bool { return c.Kind == Insert })
}

// recorder notes, inside the transaction of a save, the rows as the server had
// them before and after each change. When something cannot be taken back exactly
// it gives up and says why; the save itself goes on.
type recorder struct {
	a     adapter.Adapter
	st    *domain.Structure
	table string
	key   []string
	user  bool // the key was chosen by the user
	until time.Time
	back  []Change
	size  int
	why   string
}

func newRecorder(a adapter.Adapter, st *domain.Structure, chosen []string, until time.Time) (*recorder, error) {
	r := &recorder{a: a, st: st, key: st.RowIdentity(), user: len(chosen) > 0, until: until}
	if r.user {
		r.key = chosen
	}
	if len(r.key) == 0 {
		r.why = "tabelnya tidak punya key, jadi baris barunya tidak bisa dicari lagi"
	}
	var err error
	r.table, err = a.QuoteRef(st.Ref)
	return r, err
}

func (r *recorder) ms() bool { return r.a.Engine().Dialect() == domain.DialectTSQL }

func (r *recorder) stop(format string, args ...any) {
	if r.why == "" {
		r.why, r.back = fmt.Sprintf(format, args...), nil
	}
}

// read returns the named columns of the one row with this key, or nil. The row
// is locked already; FOR UPDATE makes MySQL read it as it is now instead of
// from the snapshot of the transaction.
func (r *recorder) read(ctx context.Context, tx *sql.Tx, key map[string]*string, use func(domain.Column) bool) (map[string]*string, error) {
	if time.Now().After(r.until) {
		r.stop("mencatat isi lamanya terlalu lama")
		return nil, nil
	}
	isKey := map[string]bool{}
	for _, k := range r.key {
		if v, ok := key[k]; !ok || (v == nil && !r.user) {
			r.stop("key baris barunya diisi server dan tidak bisa dibaca balik")
			return nil, nil
		}
		isKey[k] = true
	}
	var cols []domain.Column
	var list, large []string
	length := "LENGTH"
	if r.ms() {
		length = "DATALENGTH"
	}
	for _, c := range r.st.Columns {
		if !isKey[c.Name] && !use(c) {
			continue
		}
		q, err := r.a.QuoteIdentifier(c.Name)
		if err != nil {
			return nil, err
		}
		cols, list = append(cols, c), append(list, q)
		switch c.Kind {
		case domain.KindText, domain.KindBinary, domain.KindJSON, domain.KindUnknown:
			if c.Length <= 0 || c.Length > 8000 {
				large = append(large, "COALESCE("+length+"("+q+"), 0)")
			}
		}
	}
	ask := func(what string) (*sql.Rows, error) {
		b := &builder{a: r.a, ms: r.ms(), chosen: r.user}
		cond, _, err := b.match(r.st, isKey, key, func(c domain.Column) bool { return isKey[c.Name] })
		if err != nil {
			return nil, err
		}
		if r.ms() {
			return tx.QueryContext(ctx, "SELECT "+what+" FROM "+r.table+" WITH (UPDLOCK, HOLDLOCK) WHERE "+cond, b.args...)
		}
		return tx.QueryContext(ctx, "SELECT "+what+" FROM "+r.table+" WHERE "+cond+" FOR UPDATE", b.args...)
	}
	if len(large) > 0 { // never load a huge value only to throw it away
		rows, err := ask(strings.Join(large, " + "))
		if err != nil {
			return nil, err
		}
		var sum, n int64
		for rows.Next() {
			if err := rows.Scan(&n); err != nil {
				_ = rows.Close()
				return nil, err
			}
			sum += n
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if sum > MaxUndoBytes-int64(r.size) {
			r.stop("isi lamanya terlalu besar buat disimpan di memori")
			return nil, nil
		}
	}
	rows, err := ask(strings.Join(list, ", "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sc, _, err := adapter.NewScanner(rows, r.a)
	if err != nil {
		return nil, err
	}
	var out map[string]*string
	for n := 0; rows.Next(); n++ {
		cells, err := sc.Scan(rows, r.a, 0)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			out = nil
			r.stop("ada lebih dari satu baris dengan acuan yang sama")
			break
		}
		out = make(map[string]*string, len(cols))
		for i, c := range cols {
			if !cells[i].Null {
				v := cells[i].Text
				out[c.Name] = &v
				r.size += len(v)
			} else {
				out[c.Name] = nil
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		r.stop("barisnya tidak ketemu lagi setelah disimpan, mungkin diubah trigger")
	}
	if r.size > MaxUndoBytes {
		r.stop("isi lamanya terlalu besar buat disimpan di memori")
	}
	return out, nil
}

func values(st *domain.Structure, m map[string]*string, use func(domain.Column) bool) []Value {
	out := []Value{}
	for _, c := range st.Columns {
		if v, ok := m[c.Name]; ok && use(c) {
			out = append(out, Value{c.Name, v})
		}
	}
	return out
}

func asMap(vs []Value) map[string]*string {
	m := make(map[string]*string, len(vs))
	for _, v := range vs {
		m[v.Column] = v.Text
	}
	return m
}

func (r *recorder) isKey(c domain.Column) bool { return slices.Contains(r.key, c.Name) }

// compared says which columns prove, when taking back, that the row is untouched.
func (r *recorder) compared(c domain.Column) bool {
	return r.isKey(c) || (c.Lock() == "" && adapter.Matchable(r.a, c))
}

// before reads what a change is about to overwrite or delete.
func (r *recorder) before(ctx context.Context, tx *sql.Tx, ch Change) (map[string]*string, error) {
	if r.why != "" || ch.Kind == Insert {
		return nil, nil
	}
	if ch.Kind == Update {
		set := asMap(ch.Set)
		return r.read(ctx, tx, asMap(ch.Original), func(c domain.Column) bool { _, ok := set[c.Name]; return ok })
	}
	return r.read(ctx, tx, asMap(ch.Original), func(c domain.Column) bool { return !c.Computed })
}

// after notes the change that takes ch back. id is the number the server gave.
func (r *recorder) after(ctx context.Context, tx *sql.Tx, ch Change, old map[string]*string, id string) error {
	if r.why != "" {
		return nil
	}
	set := asMap(ch.Set)
	switch ch.Kind {
	case Delete:
		m := map[string]*string{}
		for _, c := range r.st.Columns {
			v, ok := old[c.Name]
			switch {
			case !ok || c.Computed || (c.Lock() != "" && !c.Identity && c.Kind != domain.KindUnknown): // the server fills these
				continue
			case c.Kind == domain.KindUnknown && v != nil:
				r.stop("kolom %s bertipe %s, jadi isinya tidak bisa dikembalikan persis", c.Name, c.Type)
				return nil
			case c.Identity && !r.ms() && v != nil && *v == "0":
				r.stop("nomor 0 di kolom %s bakal diganti server", c.Name)
				return nil
			}
			m[c.Name] = v
		}
		r.back = append(r.back, Change{Kind: Insert, Original: []Value{}, Set: values(r.st, m, func(domain.Column) bool { return true })})
	case Update:
		key := asMap(ch.Original)
		for k, v := range set {
			key[k] = v
		}
		now, err := r.read(ctx, tx, key, func(c domain.Column) bool { _, ok := set[c.Name]; return ok || (r.user && r.compared(c)) })
		if err != nil || now == nil {
			return err
		}
		r.back = append(r.back, Change{Kind: Update, Original: values(r.st, now, r.compared),
			Set: values(r.st, old, func(c domain.Column) bool { _, ok := set[c.Name]; return ok })})
	case Insert:
		for _, k := range r.key {
			if c, _ := r.st.Column(k); c.Identity && id != "" {
				set[k] = &id
			}
		}
		now, err := r.read(ctx, tx, set, r.compared)
		if err != nil || now == nil {
			return err
		}
		r.back = append(r.back, Change{Kind: Delete, Original: values(r.st, now, r.compared), Set: []Value{}})
	}
	return nil
}

func (r *recorder) result(req Request) (*Undo, string) {
	if r.why != "" {
		return nil, r.why
	}
	slices.Reverse(r.back)
	return &Undo{Request: Request{Ref: req.Ref, Key: req.Key, Changes: r.back, restore: true}, Bytes: r.size}, ""
}

// insert runs an INSERT and returns the number the server gave the row, if any.
func insert(ctx context.Context, tx *sql.Tx, s statement, ms, numbered bool) (string, error) {
	if !numbered {
		_, err := tx.ExecContext(ctx, s.sql, s.args...)
		return "", err
	}
	if !ms {
		res, err := tx.ExecContext(ctx, s.sql, s.args...)
		if err != nil {
			return "", err
		}
		id, err := res.LastInsertId()
		if err != nil || id == 0 {
			return "", nil //nolint:nilerr // only taking back needs the number
		}
		return fmt.Sprint(uint64(id)), nil
	}
	// SCOPE_IDENTITY only sees inserts of its own batch. A trigger may return
	// rows of its own, so the last result counts.
	rows, err := tx.QueryContext(ctx, s.sql+"; SELECT CONVERT(varchar(40), SCOPE_IDENTITY())", s.args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	id := ""
	for {
		cols, err := rows.Columns()
		if err != nil {
			return "", err
		}
		for rows.Next() {
			if len(cols) != 1 {
				continue
			}
			var v any
			if err := rows.Scan(&v); err != nil {
				return "", err
			}
			id, _ = v.(string)
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		if !rows.NextResultSet() {
			break
		}
	}
	return id, rows.Err()
}
