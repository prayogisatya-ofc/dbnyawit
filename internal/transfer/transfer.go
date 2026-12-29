// Package transfer moves data between files and databases as background
// tasks: exports, imports and SQL files too large for the editor.
package transfer

import (
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlfile"
	"dbnyawit/internal/tabledata"
)

type Options struct {
	Format    string `json:"format"`    // csv (default), json, xlsx, sql
	Delimiter string `json:"delimiter"` // one of , ; tab |
	Header    bool   `json:"header"`
	Null      string `json:"null"` // text for SQL NULL; "" makes it an unquoted empty field
	BOM       bool   `json:"bom"`
	// Raw disables the protection against spreadsheet formulas.
	Raw bool `json:"raw"`
	// Structure and Data choose the parts of a SQL export.
	Structure bool `json:"structure"`
	Data      bool `json:"data"`
}

// Extension returns the file extension and a label for the save dialog.
func (o Options) Extension() (ext, label string) {
	switch o.Format {
	case "json":
		return "json", "File JSON"
	case "xlsx":
		return "xlsx", "File Excel"
	case "sql":
		return "sql", "File SQL"
	}
	return "csv", "File CSV"
}

type Status struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`  // export, import, check, scan, script
	State  string `json:"state"` // running, completed, failed, cancelled
	Path   string `json:"path"`
	Source string `json:"source"`
	Rows   int64  `json:"rows"` // rows, or statements for scan and script
	Failed int64  `json:"failed"`
	Bytes  int64  `json:"bytes"` // written, or read from the file
	Total  int64  `json:"total"` // file size when reading
	// Guarded counts values prefixed with ' because a spreadsheet would run them.
	Guarded int64 `json:"guarded"`
	// Shortened counts values that do not fit into the target completely.
	Shortened int64         `json:"shortened"`
	ElapsedMS float64       `json:"elapsedMs"`
	Error     *domain.Error `json:"error"`
	Notes     []string      `json:"notes"`
	Problems  []Problem     `json:"problems"` // the first ones
	Scan      *Scan         `json:"scan"`
	ProfileID string        `json:"profileId"`
}

type Problem struct {
	Line int    `json:"line"` // row or line number in the file
	Text string `json:"text"`
}

const maxProblems = 100

func (s *Status) problem(line int, text string) {
	if len(s.Problems) < maxProblems {
		// A new slice: the old one may be on its way to the UI.
		s.Problems = append(s.Problems[:len(s.Problems):len(s.Problems)], Problem{line, text})
	}
}

type Service struct {
	Emit    func(Status)
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	scans   map[string]string // approved script runs: token to scan id
	wg      sync.WaitGroup
	seq     func() string
}

func New(id func() string) *Service {
	return &Service{Emit: func(Status) {}, cancels: map[string]context.CancelFunc{}, scans: map[string]string{}, seq: id}
}

func (s *Service) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.cancels[id]; f != nil {
		f()
	}
}

// Close cancels everything and waits for temporary files to be removed.
func (s *Service) Close() {
	s.mu.Lock()
	for _, f := range s.cancels {
		f()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

type task struct {
	ctx context.Context
	st  *Status
	// tick reports progress from time to time.
	tick func()
}

func (s *Service) start(st Status, body func(task) error) Status {
	ctx, cancel := context.WithCancel(context.Background())
	st.ID, st.State, st.Notes, st.Problems = s.seq(), "running", []string{}, []Problem{}
	s.mu.Lock()
	s.cancels[st.ID] = cancel
	s.mu.Unlock()
	first := st
	begin := time.Now()
	s.wg.Go(func() {
		defer cancel()
		last := begin
		elapsed := func() { st.ElapsedMS = float64(time.Since(begin).Microseconds()) / 1000 }
		err := body(task{ctx, &st, func() {
			if time.Since(last) > 200*time.Millisecond {
				last = time.Now()
				elapsed()
				s.Emit(st)
			}
		}})
		elapsed()
		st.State = "completed"
		if err != nil {
			st.State, st.Error = "failed", domain.AsError(err)
			if ctx.Err() != nil && st.Error.Code != domain.CodeUnknown {
				st.State, st.Error = "cancelled", nil
			}
		}
		s.mu.Lock()
		delete(s.cancels, st.ID)
		s.mu.Unlock()
		s.Emit(st)
	})
	return first
}

// rowWriter is one export format.
type rowWriter interface {
	Row(cells []domain.Cell) error
	Close() error
}

type countingWriter struct {
	w io.Writer
	n *int64
}

func (c countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	*c.n += int64(n)
	return n, err
}

func newWriter(w io.Writer, cols []domain.ResultColumn, o Options, t *Target, st *Status) (rowWriter, error) {
	switch o.Format {
	case "", "csv":
		return newCSV(w, cols, o, st)
	case "json":
		return newJSON(w, cols), nil
	case "xlsx":
		return newXLSX(w, cols, o, st), nil
	case "sql":
		if t == nil {
			return nil, domain.NewError(domain.CodeUnsupported, "Cuma tabel yang bisa diekspor sebagai SQL")
		}
		return newSQL(w, cols, o, t, st)
	}
	return nil, domain.NewError(domain.CodeValidation, "Format %q tidak dikenal", o.Format)
}

// export writes through a temporary file, so that a failed or cancelled
// export leaves nothing behind.
func (s *Service) export(path, source string, body func(t task, open func([]domain.ResultColumn, Options, *Target) (rowWriter, error)) (rowWriter, error)) Status {
	return s.start(Status{Kind: "export", Path: path, Source: source}, func(t task) error {
		return sqlfile.WriteAtomic(path, func(f *os.File) error {
			w, err := body(t, func(cols []domain.ResultColumn, o Options, g *Target) (rowWriter, error) {
				return newWriter(countingWriter{f, &t.st.Bytes}, cols, o, g, t.st)
			})
			if err == nil {
				err = t.ctx.Err() // cancelled after the last row
			}
			if err != nil {
				return err
			}
			return w.Close()
		})
	})
}

func (t task) write(w rowWriter, cells []domain.Cell) error {
	for _, c := range cells {
		if c.Truncated {
			t.st.Shortened++
		}
	}
	if err := w.Row(cells); err != nil {
		return err
	}
	t.st.Rows++
	t.tick()
	return nil
}

// Buffered exports rows already loaded in the grid; rows lists the selected
// indexes, or nil for all of them.
func (s *Service) Buffered(path, source string, cols []domain.ResultColumn, data [][]domain.Cell, rows []int, o Options) (Status, error) {
	if _, err := newWriter(io.Discard, cols, o, nil, &Status{}); err != nil {
		return Status{}, err
	}
	for _, i := range rows {
		if i < 0 || i >= len(data) {
			return Status{}, domain.NewError(domain.CodeValidation, "Baris yang dipilih sudah tidak tersedia")
		}
	}
	return s.export(path, source, func(t task, open func([]domain.ResultColumn, Options, *Target) (rowWriter, error)) (rowWriter, error) {
		w, err := open(cols, o, nil)
		if err != nil {
			return nil, err
		}
		n := len(data)
		if rows != nil {
			n = len(rows)
		}
		for i := range n {
			if t.ctx.Err() != nil {
				return nil, t.ctx.Err()
			}
			k := i
			if rows != nil {
				k = rows[i]
			}
			if err := t.write(w, data[k]); err != nil {
				return nil, err
			}
		}
		return w, nil
	}), nil
}

// interruptOn stops the running statement on the server when ctx ends. A
// cancelled context alone closes a MySQL connection but leaves its query running.
func interruptOn(ctx context.Context, c *connection.Conn, id string) func() bool {
	return context.AfterFunc(ctx, func() {
		kctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.Adapter.Interrupt(kctx, c.DB, id)
	})
}

// Table streams every matching row of a table directly from the server.
func (s *Service) Table(c *connection.Conn, path string, st tabledata.Statement, source string, o Options, g *Target) (Status, error) {
	if _, err := newWriter(io.Discard, nil, o, g, &Status{}); err != nil {
		return Status{}, err
	}
	return s.export(path, source, func(t task, open func([]domain.ResultColumn, Options, *Target) (rowWriter, error)) (rowWriter, error) {
		fail := func(err error) (rowWriter, error) { return nil, c.Adapter.MapError(err) }
		if o.Format == "sql" && !o.Data {
			return open(nil, o, g)
		}
		conn, err := c.DB.Conn(t.ctx)
		if err != nil {
			return fail(err)
		}
		defer conn.Close()
		if st.Database != "" {
			defer connection.Discard(conn) // its database must not reach other work
			if err := c.Adapter.InitSession(t.ctx, conn, st.Database); err != nil {
				return fail(err)
			}
			if c.ReadOnly() {
				if err := c.Adapter.SetReadOnly(t.ctx, conn, true); err != nil {
					return fail(err)
				}
			}
		}
		id, err := c.Adapter.SessionID(t.ctx, conn)
		if err != nil {
			return fail(err)
		}
		defer interruptOn(t.ctx, c, id)()
		rows, err := conn.QueryContext(t.ctx, st.SQL, st.Args...)
		if err != nil {
			return fail(err)
		}
		defer rows.Close()
		sc, cols, err := adapter.NewScanner(rows, c.Adapter)
		if err != nil {
			return fail(err)
		}
		w, err := open(cols, o, g)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			cells, err := sc.Scan(rows, c.Adapter, 0)
			if err != nil {
				return fail(err)
			}
			if err := t.write(w, cells); err != nil {
				return nil, err
			}
		}
		if err := rows.Err(); err != nil {
			return fail(err)
		}
		return w, nil
	}), nil
}

// unique makes column names distinct: a, a_2, a_3.
func unique(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, len(names))
	for i, n := range names {
		if n == "" {
			n = "kolom"
		}
		k := n
		for j := 2; seen[strings.ToLower(k)]; j++ {
			k = n + "_" + itoa(j)
		}
		seen[strings.ToLower(k)] = true
		out[i] = k
	}
	return out
}
