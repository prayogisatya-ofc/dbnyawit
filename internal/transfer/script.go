package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlfile"
	"dbnyawit/internal/sqlscript"
)

type Script struct {
	Path     string `json:"path"`
	Encoding string `json:"encoding"`
	Database string `json:"database"`
	Continue bool   `json:"continue"` // go on after statements that fail
}

// Scan is what a script contains. Token allows running exactly this file
// with exactly these choices.
type Scan struct {
	Token    string    `json:"token"`
	Units    int64     `json:"units"`
	Writes   int64     `json:"writes"`
	Unknown  int64     `json:"unknown"`
	Reasons  []Problem `json:"reasons"` // destructive statements, the first ones
	Danger   int64     `json:"danger"`  // number of destructive statements
	Encoding string    `json:"encoding"`
}

func scriptToken(c *connection.Conn, x Script, f *sqlfile.Reader) string {
	h := sha256.Sum256([]byte(strings.Join([]string{c.Profile.ID, x.Path, x.Database, f.Enc, fmt.Sprint(x.Continue, f.Size, f.Mod.UnixNano())}, "\x00")))
	return hex.EncodeToString(h[:16])
}

func blocked(c *connection.Conn, u sqlscript.Unit, i sqlscript.Info) error {
	if !c.ReadOnly() || i.AllowedReadOnly() {
		return nil
	}
	e := domain.NewError(domain.CodeReadOnly, "%s hanya baca, dan perintah di baris %d belum terbukti cuma membaca data", c.Profile.Name, u.Line)
	e.Line = u.Line
	return e
}

// ScanScript reads the whole file, checks every boundary and lists what
// deserves attention. Nothing is executed.
func (s *Service) ScanScript(c *connection.Conn, x Script) (Status, error) {
	f, err := sqlfile.Stream(x.Path, x.Encoding)
	if err != nil {
		return Status{}, err
	}
	d := c.Profile.Engine.Dialect()
	return s.start(Status{Kind: "scan", ProfileID: c.Profile.ID, Path: x.Path, Source: c.Profile.Name, Total: f.Size}, func(t task) error {
		defer f.Close()
		r := &Scan{Reasons: []Problem{}, Encoding: f.Enc}
		st := sqlscript.NewStream(f, d)
		for {
			if t.ctx.Err() != nil {
				return t.ctx.Err()
			}
			u, err := st.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			i := sqlscript.Classify(u.Text, d)
			if err := blocked(c, u, i); err != nil {
				return err
			}
			r.Units++
			switch {
			case i.Class == sqlscript.Unknown:
				r.Unknown++
			case !i.AllowedReadOnly():
				r.Writes++
			}
			if i.Destructive != "" {
				if r.Danger++; len(r.Reasons) < 20 {
					r.Reasons = append(r.Reasons, Problem{u.Line, i.Destructive})
				}
			}
			t.st.Rows, t.st.Bytes = r.Units, f.Consumed()
			t.tick()
		}
		if r.Units == 0 {
			return domain.NewError(domain.CodeValidation, "File ini tidak berisi perintah")
		}
		r.Token = scriptToken(c, x, f)
		s.mu.Lock()
		s.scans[r.Token] = t.st.ID
		s.mu.Unlock()
		t.st.Bytes, t.st.Scan = f.Size, r
		return nil
	}), nil
}

// RunScript executes a scanned file statement by statement on one connection.
func (s *Service) RunScript(c *connection.Conn, x Script, token string) (Status, error) {
	f, err := sqlfile.Stream(x.Path, x.Encoding)
	if err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	ok := s.scans[token] != "" && token == scriptToken(c, x, f)
	delete(s.scans, token)
	s.mu.Unlock()
	if !ok {
		_ = f.Close()
		return Status{}, domain.NewError(domain.CodeConfirm, "File atau pilihannya berubah sejak dicek. Cek lagi filenya.")
	}
	return s.start(Status{Kind: "script", ProfileID: c.Profile.ID, Path: x.Path, Source: c.Profile.Name, Total: f.Size}, func(t task) error {
		defer f.Close()
		return runScript(t, c, x, f)
	}), nil
}

type scriptSink struct {
	st   *Status
	line int
}

func (k *scriptSink) Columns([]domain.ResultColumn) {}
func (k *scriptSink) Row([]domain.Cell) bool        { return false }
func (k *scriptSink) EndResult()                    {}
func (k *scriptSink) Affected(int64)                {}
func (k *scriptSink) Message(sev, text string, _, _ int) {
	if sev != "info" {
		k.st.problem(k.line, text)
	}
}

func runScript(t task, c *connection.Conn, x Script, f *sqlfile.Reader) error {
	conn, err := c.DB.Conn(t.ctx)
	if err != nil {
		return c.Adapter.MapError(err)
	}
	defer connection.Discard(conn)
	if err := c.Adapter.InitSession(t.ctx, conn, x.Database); err != nil {
		return c.Adapter.MapError(err)
	}
	if c.ReadOnly() {
		if err := c.Adapter.SetReadOnly(t.ctx, conn, true); err != nil {
			return c.Adapter.MapError(err)
		}
	}
	id, err := c.Adapter.SessionID(t.ctx, conn)
	if err != nil {
		return c.Adapter.MapError(err)
	}
	// Cancelling interrupts the statement; the context ends only if that fails,
	// so that the outcome stays known.
	run, kill := context.WithCancel(context.Background())
	defer kill()
	stop := context.AfterFunc(t.ctx, func() {
		if err := c.Adapter.Interrupt(context.WithoutCancel(run), c.DB, id); err != nil {
			kill()
		}
	})
	defer stop()
	d := c.Profile.Engine.Dialect()
	st := sqlscript.NewStream(f, d)
	sink := &scriptSink{st: t.st}
	open := false
	done := func() string {
		if t.st.Rows == 0 {
			return "Belum ada perintah yang selesai sebelum itu."
		}
		return fmt.Sprintf("%d perintah sebelumnya sudah dijalankan dan tidak dikembalikan.", t.st.Rows)
	}
	for {
		if t.ctx.Err() != nil {
			t.st.Notes = append(t.st.Notes, fmt.Sprintf("Berhenti setelah %d perintah. Perubahannya tetap ada, kecuali skripnya sendiri membuka transaksi.", t.st.Rows))
			return t.ctx.Err()
		}
		u, err := st.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			e := *domain.AsError(err)
			e.Hint = done()
			return &e
		}
		i := sqlscript.Classify(u.Text, d)
		if err := blocked(c, u, i); err != nil { // the lock may have come back meanwhile
			return err
		}
		sink.line = u.Line
		for range max(u.Repeat, 1) {
			if t.ctx.Err() != nil {
				break
			}
			err := c.Adapter.Run(run, conn, adapter.RunRequest{SQL: u.Text, UseExec: d == domain.DialectMySQL && i.Class == sqlscript.Write, CellLimit: 16}, sink)
			if err == nil || errors.Is(err, adapter.ErrAbandon) {
				continue
			}
			e := *c.Adapter.MapError(err)
			line := u.Line
			if e.Line > 0 {
				line += e.Line - 1
			}
			e.Line = line
			if t.ctx.Err() != nil && certain(&e) || e.Code == domain.CodeCancelled {
				break
			}
			if !certain(&e) {
				e.Code, e.Message = domain.CodeUnknown, fmt.Sprintf("Koneksi terputus di baris %d. Perintahnya bisa jadi sudah jalan, bisa jadi belum: %s", line, e.Message)
				e.Hint = done()
				return &e
			}
			t.st.Failed++
			t.st.problem(line, e.Message)
			if !x.Continue {
				e.Message, e.Hint = fmt.Sprintf("Baris %d: %s", line, e.Message), done()
				return &e
			}
		}
		// MySQL does not report open transactions, so follow the statements.
		if i.Class == sqlscript.Transaction {
			switch i.Verb {
			case "BEGIN", "START":
				open = true
			case "COMMIT", "ROLLBACK":
				open = false
			}
		} else if i.Class == sqlscript.DDL {
			open = false // MySQL commits before DDL
		}
		if t.ctx.Err() == nil {
			t.st.Rows++
		}
		t.st.Bytes = f.Consumed()
		t.tick()
	}
	t.st.Bytes = f.Size
	if s, err := c.Adapter.State(run, conn); err == nil && s.InTransaction != nil {
		open = *s.InTransaction
	}
	if open {
		t.st.Notes = append(t.st.Notes, "Skripnya meninggalkan transaksi terbuka. Transaksi itu sudah di-rollback.")
	}
	return nil
}
