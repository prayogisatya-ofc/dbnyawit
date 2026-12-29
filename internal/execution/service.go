// Package execution runs SQL as cancellable jobs on pinned sessions.
//
// Nothing here ever repeats a statement: when the connection is lost during a
// write the outcome is reported as unknown.
package execution

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlscript"
)

// cancelGrace is how long the server may take to stop before the client
// closes the connection.
const cancelGrace = 5 * time.Second

type session struct {
	SessionInfo
	mu       sync.Mutex // held while a job runs; guards every field but pub
	pub      atomic.Pointer[SessionInfo]
	conn     *sql.Conn
	owner    *connection.Conn
	readOnly bool
	sqlMode  string
}

// publish makes the current state readable without the lock.
func (ses *session) publish() { i := ses.SessionInfo; ses.pub.Store(&i) }

type HistoryEntry struct {
	ProfileID, Database, SQL, Status string
	StartedAt                        time.Time
	DurationMS                       float64
}

type Service struct {
	mgr       *connection.Manager
	Emit      func(Snapshot)
	OnHistory func(HistoryEntry)
	OnDDL     func(profileID string)

	mu       sync.Mutex
	jobs     map[string]*Job
	tabJob   map[string]string // latest job per tab
	sessions map[string]*session
	seq      int
}

func New(m *connection.Manager) *Service {
	return &Service{mgr: m, Emit: func(Snapshot) {}, OnHistory: func(HistoryEntry) {}, OnDDL: func(string) {},
		jobs: map[string]*Job{}, tabJob: map[string]string{}, sessions: map[string]*session{}}
}

type Mode string

const (
	ModeSelection Mode = "selection"
	ModeStatement Mode = "statement" // the statement at Cursor
	ModeScript    Mode = "script"
)

type Request struct {
	TabID     string `json:"tabId"`
	ProfileID string `json:"profileId"`
	Database  string `json:"database"` // what the tab shows; must match the session
	SQL       string `json:"sql"`
	Mode      Mode   `json:"mode"`
	Cursor    int    `json:"cursor"`    // UTF-16 offset, statement mode
	FirstLine int    `json:"firstLine"` // 1-based line of SQL in the editor
	MaxRows   int    `json:"maxRows"`
	// Continue runs the remaining units after an error.
	Continue bool `json:"continue"`
	// Confirm is the token from a previous Confirmation for this exact request.
	Confirm string `json:"confirm"`
}

// Confirmation asks the user to review a risky request.
type Confirmation struct {
	Token    string   `json:"token"`
	Reasons  []string `json:"reasons"`
	Target   string   `json:"target"` // profile, server and database
	SQL      string   `json:"sql"`
	Severity string   `json:"severity"` // danger on production
}

type StartResult struct {
	Job     *Snapshot     `json:"job"`
	Confirm *Confirmation `json:"confirm"`
}

func (r Request) token() string {
	h := sha256.Sum256([]byte(strings.Join([]string{r.TabID, r.ProfileID, r.Database, string(r.Mode), fmt.Sprint(r.Cursor), r.SQL}, "\x00")))
	return hex.EncodeToString(h[:16])
}

type unit struct {
	sqlscript.Unit
	info sqlscript.Info
}

// plan validates the whole request before anything runs.
func plan(c *connection.Conn, r Request) ([]unit, []string, error) {
	d := c.Adapter.Engine().Dialect()
	var units []sqlscript.Unit
	var err error
	if r.Mode == ModeStatement {
		var u sqlscript.Unit
		u, err = sqlscript.Locate(r.SQL, d, sqlscript.UTF16ToByte(r.SQL, r.Cursor))
		units = []sqlscript.Unit{u}
	} else {
		units, err = sqlscript.Split(r.SQL, d)
	}
	base := max(r.FirstLine, 1) - 1
	if err != nil {
		e := domain.AsError(err)
		if e.Line > 0 {
			e.Line += base
		}
		return nil, nil, e
	}
	if len(units) == 0 {
		return nil, nil, domain.NewError(domain.CodeValidation, "Tidak ada yang bisa dijalankan")
	}
	ro := c.ReadOnly()
	var out []unit
	var reasons []string
	writes := 0
	for i, u := range units {
		u.Line += base
		info := sqlscript.Classify(u.Text, d)
		if ro && !info.AllowedReadOnly() {
			why := info.Reason
			if why == "" {
				why = info.Verb + " mengubah data atau struktur"
			}
			e := domain.NewError(domain.CodeReadOnly, "Ditolak: koneksi ini hanya baca. Perintah di baris %d: %s. Tidak ada yang dijalankan.", u.Line, strings.TrimSpace(why))
			if info.Reason == "" {
				e.Message = fmt.Sprintf("Ditolak: koneksi ini hanya baca (%s di baris %d). Tidak ada yang dijalankan.", info.Verb, u.Line)
			}
			e.Line, e.Batch = u.Line, i+1
			e.Hint = "Buka kuncinya kalau kamu memang mau mengubah database ini."
			return nil, nil, e
		}
		if info.Destructive != "" {
			reasons = append(reasons, fmt.Sprintf("Baris %d: %s", u.Line, info.Destructive))
		}
		if u.Repeat > 1 {
			reasons = append(reasons, fmt.Sprintf("Baris %d: batch ini dijalankan %d kali (GO %d)", u.Line, u.Repeat, u.Repeat))
		}
		if !info.AllowedReadOnly() {
			writes++
		}
		out = append(out, unit{u, info})
	}
	if writes > 0 && c.Profile.Environment == domain.EnvProduction {
		reasons = append([]string{fmt.Sprintf("%d dari %d perintah bisa mengubah database PRODUCTION", writes, len(out))}, reasons...)
	}
	return out, reasons, nil
}

func (s *Service) Start(r Request) (StartResult, error) {
	c, err := s.mgr.Get(r.ProfileID)
	if err != nil {
		return StartResult{}, err
	}
	units, reasons, err := plan(c, r)
	if err != nil {
		return StartResult{}, err
	}
	s.mu.Lock()
	ses := s.sessions[r.TabID]
	if ses == nil {
		ses = &session{SessionInfo: SessionInfo{TabID: r.TabID, ProfileID: r.ProfileID, Database: r.Database, Tx: TxNone, AutoCommit: true}, owner: c}
		ses.publish()
		s.sessions[r.TabID] = ses
	}
	s.mu.Unlock()
	if !ses.mu.TryLock() {
		return StartResult{}, domain.NewError(domain.CodeConflict, "Tab ini masih menjalankan query")
	}
	started := false
	defer func() {
		if !started {
			ses.mu.Unlock()
		}
	}()
	if ses.Open && (ses.ProfileID != r.ProfileID || ses.Database != r.Database) {
		e := domain.NewError(domain.CodeConflict, "Tab menampilkan %q, tapi sesinya ada di %q. Tidak ada yang dijalankan.", r.Database, ses.Database)
		e.Hint = "Pilih lagi databasenya, baru jalankan."
		return StartResult{}, e
	}
	if len(reasons) > 0 && r.Confirm != r.token() {
		sev := "warning"
		if c.Profile.Environment == domain.EnvProduction {
			sev = "danger"
		}
		text := r.SQL
		if r.Mode == ModeStatement {
			text = units[0].Text
		}
		if len(text) > 20000 {
			text = strings.ToValidUTF8(text[:20000], "") + "\n…"
		}
		return StartResult{Confirm: &Confirmation{Token: r.token(), Reasons: reasons, SQL: text, Severity: sev,
			Target: fmt.Sprintf("%s — %s:%d / %s", c.Profile.Name, c.Profile.Host, c.Profile.Port, r.Database)}}, nil
	}
	started = true
	ses.owner, ses.ProfileID = c, r.ProfileID
	if !ses.Open {
		ses.Database = r.Database
	}
	j := s.newJob("sql", r.TabID, c, r.Database, r.MaxRows, len(units))
	go s.runScript(j, c, ses, units, r)
	snap := j.Snapshot()
	return StartResult{Job: &snap}, nil
}

// StartQuery runs one generated, parameterized read on a pool connection.
func (s *Service) StartQuery(kind, tabID, profileID, database, q string, args []any, maxRows int) (Snapshot, error) {
	c, err := s.mgr.Get(profileID)
	if err != nil {
		return Snapshot{}, err
	}
	j := s.newJob(kind, tabID, c, database, maxRows, 1)
	go s.runPooled(j, c, q, args)
	return j.Snapshot(), nil
}

func (s *Service) newJob(kind, tabID string, c *connection.Conn, database string, maxRows, units int) *Job {
	if maxRows <= 0 {
		maxRows = 1000
	}
	j := &Job{emit: s.Emit, maxRows: min(maxRows, 100000), done: make(chan struct{}), started: time.Now(), unit: 1, dialect: c.Profile.Engine.Dialect()}
	j.snap = Snapshot{Kind: kind, TabID: tabID, ProfileID: c.Profile.ID, Database: database, State: Queued,
		StartedAt: domain.NowUTC(), Units: units, Messages: []Message{}}
	s.mu.Lock()
	s.seq++
	j.snap.ID = fmt.Sprintf("job-%d", s.seq)
	slot := tabID
	if kind != "sql" {
		slot = tabID + "/" + kind
	}
	prev := s.tabJob[slot]
	s.tabJob[slot] = j.snap.ID
	s.jobs[j.snap.ID] = j
	s.mu.Unlock()
	if prev != "" {
		s.Release(prev)
	}
	return j
}

// runCtx prepares cancellation and the query timeout. stop must be called.
func (s *Service) runCtx(j *Job, c *connection.Conn, sessionID string) (ctx context.Context, kill context.CancelFunc, stop func()) {
	ctx, kill = context.WithCancel(context.Background())
	var once sync.Once
	interrupt := func() {
		once.Do(func() {
			go func() {
				ictx, cancel := context.WithTimeout(context.Background(), cancelGrace)
				defer cancel()
				if err := c.Adapter.Interrupt(ictx, c.DB, sessionID); err != nil {
					kill() // ErrUseContext, or the polite way failed
					return
				}
				select {
				case <-j.done:
				case <-ictx.Done():
					kill()
				}
			}()
		})
	}
	j.mu.Lock()
	j.interrupt = interrupt
	already := j.cancelled
	j.mu.Unlock()
	if already {
		interrupt()
	}
	var timer *time.Timer
	if c.Profile.QueryTimeout > 0 {
		timer = time.AfterFunc(time.Duration(c.Profile.QueryTimeout)*time.Second, func() {
			j.mu.Lock()
			j.timedOut = true
			j.mu.Unlock()
			interrupt()
		})
	}
	return ctx, kill, func() {
		if timer != nil {
			timer.Stop()
		}
		j.mu.Lock()
		j.interrupt = nil
		j.mu.Unlock()
		kill()
	}
}

func (j *Job) isCancelled() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cancelled || j.timedOut
}

// waitSlot queues the job; false means it was cancelled while waiting.
func (j *Job) waitSlot(c *connection.Conn) bool {
	stop := make(chan struct{})
	j.mu.Lock()
	var once sync.Once
	j.interrupt = func() { once.Do(func() { close(stop) }) }
	if j.cancelled {
		j.interrupt()
	}
	j.mu.Unlock()
	select {
	case <-stop:
		return false
	default:
	}
	select {
	case c.Jobs <- struct{}{}:
		return true
	case <-stop:
		return false
	}
}

func (j *Job) finish(st State, err *domain.Error) {
	j.mu.Lock()
	if st == Completed && err != nil {
		st = Failed
	}
	j.snap.State, j.snap.Error = st, err
	j.snap.ElapsedMS = float64(time.Since(j.started).Microseconds()) / 1000
	if j.hidden > 0 {
		j.snap.Messages = append(j.snap.Messages, Message{Severity: "warning", Unit: j.unit, Text: fmt.Sprintf("%d pesan lagi tidak ditampilkan", j.hidden)})
	}
	j.interrupt = nil
	j.mu.Unlock()
	close(j.done)
	j.notify(true)
}

func (s *Service) openSession(ctx context.Context, c *connection.Conn, ses *session) error {
	conn, err := c.AcquireSession(ctx)
	if err != nil {
		return err
	}
	fail := func(err error) error { c.ReleaseSession(conn); return err }
	if ses.SessionID, err = c.Adapter.SessionID(ctx, conn); err != nil {
		return fail(err)
	}
	if err := c.Adapter.InitSession(ctx, conn, ses.Database); err != nil {
		return fail(err)
	}
	ses.conn, ses.Open, ses.Tx, ses.AutoCommit, ses.readOnly = conn, true, TxNone, true, false
	return s.refresh(ctx, c, ses, nil)
}

func (s *Service) dropSession(c *connection.Conn, ses *session) {
	if ses.conn != nil {
		c.ReleaseSession(ses.conn)
	}
	ses.conn, ses.Open, ses.Tx, ses.AutoCommit, ses.SessionID = nil, false, TxNone, true, ""
	ses.publish()
}

// refresh reads the session state from the server.
func (s *Service) refresh(ctx context.Context, c *connection.Conn, ses *session, j *Job) error {
	st, err := c.Adapter.State(ctx, ses.conn)
	if err != nil {
		return err
	}
	ses.Database, ses.sqlMode = st.Database, st.SQLMode
	if st.InTransaction != nil {
		ses.Tx = TxNone
		if *st.InTransaction {
			ses.Tx = TxActive
		}
	}
	if j != nil {
		for _, w := range st.Warnings {
			j.addMessage(Message{Severity: "warning", Text: w})
		}
	}
	return nil
}

// runScript owns ses.mu and releases it just before the job is reported as
// finished, so that the tab can run again as soon as the user sees the result.
func (s *Service) runScript(j *Job, c *connection.Conn, ses *session, units []unit, r Request) {
	hist := func() {
		sn := j.Snapshot()
		s.OnHistory(HistoryEntry{ProfileID: r.ProfileID, Database: r.Database, SQL: historySQL(units), Status: string(sn.State), StartedAt: j.started, DurationMS: sn.ElapsedMS})
	}
	defer hist()
	end := func(st State, err *domain.Error) {
		info := ses.SessionInfo
		ses.publish()
		j.mu.Lock()
		j.snap.Session = &info
		ddl := j.snap.DDL
		j.mu.Unlock()
		ses.mu.Unlock()
		j.finish(st, err)
		if ddl {
			s.OnDDL(r.ProfileID)
		}
	}
	if !j.waitSlot(c) {
		end(Cancelled, domain.NewError(domain.CodeCancelled, "Dibatalkan sebelum mulai. Tidak ada yang dijalankan."))
		return
	}
	defer func() { <-c.Jobs }()
	j.setState(Running)

	setup, cancelSetup := context.WithTimeout(context.Background(), time.Duration(c.Profile.ConnectTimeout)*time.Second)
	defer cancelSetup()
	if !ses.Open {
		if err := s.openSession(setup, c, ses); err != nil {
			e := c.Adapter.MapError(err)
			end(Failed, e)
			return
		}
	}
	if ro := c.ReadOnly(); ro != ses.readOnly {
		if err := c.Adapter.SetReadOnly(setup, ses.conn, ro); err != nil {
			s.dropSession(c, ses)
			end(Failed, c.Adapter.MapError(err))
			return
		}
		ses.readOnly = ro
	}
	if strings.Contains(ses.sqlMode, "NO_BACKSLASH_ESCAPES") && strings.Contains(r.SQL, `\`) {
		end(Failed, domain.NewError(domain.CodeUnsupported, `Sesi ini pakai NO_BACKSLASH_ESCAPES dan skripnya berisi "\", jadi batas antarperintah tidak jelas. Tidak ada yang dijalankan.`))
		return
	}

	if u := units[0]; len(units) == 1 && u.Repeat == 1 && u.info.Class == sqlscript.Read && u.info.Single {
		j.reader = u.Text
	}
	ctx, kill, stop := s.runCtx(j, c, ses.SessionID)
	defer stop()
	var first *domain.Error
	state := Completed
loop:
	for i, u := range units {
		for rep := range u.Repeat {
			if j.isCancelled() {
				state = Cancelled
				first = domain.NewError(domain.CodeCancelled, "Dibatalkan. %d dari %d perintah sudah terlanjur jalan.", i, len(units))
				break loop
			}
			j.mu.Lock()
			j.unit, j.lineBase = i+1, u.Line-1
			j.mu.Unlock()
			err := c.Adapter.Run(ctx, ses.conn, adapter.RunRequest{
				SQL: u.Text, Abandon: u.info.Single, CellLimit: cellLimit, OnAbandon: s.abandon(c, ses.SessionID, kill),
				UseExec: useExec(c, u),
			}, j)
			if errors.Is(err, adapter.ErrAbandon) {
				err = nil
				if ctx.Err() != nil { // the context was the way to stop the server
					stop()
					ctx, kill, stop = s.runCtx(j, c, ses.SessionID)
					defer stop()
				}
			}
			trackTx(ses, u.info)
			if u.info.Class == sqlscript.DDL || u.info.Class == sqlscript.Unknown {
				j.mu.Lock()
				j.snap.DDL = true
				j.mu.Unlock()
			}
			if err == nil {
				if j.isCancelled() && i == len(units)-1 {
					j.addMessage(Message{Severity: "warning", Line: u.Line, Text: "Sudah diminta stop, tapi kata server perintah ini selesai tanpa error. " +
						"Cek hasilnya: fungsi seperti SLEEP dan BENCHMARK selesai lebih cepat kalau dihentikan."})
				}
				continue
			}
			e := c.Adapter.MapError(err)
			e.Batch = i + 1
			if e.Line > 0 {
				e.Line += u.Line - 1
			} else {
				e.Line = u.Line
			}
			if line := mysqlLine(e.Message); e.EngineCode == 1064 && line > 0 {
				e.Line = u.Line + line - 1
			}
			var fatal bool
			state, e, fatal = s.outcome(j, c, ses, u.info, e, i, len(units))
			if first == nil {
				first = e
			}
			if fatal || state != Failed || !r.Continue {
				break loop
			}
			j.addMessage(Message{Severity: "error", Text: e.Message, Code: e.EngineCode, Line: e.Line, Help: e.Help})
			_ = rep
		}
		j.mu.Lock()
		j.snap.UnitsDone = i + 1
		j.mu.Unlock()
	}
	if ses.Open {
		pctx, cancel := context.WithTimeout(context.Background(), cancelGrace)
		defer cancel()
		if err := s.refresh(pctx, c, ses, j); err != nil {
			hadTx := ses.Tx != TxNone
			s.dropSession(c, ses)
			txt := "Sesi terputus setelah query. Tabel sementara, variabel, dan pengaturan di tab ini hilang."
			if hadTx {
				txt += " Transaksi yang masih terbuka sudah di-rollback server."
			}
			j.addMessage(Message{Severity: "warning", Text: txt})
		}
	}
	end(state, first)
}

func (s *Service) abandon(c *connection.Conn, sessionID string, kill context.CancelFunc) func() {
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), cancelGrace)
		defer cancel()
		if err := c.Adapter.Interrupt(ctx, c.DB, sessionID); err != nil {
			kill()
		}
	}
}

// outcome decides what an error means for the data and for the session.
func (s *Service) outcome(j *Job, c *connection.Conn, ses *session, info sqlscript.Info, e *domain.Error, i, n int) (State, *domain.Error, bool) {
	j.mu.Lock()
	asked, timedOut := j.cancelled, j.timedOut
	j.mu.Unlock()
	alive := false
	if e.Code != domain.CodeNetwork {
		ctx, cancel := context.WithTimeout(context.Background(), cancelGrace)
		_, err := c.Adapter.SessionID(ctx, ses.conn)
		cancel()
		alive = err == nil
	}
	if !alive {
		hadTx := ses.Tx == TxActive
		s.dropSession(c, ses)
		if info.Class == sqlscript.Read || info.Class == sqlscript.Session {
			if asked {
				return Cancelled, domain.NewError(domain.CodeCancelled, "Dibatalkan dengan menutup koneksi. Kalau dijalankan lagi, sesi baru dibuka."), true
			}
			return Failed, e, true
		}
		u := domain.WrapError(domain.CodeUnknown, e, "Koneksi terputus waktu %s lagi jalan, jadi belum pasti sudah berefek atau belum. Perintahnya tidak diulang.", verb(info))
		if hadTx && info.Class != sqlscript.Transaction && info.Class != sqlscript.DDL {
			u.Message += " Transaksi yang terbuka biasanya di-rollback server."
		}
		u.Hint, u.Line, u.Batch = "Cek datanya dulu sebelum menjalankan lagi.", e.Line, e.Batch
		return UnknownOutcome, u, true
	}
	if asked || timedOut {
		if e.Code != domain.CodeCancelled && e.Code != domain.CodeTimeout {
			return Failed, e, false // a genuine error won the race
		}
		msg, code, st := "Dibatalkan: server sudah menghentikan perintahnya.", domain.CodeCancelled, Cancelled
		if timedOut {
			msg, code, st = fmt.Sprintf("Dihentikan karena lewat batas waktu query %d detik.", c.Profile.QueryTimeout), domain.CodeTimeout, Failed
		}
		if i > 0 {
			msg += fmt.Sprintf(" %d dari %d perintah sudah terlanjur jalan.", i, n)
		}
		ne := domain.WrapError(code, e, "%s", msg)
		ne.Line, ne.Batch = e.Line, e.Batch
		return st, ne, true
	}
	return Failed, e, false
}

func verb(i sqlscript.Info) string {
	if i.Verb == "" {
		return "perintah itu"
	}
	return i.Verb
}

// useExec picks the call that reports affected rows for MySQL.
func useExec(c *connection.Conn, u unit) bool {
	if c.Adapter.Engine().Dialect() != domain.DialectMySQL {
		return false
	}
	return u.info.Class == sqlscript.Write && u.info.Verb != "ANALYZE" && !strings.Contains(strings.ToUpper(u.Text), "RETURNING")
}

// trackTx follows transactions on servers that do not report them (MySQL).
func trackTx(ses *session, i sqlscript.Info) {
	switch {
	case i.Verb == "BEGIN" || i.Verb == "START":
		ses.Tx = TxActive
	case i.Verb == "COMMIT" || i.Verb == "ROLLBACK":
		ses.Tx = TxNone
	case i.Class == sqlscript.DDL:
		ses.Tx = TxNone // implicit commit
	case i.Class == sqlscript.Unknown && ses.Tx == TxNone:
		ses.Tx = TxUnknown // e.g. CALL may leave one open
	case !ses.AutoCommit && (i.Class == sqlscript.Read || i.Class == sqlscript.Write):
		ses.Tx = TxActive
	}
}

// mysqlLine reads "… at line N" from a syntax error.
func mysqlLine(msg string) int {
	i := strings.LastIndex(msg, "at line ")
	if i < 0 {
		return 0
	}
	n := 0
	_, _ = fmt.Sscanf(msg[i+8:], "%d", &n)
	return n
}

func historySQL(units []unit) string {
	var b strings.Builder
	for _, u := range units {
		if b.Len() > 0 {
			b.WriteString(";\n")
		}
		if b.Len()+len(u.Text) > 64<<10 {
			b.WriteString("-- (dipotong)")
			break
		}
		b.WriteString(u.Text)
	}
	return b.String()
}

func (s *Service) runPooled(j *Job, c *connection.Conn, q string, args []any) {
	if !j.waitSlot(c) {
		j.finish(Cancelled, domain.NewError(domain.CodeCancelled, "Dibatalkan"))
		return
	}
	defer func() { <-c.Jobs }()
	j.setState(Running)
	fail := func(err error) {
		e := c.Adapter.MapError(err)
		st := Failed
		if j.isCancelled() {
			j.mu.Lock()
			timedOut := j.timedOut
			j.mu.Unlock()
			st, e = Cancelled, domain.NewError(domain.CodeCancelled, "Dibatalkan")
			if timedOut {
				st, e = Failed, domain.NewError(domain.CodeTimeout, "Dihentikan karena lewat batas waktu query %d detik", c.Profile.QueryTimeout)
			}
		}
		j.finish(st, e)
	}
	setup, cancel := context.WithTimeout(context.Background(), time.Duration(c.Profile.ConnectTimeout)*time.Second)
	defer cancel()
	conn, err := c.DB.Conn(setup)
	if err != nil {
		fail(err)
		return
	}
	defer conn.Close()
	id, err := c.Adapter.SessionID(setup, conn)
	if err != nil {
		fail(err)
		return
	}
	ctx, kill, stop := s.runCtx(j, c, id)
	defer stop()
	err = c.Adapter.Run(ctx, conn, adapter.RunRequest{SQL: q, Args: args, Abandon: true, CellLimit: cellLimit, OnAbandon: s.abandon(c, id, kill)}, j)
	if err != nil && !errors.Is(err, adapter.ErrAbandon) {
		fail(err)
		return
	}
	j.mu.Lock()
	j.snap.UnitsDone = 1
	j.mu.Unlock()
	j.finish(Completed, nil)
}

func (s *Service) Job(id string) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j, nil
	}
	return nil, domain.NewError(domain.CodeConflict, "Hasil ini sudah tidak tersedia")
}

// Cancel asks the server to stop. The job reports the real outcome later.
func (s *Service) Cancel(id string) error {
	j, err := s.Job(id)
	if err != nil {
		return err
	}
	j.mu.Lock()
	if j.snap.State.Final() || j.cancelled {
		j.mu.Unlock()
		return nil
	}
	j.cancelled = true
	j.snap.State = CancelRequested
	f := j.interrupt
	j.mu.Unlock()
	j.notify(true)
	if f != nil {
		f()
	}
	return nil
}

// Release cancels a job if needed and frees its rows.
func (s *Service) Release(id string) {
	s.mu.Lock()
	j := s.jobs[id]
	delete(s.jobs, id)
	s.mu.Unlock()
	if j == nil {
		return
	}
	j.mu.Lock()
	final, f := j.snap.State.Final(), j.interrupt
	if !final {
		j.cancelled = true
	}
	j.mu.Unlock()
	if !final {
		if f != nil {
			f()
		}
		go func() { <-j.done; j.release() }()
		return
	}
	j.release()
}

// Counts supports leak checks.
func (s *Service) Counts() (jobs, sessions int, bytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.sessions {
		if x.pub.Load().Open {
			sessions++
		}
	}
	return len(s.jobs), sessions, globalMem.Load()
}
