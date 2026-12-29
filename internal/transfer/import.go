package transfer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/rowedit"
)

type Mapping struct {
	Source int    `json:"source"` // position in the file
	Column string `json:"column"`
}

type Import struct {
	Source  Source    `json:"source"`
	Mapping []Mapping `json:"mapping"`
	Batch   int       `json:"batch"` // rows per transaction
	Skip    bool      `json:"skip"`  // go on after rows that fail
	Atomic  bool      `json:"atomic"`
	Check   bool      `json:"check"` // validate only, write nothing
}

type ImportPreview struct {
	Format  string          `json:"format"`
	Columns []string        `json:"columns"`
	Rows    [][]domain.Cell `json:"rows"`
	Sheets  []string        `json:"sheets"`
	Problem string          `json:"problem"`
}

// Preview reads the first rows of a file.
func Preview(path string, s Source) (ImportPreview, error) {
	r, sheets, err := openSource(path, s)
	if err != nil {
		return ImportPreview{}, err
	}
	defer r.Close()
	p := ImportPreview{Format: s.format(path), Columns: r.Columns(), Rows: [][]domain.Cell{}, Sheets: sheets}
	if p.Sheets == nil {
		p.Sheets = []string{}
	}
	for len(p.Rows) < 20 {
		row, line, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			p.Problem = fmt.Sprintf("Baris %d: %s", line, message(err))
			break
		}
		for i := range row {
			if x := []rune(row[i].Text); len(x) > 200 {
				row[i].Text, row[i].Truncated = string(x[:200]), true
			}
		}
		p.Rows = append(p.Rows, row)
	}
	return p, nil
}

func message(err error) string {
	var r rowError
	if errors.As(err, &r) {
		return r.text
	}
	return domain.AsError(err).Message
}

type inRow struct {
	line  int
	cells []domain.Cell
	size  int
}

type importer struct {
	task
	c     *connection.Conn
	conn  *sql.Conn
	im    Import
	table string
	cols  []domain.Column
	head  string
	per   int // rows per statement
	safe  bool
	tx    *sql.Tx // only for atomic imports
}

// Import inserts the rows of a file into an existing table.
func (s *Service) Import(c *connection.Conn, st *domain.Structure, path string, im Import) (Status, error) {
	bad := func(f string, a ...any) (Status, error) {
		return Status{}, domain.NewError(domain.CodeValidation, f, a...)
	}
	if st.Ref.Kind != domain.ObjTable {
		return Status{}, domain.NewError(domain.CodeUnsupported, "Data cuma bisa diimpor ke tabel")
	}
	if c.ReadOnly() && !im.Check {
		return Status{}, domain.NewError(domain.CodeReadOnly, "%s hanya baca. Buka kuncinya buat import data.", c.Profile.Name)
	}
	if im.Skip && im.Atomic {
		return bad("Import dengan satu transaksi tidak bisa melewati baris")
	}
	if im.Batch <= 0 {
		im.Batch = 500
	}
	im.Batch = min(im.Batch, 10000)
	t := &importer{c: c, im: im}
	var err error
	if t.table, err = c.Adapter.QuoteRef(st.Ref); err != nil {
		return Status{}, err
	}
	used := map[string]bool{}
	var names []string
	identity := false
	for _, m := range im.Mapping {
		col, ok := st.Column(m.Column)
		switch {
		case !ok:
			return bad("Kolom %q sudah tidak ada. Refresh dulu tabelnya", m.Column)
		case used[m.Column]:
			return bad("Kolom %s dipakai dua kali", m.Column)
		case col.Lock() != "" && !col.Identity:
			return bad("Kolom %s %s", col.Name, col.Lock())
		}
		used[m.Column] = true
		identity = identity || col.Identity
		q, err := c.Adapter.QuoteIdentifier(col.Name)
		if err != nil {
			return Status{}, err
		}
		t.cols, names = append(t.cols, col), append(names, q)
	}
	if len(t.cols) == 0 {
		return bad("Pasangkan minimal satu kolom")
	}
	for _, col := range st.Columns {
		if !used[col.Name] && !col.Nullable && col.Default == nil && col.Lock() == "" {
			return bad("Kolom %s wajib diisi: tidak boleh NULL dan tidak punya default", col.Name)
		}
	}
	src, _, err := openSource(path, im.Source)
	if err != nil {
		return Status{}, err
	}
	for _, m := range im.Mapping {
		if m.Source < 0 || m.Source >= len(src.Columns()) {
			src.Close()
			return bad("File ini tidak punya kolom %d", m.Source+1)
		}
	}
	ms := c.Profile.Engine.Dialect() == domain.DialectTSQL
	t.head = "INSERT INTO " + t.table + " (" + strings.Join(names, ", ") + ") VALUES "
	t.per = min(im.Batch, 1000, 60000/len(t.cols))
	if ms {
		t.per = min(t.per, max(1, 2000/len(t.cols)))
	}
	kind := "import"
	if im.Check {
		kind = "check"
	}
	return s.start(Status{Kind: kind, ProfileID: c.Profile.ID, Path: path, Source: st.Ref.String(), Total: src.Size()}, func(k task) error {
		defer src.Close()
		t.task = k
		if im.Check {
			return t.read(src, func([]inRow) error { return nil })
		}
		var engine string
		if t.safe, engine = rowedit.Transactional(k.ctx, c, st.Ref); !t.safe {
			if im.Atomic {
				return domain.NewError(domain.CodeUnsupported, "Storage engine %s tidak bisa rollback, jadi import dengan satu transaksi tidak bisa dilakukan", engine)
			}
			k.st.Notes = []string{fmt.Sprintf("Storage engine %s tidak bisa rollback: baris disimpan satu per satu.", engine)}
		}
		var err error
		if t.conn, err = c.DB.Conn(k.ctx); err != nil {
			return c.Adapter.MapError(err)
		}
		defer connection.Discard(t.conn)
		setup := "SET SESSION sql_mode = CONCAT(@@SESSION.sql_mode, ',STRICT_ALL_TABLES,NO_AUTO_VALUE_ON_ZERO')"
		if ms {
			setup = "SET XACT_ABORT ON"
			if identity {
				setup += "; SET IDENTITY_INSERT " + t.table + " ON"
			}
		}
		if _, err := t.conn.ExecContext(k.ctx, setup); err != nil {
			return c.Adapter.MapError(err)
		}
		if im.Atomic {
			if t.tx, err = t.conn.BeginTx(k.ctx, nil); err != nil {
				return c.Adapter.MapError(err)
			}
		}
		err = t.read(src, t.flush)
		if t.tx == nil {
			return err
		}
		if err != nil {
			_ = t.tx.Rollback()
			k.st.Rows = 0
			return err
		}
		if err := t.tx.Commit(); err != nil {
			return t.commitError(err, 0, k.st.Rows)
		}
		return nil
	}), nil
}

// read validates rows and hands them on in batches. Rows counts what is done.
func (t *importer) read(src records, flush func([]inRow) error) error {
	var batch []inRow
	send := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := flush(batch)
		if err == nil && t.im.Check {
			t.st.Rows += int64(len(batch))
		}
		batch = batch[:0]
		t.st.Bytes = src.Consumed()
		t.tick()
		return err
	}
	for {
		if t.ctx.Err() != nil {
			return t.ctx.Err()
		}
		cells, line, err := src.Next()
		if err == io.EOF {
			return send()
		}
		var re rowError
		if err != nil && !errors.As(err, &re) {
			return domain.AsError(err) // the file itself is damaged from here on
		}
		row := inRow{line: line}
		if err == nil {
			row.cells = make([]domain.Cell, len(t.cols))
			for i, m := range t.im.Mapping {
				v := cells[m.Source]
				row.cells[i] = v
				row.size += len(v.Text)
				if v.Null && !t.cols[i].Nullable {
					err = rowError{t.cols[i].Name + " tidak boleh NULL"}
				} else if !v.Null {
					if _, _, e := t.c.Adapter.Param(t.cols[i], v.Text, 1); e != nil {
						err = rowError{t.cols[i].Name + ": " + domain.AsError(e).Message}
					}
				}
			}
		}
		if err != nil {
			if !t.im.Skip && !t.im.Atomic { // keep every row before the bad one
				if err := send(); err != nil {
					return err
				}
			}
			if err := t.reject(line, message(err)); err != nil {
				return err
			}
			continue
		}
		if batch = append(batch, row); len(batch) >= t.im.Batch {
			if err := send(); err != nil {
				return err
			}
		}
	}
}

// reject records a bad row; it returns an error when the import must stop.
func (t *importer) reject(line int, text string) error {
	t.st.Failed++
	t.st.problem(line, text)
	if t.im.Skip || t.im.Check {
		return nil
	}
	e := domain.NewError(domain.CodeValidation, "Baris %d: %s", line, text)
	e.Hint = t.kept()
	return e
}

func (t *importer) kept() string {
	switch {
	case t.im.Atomic || t.st.Rows == 0:
		return "Tidak ada yang diimpor."
	}
	return fmt.Sprintf("%d baris sebelumnya sudah masuk dan tetap tersimpan.", t.st.Rows)
}

func (t *importer) insert(q execer, rows []inRow) error {
	for len(rows) > 0 {
		var b strings.Builder
		var args []any
		b.WriteString(t.head)
		n, size := 0, 0
		for n < len(rows) && n < t.per && (n == 0 || size+rows[n].size < 1<<20) {
			if n > 0 {
				b.WriteString(", ")
			}
			for i, v := range rows[n].cells {
				b.WriteByte("(,"[min(i, 1)])
				if v.Null {
					b.WriteString("NULL")
					continue
				}
				e, a, err := t.c.Adapter.Param(t.cols[i], v.Text, len(args)+1)
				if err != nil {
					return err
				}
				b.WriteString(e)
				args = append(args, a)
			}
			b.WriteByte(')')
			size += rows[n].size
			n++
		}
		if _, err := q.ExecContext(t.ctx, b.String(), args...); err != nil {
			return err
		}
		rows = rows[n:]
	}
	return nil
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// certain reports that the server refused the statement, so nothing of it was kept.
func certain(e *domain.Error) bool {
	return e.Code != domain.CodeNetwork && e.Code != domain.CodeUnknown && e.Code != domain.CodeCancelled && e.Code != domain.CodeTimeout
}

func (t *importer) commitError(err error, line int, rows int64) error {
	if e := t.c.Adapter.MapError(err); e.Code == domain.CodeSQL {
		return e
	}
	return &domain.Error{Code: domain.CodeUnknown, Message: fmt.Sprintf("Koneksi terputus waktu menyimpan %d baris (mulai baris %d). Bisa jadi tersimpan, bisa jadi tidak.", rows, line), Hint: "Cek dulu tabelnya sebelum import lagi."}
}

func (t *importer) flush(rows []inRow) error {
	if !t.safe {
		return t.single(rows)
	}
	first, last := rows[0].line, rows[len(rows)-1].line
	if t.tx != nil {
		if err := t.insert(t.tx, rows); err != nil {
			e := *t.c.Adapter.MapError(err)
			e.Message, e.Hint = fmt.Sprintf("Baris %d sampai %d: %s", first, last, e.Message), "Tidak ada yang diimpor."
			return &e
		}
		t.st.Rows += int64(len(rows))
		return nil
	}
	tx, err := t.conn.BeginTx(t.ctx, nil)
	if err != nil {
		return t.c.Adapter.MapError(err)
	}
	if err = t.insert(tx, rows); err == nil {
		if err = tx.Commit(); err != nil {
			return t.commitError(err, first, int64(len(rows)))
		}
		t.st.Rows += int64(len(rows))
		return nil
	}
	e := t.c.Adapter.MapError(err)
	if tx.Rollback() != nil || !certain(e) || t.ctx.Err() != nil {
		x := *e
		x.Message, x.Hint = fmt.Sprintf("Baris %d sampai %d tidak diimpor: %s", first, last, e.Message), t.kept()
		return &x
	}
	// The whole batch is rolled back. Insert its rows one by one to find the
	// bad ones; without Skip that ends at the first one.
	return t.single(rows)
}

// single saves every row on its own.
func (t *importer) single(rows []inRow) error {
	for i := range rows {
		if t.ctx.Err() != nil {
			return t.ctx.Err()
		}
		if err := t.insert(t.conn, rows[i:i+1]); err != nil {
			e := t.c.Adapter.MapError(err)
			if !certain(e) {
				return t.commitError(err, rows[i].line, 1)
			}
			if err := t.reject(rows[i].line, e.Message); err != nil {
				return err
			}
			continue
		}
		t.st.Rows++
		t.tick()
	}
	return nil
}
