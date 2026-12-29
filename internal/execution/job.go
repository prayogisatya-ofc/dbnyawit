package execution

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

type State string

const (
	Queued          State = "queued"
	Running         State = "running"
	Streaming       State = "streaming"
	CancelRequested State = "cancel-requested"
	Completed       State = "completed"
	Failed          State = "failed"
	Cancelled       State = "cancelled"
	UnknownOutcome  State = "unknown-outcome"
)

func (s State) Final() bool {
	return s == Completed || s == Failed || s == Cancelled || s == UnknownOutcome
}

// Memory budgets for buffered rows.
const (
	JobMemory    = 32 << 20
	GlobalMemory = 128 << 20
	cellLimit    = 1 << 20 // stored per cell
	PreviewLimit = 4 << 10 // sent per cell in a page
	pageBytes    = 1 << 20
	MaxMessages  = 1000
)

var globalMem atomic.Int64

type Message struct {
	Severity string `json:"severity"` // info, warning, error
	Text     string `json:"text"`
	Code     int    `json:"code,omitempty"`
	Line     int    `json:"line,omitempty"`
	Unit     int    `json:"unit"`           // 1-based
	Help     string `json:"help,omitempty"` // what a server error means
}

type Result struct {
	Columns  []domain.ResultColumn `json:"columns"`
	RowCount int                   `json:"rowCount"`
	// Truncated explains why rows are missing; empty when complete.
	Truncated string `json:"truncated"`
	Unit      int    `json:"unit"`
	// Rerun tells that the query can safely run again to export every row.
	Rerun bool   `json:"rerun"`
	sql   string // only when Rerun
	rows  [][]domain.Cell
}

type TxState string

const (
	TxNone    TxState = "none"
	TxActive  TxState = "active"
	TxUnknown TxState = "unknown" // the server does not tell and the script may have opened one
)

type SessionInfo struct {
	TabID      string  `json:"tabId"`
	ProfileID  string  `json:"profileId"`
	Database   string  `json:"database"`
	SessionID  string  `json:"sessionId"`
	Tx         TxState `json:"tx"`
	AutoCommit bool    `json:"autoCommit"`
	Open       bool    `json:"open"`
}

// Snapshot is the state of a job without its rows.
type Snapshot struct {
	ID        string        `json:"id"`
	Kind      string        `json:"kind"` // sql, browse, count
	TabID     string        `json:"tabId"`
	ProfileID string        `json:"profileId"`
	Database  string        `json:"database"`
	State     State         `json:"state"`
	StartedAt string        `json:"startedAt"`
	ElapsedMS float64       `json:"elapsedMs"`
	Units     int           `json:"units"`
	UnitsDone int           `json:"unitsDone"`
	Results   []Result      `json:"results"`
	Messages  []Message     `json:"messages"`
	Error     *domain.Error `json:"error"`
	Session   *SessionInfo  `json:"session"`
	DDL       bool          `json:"ddl"` // metadata may have changed
}

type Job struct {
	reader    string // the text, when the whole script is one reading statement
	dialect   domain.Dialect
	mu        sync.Mutex
	snap      Snapshot
	results   []*Result
	mem       int64
	started   time.Time
	lastEmit  time.Time
	emit      func(Snapshot)
	maxRows   int
	cancelled bool
	timedOut  bool
	interrupt func()
	done      chan struct{}
	released  bool
	unit      int
	lineBase  int
	hidden    int // messages dropped over MaxMessages
}

func (j *Job) snapshotLocked() Snapshot {
	s := j.snap
	if !s.State.Final() {
		s.ElapsedMS = float64(time.Since(j.started).Microseconds()) / 1000
	}
	s.Results = make([]Result, len(j.results))
	for i, r := range j.results {
		s.Results[i] = Result{Columns: r.Columns, RowCount: r.RowCount, Truncated: r.Truncated, Unit: r.Unit, Rerun: r.Rerun}
	}
	s.Messages = append([]Message{}, s.Messages...)
	if s.Session != nil {
		c := *s.Session
		s.Session = &c
	}
	return s
}

func (j *Job) Snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snapshotLocked()
}

// notify emits at most every 150 ms unless forced.
func (j *Job) notify(force bool) {
	j.mu.Lock()
	if !force && time.Since(j.lastEmit) < 150*time.Millisecond {
		j.mu.Unlock()
		return
	}
	j.lastEmit = time.Now()
	s := j.snapshotLocked()
	j.mu.Unlock()
	j.emit(s)
}

func (j *Job) setState(s State) {
	j.mu.Lock()
	if j.snap.State.Final() || (j.snap.State == CancelRequested && !s.Final()) {
		j.mu.Unlock()
		return
	}
	j.snap.State = s
	j.mu.Unlock()
	j.notify(true)
}

// ---- adapter.Sink ----

func (j *Job) Columns(cols []domain.ResultColumn) {
	j.mu.Lock()
	j.results = append(j.results, &Result{Columns: cols, Unit: j.unit, Rerun: j.reader != "", sql: j.reader})
	j.mu.Unlock()
	j.setState(Streaming)
}

func (j *Job) Row(cells []domain.Cell) bool {
	n := int64(24)
	for _, c := range cells {
		n += int64(c.Mem())
	}
	j.mu.Lock()
	r := j.results[len(j.results)-1]
	switch {
	case r.Truncated != "":
	case len(r.rows) >= j.maxRows:
		r.Truncated = "batas baris"
	case j.mem+n > JobMemory || globalMem.Load()+n > GlobalMemory:
		r.Truncated = "batas memori"
	default:
		r.rows = append(r.rows, cells)
		r.RowCount = len(r.rows)
		j.mem += n
		globalMem.Add(n)
	}
	ok := r.Truncated == ""
	j.mu.Unlock()
	j.notify(false)
	return ok
}

func (j *Job) EndResult() { j.notify(false) }

func (j *Job) Affected(n int64) {
	j.addMessage(Message{Severity: "info", Text: itoa(n) + " baris kena"})
}

func (j *Job) Message(severity, text string, code, line int) {
	if line > 0 {
		line += j.lineBase
	}
	m := Message{Severity: severity, Text: text, Code: code, Line: line}
	if severity == "error" {
		m.Help = adapter.Explain(j.dialect, code)
	}
	j.addMessage(m)
}

func (j *Job) addMessage(m Message) {
	j.mu.Lock()
	m.Unit = j.unit
	if len(j.snap.Messages) < MaxMessages {
		j.snap.Messages = append(j.snap.Messages, m)
	} else {
		j.hidden++
	}
	j.mu.Unlock()
	j.notify(false)
}

// ---- reading ----

type Page struct {
	Offset int             `json:"offset"`
	Rows   [][]domain.Cell `json:"rows"`
}

func (j *Job) result(i int) (*Result, error) {
	if j.released {
		return nil, domain.NewError(domain.CodeConflict, "Hasil ini sudah dilepas dari memori")
	}
	if i < 0 || i >= len(j.results) {
		return nil, domain.NewError(domain.CodeValidation, "Hasilnya tidak ada")
	}
	return j.results[i], nil
}

// ReadPage returns up to limit rows and about 1 MiB; callers ask again for
// the rest.
func (j *Job) ReadPage(i, offset, limit int) (Page, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, err := j.result(i)
	if err != nil {
		return Page{}, err
	}
	p := Page{Offset: offset, Rows: [][]domain.Cell{}}
	size := 0
	for k := max(offset, 0); k < len(r.rows) && len(p.Rows) < min(limit, 500) && size < pageBytes; k++ {
		row := make([]domain.Cell, len(r.rows[k]))
		for c, cell := range r.rows[k] {
			row[c] = preview(cell, r.Columns[c].Kind)
			size += len(row[c].Text) + 3
		}
		p.Rows = append(p.Rows, row)
	}
	return p, nil
}

func preview(c domain.Cell, k domain.Kind) domain.Cell {
	if c.Null || len(c.Text) <= PreviewLimit {
		return c
	}
	cut := PreviewLimit
	for cut > 0 && c.Text[cut]&0xC0 == 0x80 {
		cut--
	}
	return domain.Cell{Text: c.Text[:cut], Truncated: true, Size: c.Size}
}

// Cell returns the full stored value.
func (j *Job) Cell(i, row, col int) (domain.Cell, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, err := j.result(i)
	if err != nil {
		return domain.Cell{}, err
	}
	if row < 0 || row >= len(r.rows) || col < 0 || col >= len(r.Columns) {
		return domain.Cell{}, domain.NewError(domain.CodeValidation, "Selnya tidak ada")
	}
	return r.rows[row][col], nil
}

// Query returns the text of a result that may run again.
func (j *Job) Query(i int) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, err := j.result(i)
	if err != nil {
		return "", err
	}
	if !r.Rerun {
		return "", domain.NewError(domain.CodeUnsupported, "Cuma satu perintah yang membaca data yang bisa dijalankan ulang untuk export")
	}
	return r.sql, nil
}

// Rows returns the stored rows for export. The slice must not be modified.
func (j *Job) Rows(i int) ([]domain.ResultColumn, [][]domain.Cell, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	r, err := j.result(i)
	if err != nil {
		return nil, nil, err
	}
	return r.Columns, r.rows[:len(r.rows):len(r.rows)], nil
}

func (j *Job) release() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.released {
		j.released = true
		globalMem.Add(-j.mem)
		j.mem = 0
		for _, r := range j.results {
			r.rows = nil
		}
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
