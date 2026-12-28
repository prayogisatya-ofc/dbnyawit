// Package transfer exports data to files.
package transfer

import (
	"bufio"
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
	Delimiter string `json:"delimiter"` // one of , ; tab |
	Header    bool   `json:"header"`
	Null      string `json:"null"` // text for SQL NULL; "" makes it an unquoted empty field
	BOM       bool   `json:"bom"`
	// Raw disables the protection against spreadsheet formulas.
	Raw bool `json:"raw"`
}

type csvWriter struct {
	w     *bufio.Writer
	o     Options
	kinds []domain.Kind
	Rows  int64
	Bytes int64
	// Guarded counts values prefixed with ' because a spreadsheet would run them.
	Guarded int64
	// Shortened counts values the result buffer did not hold completely.
	Shortened int64
}

func newCSV(w io.Writer, cols []domain.ResultColumn, o Options) (*csvWriter, error) {
	if o.Delimiter == "tab" {
		o.Delimiter = "\t"
	}
	if o.Delimiter == "" {
		o.Delimiter = ","
	}
	if !strings.Contains(",;\t|", o.Delimiter) || len(o.Delimiter) != 1 {
		return nil, domain.NewError(domain.CodeValidation, "Unsupported delimiter")
	}
	c := &csvWriter{w: bufio.NewWriterSize(w, 256<<10), o: o}
	for _, x := range cols {
		c.kinds = append(c.kinds, x.Kind)
	}
	if o.BOM {
		c.put("\uFEFF")
	}
	if o.Header {
		for i, x := range cols {
			c.sep(i)
			c.text(x.Name)
		}
		c.put("\r\n")
	}
	return c, nil
}

func (c *csvWriter) put(s string) { n, _ := c.w.WriteString(s); c.Bytes += int64(n) }

func (c *csvWriter) sep(i int) {
	if i > 0 {
		c.put(c.o.Delimiter)
	}
}

func (c *csvWriter) quoted(s string) {
	c.put(`"`)
	c.put(strings.ReplaceAll(s, `"`, `""`))
	c.put(`"`)
}

// text writes a string field. The empty string is written as "" so that it
// stays different from NULL.
func (c *csvWriter) text(s string) {
	if !c.o.Raw && s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		c.Guarded++
		s = "'" + s
	}
	if s == "" || s == c.o.Null || strings.ContainsAny(s, "\"\r\n"+c.o.Delimiter) || s[0] == ' ' || s[len(s)-1] == ' ' {
		c.quoted(s)
		return
	}
	c.put(s)
}

func (c *csvWriter) Row(cells []domain.Cell) error {
	for i, x := range cells {
		c.sep(i)
		switch k := c.kinds[i]; {
		case x.Null:
			c.put(c.o.Null)
		case k.Numeric() || k == domain.KindBool || k == domain.KindDate || k == domain.KindDateTime:
			c.put(x.Text) // server-formatted, cannot be a formula
		default:
			if x.Truncated {
				c.Shortened++
			}
			c.text(x.Text)
		}
	}
	c.put("\r\n")
	c.Rows++
	// bufio remembers the first error; Flush reports it.
	if c.Rows%1000 == 0 {
		return c.w.Flush()
	}
	return nil
}

type Status struct {
	ID        string        `json:"id"`
	State     string        `json:"state"` // running, completed, failed, cancelled
	Path      string        `json:"path"`
	Source    string        `json:"source"`
	Rows      int64         `json:"rows"`
	Bytes     int64         `json:"bytes"`
	Guarded   int64         `json:"guarded"`
	Shortened int64         `json:"shortened"`
	ElapsedMS float64       `json:"elapsedMs"`
	Error     *domain.Error `json:"error"`
}

type Service struct {
	Emit    func(Status)
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
	seq     func() string
}

func New(id func() string) *Service {
	return &Service{Emit: func(Status) {}, cancels: map[string]context.CancelFunc{}, seq: id}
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

func (s *Service) run(path, source string, body func(ctx context.Context, f *os.File, progress func(*csvWriter)) (*csvWriter, error)) Status {
	ctx, cancel := context.WithCancel(context.Background())
	st := Status{ID: s.seq(), State: "running", Path: path, Source: source}
	s.mu.Lock()
	s.cancels[st.ID] = cancel
	s.mu.Unlock()
	first := st
	start := time.Now()
	s.wg.Go(func() {
		defer cancel()
		last := time.Now()
		var w *csvWriter
		fill := func() {
			if w != nil {
				st.Rows, st.Bytes, st.Guarded, st.Shortened = w.Rows, w.Bytes, w.Guarded, w.Shortened
			}
			st.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
		}
		err := sqlfile.WriteAtomic(path, func(f *os.File) error {
			var err error
			w, err = body(ctx, f, func(c *csvWriter) {
				if time.Since(last) > 200*time.Millisecond {
					last, w = time.Now(), c
					fill()
					s.Emit(st)
				}
			})
			if err == nil {
				err = ctx.Err() // cancelled after the last row
			}
			if err == nil {
				err = w.w.Flush()
			}
			return err
		})
		fill()
		st.State = "completed"
		if err != nil {
			st.State, st.Error = "failed", domain.AsError(err)
			if ctx.Err() != nil {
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

// Buffered exports rows already loaded in the grid; rows lists the selected
// indexes, or nil for all of them.
func (s *Service) Buffered(path, source string, cols []domain.ResultColumn, data [][]domain.Cell, rows []int, o Options) (Status, error) {
	if _, err := newCSV(io.Discard, cols, o); err != nil {
		return Status{}, err
	}
	for _, i := range rows {
		if i < 0 || i >= len(data) {
			return Status{}, domain.NewError(domain.CodeValidation, "The selected rows are no longer available")
		}
	}
	return s.run(path, source, func(ctx context.Context, f *os.File, progress func(*csvWriter)) (*csvWriter, error) {
		w, _ := newCSV(f, cols, o)
		n := len(data)
		if rows != nil {
			n = len(rows)
		}
		for i := range n {
			if ctx.Err() != nil {
				return w, ctx.Err()
			}
			k := i
			if rows != nil {
				k = rows[i]
			}
			if err := w.Row(data[k]); err != nil {
				return w, err
			}
			progress(w)
		}
		return w, nil
	}), nil
}

// Table streams every matching row of a table directly from the server.
func (s *Service) Table(c *connection.Conn, path string, st tabledata.Statement, source string, o Options) (Status, error) {
	if _, err := newCSV(io.Discard, nil, o); err != nil {
		return Status{}, err
	}
	return s.run(path, source, func(ctx context.Context, f *os.File, progress func(*csvWriter)) (*csvWriter, error) {
		fail := func(w *csvWriter, err error) (*csvWriter, error) { return w, c.Adapter.MapError(err) }
		conn, err := c.DB.Conn(ctx)
		if err != nil {
			return fail(nil, err)
		}
		defer conn.Close()
		id, err := c.Adapter.SessionID(ctx, conn)
		if err != nil {
			return fail(nil, err)
		}
		// A cancelled context closes a MySQL connection but leaves the query
		// running on the server, so stop it there as well.
		stop := context.AfterFunc(ctx, func() {
			kctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = c.Adapter.Interrupt(kctx, c.DB, id)
		})
		defer stop()
		rows, err := conn.QueryContext(ctx, st.SQL, st.Args...)
		if err != nil {
			return fail(nil, err)
		}
		defer rows.Close()
		sc, cols, err := adapter.NewScanner(rows, c.Adapter)
		if err != nil {
			return fail(nil, err)
		}
		w, err := newCSV(f, cols, o)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			cells, err := sc.Scan(rows, c.Adapter, 0)
			if err != nil {
				return fail(w, err)
			}
			if err := w.Row(cells); err != nil {
				return w, err
			}
			progress(w)
		}
		if err := rows.Err(); err != nil {
			return fail(w, err)
		}
		return w, nil
	}), nil
}
