// Package app is the facade bound to the UI. Every method validates its input
// and returns *domain.Error; no method ever returns a stored secret.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/credentials"
	"dbnyawit/internal/designer"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/execution"
	"dbnyawit/internal/logging"
	"dbnyawit/internal/metadata"
	"dbnyawit/internal/rowedit"
	"dbnyawit/internal/sqlfile"
	"dbnyawit/internal/sqlscript"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
	"dbnyawit/internal/workspace"
)

const Name = "DBNyawit"

// Version is set at build time with -ldflags.
var Version = "0.1.0-dev"

// Secrets is the credential store; tests replace it.
type Secrets interface {
	Available() bool
	Set(id, secret string) error
	Get(id string) (string, bool)
	Delete(id string) error
}

// Host is what the desktop shell provides.
type Host interface {
	Emit(event string, data any)
	OpenFile(title, pattern, label string) (string, error)
	SaveFile(title, name, pattern, label string) (string, error)
	WindowSize() (w, h int, maximised bool)
	Quit()
}

type App struct {
	host    Host
	store   *workspace.Store
	secrets Secrets
	mgr     *connection.Manager
	exec    *execution.Service
	meta    *metadata.Service
	xfer    *transfer.Service
	log     *slog.Logger
	closeLg func() error

	mu       sync.Mutex
	approved map[string]bool // paths chosen by the user
	quitting bool
}

// DataDir is the per-user application directory. DBNYAWIT_DATA_DIR overrides
// it, for portable use and tests.
func DataDir() (string, error) {
	if d := os.Getenv("DBNYAWIT_DATA_DIR"); d != "" {
		return d, nil
	}
	d, err := os.UserConfigDir()
	return filepath.Join(d, Name), err
}

var processStart = time.Now()

func New(dir string, host Host, secrets Secrets) (*App, error) {
	store, err := workspace.Open(dir)
	if err != nil {
		return nil, err
	}
	if secrets == nil {
		secrets = credentials.Store{}
	}
	log, lf := logging.New(dir)
	mgr := connection.NewManager()
	a := &App{host: host, store: store, secrets: secrets, mgr: mgr, exec: execution.New(mgr), meta: metadata.New(mgr),
		xfer: transfer.New(workspace.NewID), log: log, closeLg: lf.Close, approved: map[string]bool{}}
	mgr.OnState = func(s connection.State) {
		args := []any{"profile", s.ProfileID, "status", s.Status}
		if s.Error != nil {
			args = append(args, "code", s.Error.Code, "engineCode", s.Error.EngineCode)
		}
		log.Info("connection", args...)
		host.Emit("connection", s)
	}
	mgr.OnClose = func(id string) { a.exec.CloseProfile(id); a.meta.Invalidate(id) }
	a.exec.Emit = func(s execution.Snapshot) { host.Emit("job", s) }
	a.exec.OnDDL = func(id string) { a.meta.Invalidate(id); host.Emit("metadata", id) }
	a.exec.OnHistory = a.history
	a.xfer.Emit = func(s transfer.Status) {
		host.Emit("transfer", s)
		if s.Kind == "script" && s.State != "running" {
			a.meta.Invalidate(s.ProfileID)
			host.Emit("metadata", s.ProfileID)
		}
	}
	if rs, err := store.Recent(); err == nil {
		for _, r := range rs {
			a.approved[r.Path] = true
		}
	}
	log.Info("start", "version", Version, "os", runtime.GOOS)
	return a, nil
}

// Shutdown stops all work. Open transactions are rolled back by the servers.
func (a *App) Shutdown() {
	a.xfer.Close()
	a.mgr.Close()
	a.log.Info("stop")
	_ = a.store.Close()
	_ = a.closeLg()
}

// BeforeClose lets the UI ask about unsaved work; true keeps the window open.
func (a *App) BeforeClose() bool {
	a.mu.Lock()
	quitting := a.quitting
	a.mu.Unlock()
	if w, h, max := a.host.WindowSize(); w > 0 {
		if s, err := a.store.Settings(); err == nil {
			s.Maximised = max
			if !max {
				s.WindowWidth, s.WindowHeight = w, h
			}
			_, _ = a.store.SaveSettings(s)
		}
	}
	if !quitting {
		a.host.Emit("close-request", nil)
	}
	return !quitting
}

// Quit closes the window after the UI has dealt with unsaved work.
func (a *App) Quit() {
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()
	a.host.Quit()
}

func (a *App) history(h execution.HistoryEntry) {
	name := h.ProfileID
	if p, err := a.store.Profile(h.ProfileID); err == nil {
		name = p.Name
	}
	if err := a.store.AddHistory(workspace.History{ProfileID: h.ProfileID, ProfileName: name, Database: h.Database,
		StartedAt: h.StartedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"), DurationMS: h.DurationMS, Status: h.Status, SQL: &h.SQL}); err != nil {
		a.log.Error("history", "error", err.Error())
	}
	a.host.Emit("history", nil)
}

// ---- start-up ----

type Boot struct {
	Name            string                 `json:"name"`
	Version         string                 `json:"version"`
	OS              string                 `json:"os"`
	Settings        workspace.Settings     `json:"settings"`
	Profiles        []domain.Profile       `json:"profiles"`
	States          []connection.State     `json:"states"`
	Recent          []workspace.RecentFile `json:"recent"`
	Tabs            []string               `json:"tabs"`
	CanSavePassword bool                   `json:"canSavePassword"`
}

func (a *App) Boot() (b Boot, err error) {
	b.Name, b.Version, b.OS = Name, Version, runtime.GOOS
	// The window asks for this once its interface is running.
	defer func() { a.log.Info("boot", "sinceStartMs", time.Since(processStart).Milliseconds()) }()
	if b.Settings, err = a.store.Settings(); err != nil {
		return b, domain.AsError(err)
	}
	if b.Profiles, err = a.store.Profiles(); err != nil {
		return b, domain.AsError(err)
	}
	if b.Recent, err = a.store.Recent(); err != nil {
		return b, domain.AsError(err)
	}
	b.Tabs = []string{}
	if b.Settings.RestoreTabs {
		if b.Tabs, err = a.store.Tabs(); err != nil {
			return b, domain.AsError(err)
		}
	}
	b.States = a.mgr.States()
	b.CanSavePassword = a.secrets.Available()
	return b, nil
}

// ---- profiles and connections ----

func (a *App) ListProfiles() ([]domain.Profile, error) { return wrap(a.store.Profiles()) }

type SavedProfile struct {
	Profile domain.Profile `json:"profile"`
	Warning string         `json:"warning"`
}

// SaveProfile stores a profile. password is nil when the user did not touch
// the field; it goes to the credential store or nowhere.
func (a *App) SaveProfile(p domain.Profile, password *string) (SavedProfile, error) {
	var r SavedProfile
	if p.ID != "" {
		if _, err := a.store.Profile(p.ID); err != nil {
			return r, domain.AsError(err)
		}
	} else {
		p.ID = ""
	}
	saved, err := a.store.SaveProfile(p)
	if err != nil {
		return r, domain.AsError(err)
	}
	r.Profile = saved
	switch {
	case !saved.SavePassword:
		_ = a.secrets.Delete(saved.ID)
	case password != nil:
		if err := a.secrets.Set(saved.ID, *password); err != nil {
			r.Warning = domain.AsError(err).Message
			saved.SavePassword = false
			if r.Profile, err = a.store.SaveProfile(saved); err != nil {
				return r, domain.AsError(err)
			}
		}
	}
	return r, nil
}

// DuplicateProfile copies everything except the password.
func (a *App) DuplicateProfile(id string) (domain.Profile, error) {
	p, err := a.store.Profile(id)
	if err != nil {
		return p, domain.AsError(err)
	}
	p.ID, p.Name, p.SavePassword, p.LastUsed = "", p.Name+" (copy)", false, ""
	return wrap(a.store.SaveProfile(p))
}

func (a *App) DeleteProfile(id string) error {
	a.mgr.Disconnect(id)
	if err := a.secrets.Delete(id); err != nil {
		a.log.Warn("secret not deleted", "profile", id)
	}
	return plain(a.store.DeleteProfile(id))
}

// password resolves what to log in with: typed now, or saved.
func (a *App) password(p domain.Profile, typed *string) (string, error) {
	if typed != nil {
		return *typed, nil
	}
	if p.ID != "" && p.SavePassword {
		if s, ok := a.secrets.Get(p.ID); ok {
			return s, nil
		}
	}
	return "", domain.NewError(domain.CodePassword, "Enter the password for %s", p.User)
}

func (a *App) TestConnection(p domain.Profile, password *string) (connection.TestResult, error) {
	pw, err := a.password(p, password)
	if err != nil {
		return connection.TestResult{}, err
	}
	return wrap(connection.Test(context.Background(), p, pw))
}

func (a *App) Connect(id string, password *string) (connection.State, error) {
	p, err := a.store.Profile(id)
	if err != nil {
		return connection.State{}, domain.AsError(err)
	}
	pw, err := a.password(p, password)
	if err != nil {
		return connection.State{}, err
	}
	s, err := a.mgr.Connect(context.Background(), p, pw)
	if err == nil {
		_ = a.store.TouchProfile(id)
	}
	return wrap(s, err)
}

func (a *App) Disconnect(id string) { a.mgr.Disconnect(id) }

func (a *App) UnlockWrites(id, typedName string) (connection.State, error) {
	a.log.Info("unlock writes", "profile", id)
	return wrap(a.mgr.Unlock(id, typedName))
}

func (a *App) LockWrites(id string) (connection.State, error) { return wrap(a.mgr.Lock(id)) }

func (a *App) PickCAFile() (string, error) {
	return wrap(a.host.OpenFile("CA certificate", "*.pem;*.crt;*.cer", "Certificates"))
}

// ---- metadata ----

func (a *App) Databases(id string, refresh bool) (metadata.Listing[string], error) {
	return wrap(a.meta.Databases(context.Background(), id, refresh))
}

func (a *App) Schemas(id, database string, refresh bool) (metadata.Listing[string], error) {
	return wrap(a.meta.Schemas(context.Background(), id, database, refresh))
}

func (a *App) Objects(id, database, schema string, kind domain.ObjectKind, refresh bool) (metadata.Listing[domain.Object], error) {
	return wrap(a.meta.Objects(context.Background(), id, database, schema, kind, refresh))
}

func (a *App) Structure(id string, ref domain.ObjectRef, refresh bool) (*domain.Structure, error) {
	return wrap(a.meta.Structure(context.Background(), id, ref, refresh))
}

func (a *App) Definition(id string, ref domain.ObjectRef) (metadata.Definition, error) {
	return wrap(a.meta.Definition(context.Background(), id, ref))
}

func (a *App) SelectTemplate(id string, ref domain.ObjectRef) (string, error) {
	c, st, err := a.table(id, ref)
	if err != nil {
		return "", err
	}
	return wrap(tabledata.SelectTemplate(c.Adapter, st, 100))
}

func (a *App) table(id string, ref domain.ObjectRef) (*connection.Conn, *domain.Structure, error) {
	c, err := a.mgr.Get(id)
	if err != nil {
		return nil, nil, domain.AsError(err)
	}
	st, err := a.meta.Structure(context.Background(), id, ref, false)
	if err != nil {
		return nil, nil, domain.AsError(err)
	}
	return c, st, nil
}

// ---- execution ----

func (a *App) StartQuery(r execution.Request) (execution.StartResult, error) {
	return wrap(a.exec.Start(r))
}

func (a *App) CancelJob(id string) error { return plain(a.exec.Cancel(id)) }

func (a *App) ReleaseJob(id string) { a.exec.Release(id) }

func (a *App) ReadResultPage(jobID string, result, offset, limit int) (execution.Page, error) {
	j, err := a.exec.Job(jobID)
	if err != nil {
		return execution.Page{}, domain.AsError(err)
	}
	return wrap(j.ReadPage(result, offset, limit))
}

type FullCell struct {
	Null     bool   `json:"null"`
	Text     string `json:"text"`
	Size     int    `json:"size"`
	Complete bool   `json:"complete"`
}

func (a *App) ReadCell(jobID string, result, row, col int) (FullCell, error) {
	j, err := a.exec.Job(jobID)
	if err != nil {
		return FullCell{}, domain.AsError(err)
	}
	c, err := j.Cell(result, row, col)
	if err != nil {
		return FullCell{}, domain.AsError(err)
	}
	return FullCell{c.Null, c.Text, c.Size, !c.Truncated}, nil
}

func (a *App) SetDatabase(tabID, database string) (execution.SessionInfo, error) {
	return wrap(a.exec.SetDatabase(tabID, database))
}

func (a *App) Transaction(tabID, action string) (execution.SessionInfo, error) {
	return wrap(a.exec.Tx(tabID, action))
}

func (a *App) OpenTransactions(profileID string) []execution.SessionInfo {
	return a.exec.OpenTransactions(profileID)
}

func (a *App) CloseSession(tabID string, force bool) error {
	return plain(a.exec.CloseSession(tabID, force))
}

// ---- table data ----

type BrowseResult struct {
	Job      execution.Snapshot `json:"job"`
	Unstable bool               `json:"unstable"`
	SQL      string             `json:"sql"`
}

func (a *App) BrowseTable(tabID, profileID string, r tabledata.Request) (BrowseResult, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return BrowseResult{}, err
	}
	q, err := tabledata.Browse(c.Adapter, st, r)
	if err != nil {
		return BrowseResult{}, domain.AsError(err)
	}
	j, err := a.exec.StartQuery("browse", tabID, profileID, r.Ref.Database, q.SQL, q.Args, min(max(r.Size, 1), 5000))
	return wrap(BrowseResult{j, q.Unstable, q.SQL}, err)
}

func (a *App) CountRows(tabID, profileID string, r tabledata.Request) (execution.Snapshot, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return execution.Snapshot{}, err
	}
	q, err := tabledata.Count(c.Adapter, st, r)
	if err != nil {
		return execution.Snapshot{}, domain.AsError(err)
	}
	return wrap(a.exec.StartQuery("count", tabID, profileID, r.Ref.Database, q.SQL, q.Args, 1))
}

// ---- table designer ----

// GenerateDDL returns statements for review; it changes nothing.
func (a *App) GenerateDDL(profileID string, ref domain.ObjectRef, op designer.Op) ([]string, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return wrap(designer.Generate(ctx, c, ref, op))
}

// ---- grid edits ----

func (a *App) ReviewChanges(profileID string, r rowedit.Request) (rowedit.Preview, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return rowedit.Preview{}, err
	}
	return wrap(rowedit.Review(context.Background(), c, st, r))
}

func (a *App) ApplyChanges(profileID string, r rowedit.Request, token string) (int, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	n, err := rowedit.Apply(context.Background(), c, st, r, token)
	status := "completed"
	if err != nil {
		status = "failed"
		if domain.AsError(err).Code == domain.CodeUnknown {
			status = "unknown-outcome"
		}
	}
	a.history(execution.HistoryEntry{ProfileID: profileID, Database: r.Ref.Database, SQL: fmt.Sprintf("-- %d grid changes in %s", len(r.Changes), r.Ref),
		Status: status, StartedAt: start, DurationMS: float64(time.Since(start).Microseconds()) / 1000})
	return n, plain(err)
}

// ---- export ----

type ExportResult struct {
	JobID  string           `json:"jobId"`
	Result int              `json:"result"`
	Rows   []int            `json:"rows"` // selected rows, null for all loaded rows
	Name   string           `json:"name"`
	CSV    transfer.Options `json:"csv"`
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	if s = strings.Trim(s, ". "); s == "" {
		s = "result"
	}
	return s
}

func (a *App) exportPath(name string, o transfer.Options) (string, error) {
	ext, label := o.Extension()
	p, err := a.host.SaveFile("Export", safeName(name)+"."+ext, "*."+ext, label)
	if err != nil || p == "" {
		return "", err
	}
	if filepath.Ext(p) == "" {
		p += "." + ext
	}
	return p, nil
}

// ExportResult writes loaded rows. A nil status means the dialog was cancelled.
func (a *App) ExportResult(r ExportResult) (*transfer.Status, error) {
	j, err := a.exec.Job(r.JobID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	cols, rows, err := j.Rows(r.Result)
	if err != nil {
		return nil, domain.AsError(err)
	}
	path, err := a.exportPath(r.Name, r.CSV)
	if err != nil || path == "" {
		return nil, plain(err)
	}
	s, err := a.xfer.Buffered(path, r.Name, cols, rows, r.Rows, r.CSV)
	return wrap(&s, err)
}

// ExportTable streams all rows matching the filters from the server.
func (a *App) ExportTable(profileID string, r tabledata.Request, o transfer.Options) (*transfer.Status, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return nil, err
	}
	q, err := tabledata.All(c.Adapter, st, r)
	if err != nil {
		return nil, domain.AsError(err)
	}
	var g *transfer.Target
	if o.Format == "sql" && r.Ref.Kind == domain.ObjTable {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if g, err = transfer.NewTarget(ctx, c, st); err != nil {
			return nil, domain.AsError(err)
		}
	}
	path, err := a.exportPath(r.Ref.Name, o)
	if err != nil || path == "" {
		return nil, plain(err)
	}
	s, err := a.xfer.Table(c, path, q, r.Ref.String(), o, g)
	return wrap(&s, err)
}

func (a *App) CancelTransfer(id string) { a.xfer.Cancel(id) }

// ---- import and SQL files ----

func (a *App) pick(title, pattern, label string) (string, error) {
	p, err := a.host.OpenFile(title, pattern, label)
	if err == nil && p != "" {
		a.mu.Lock()
		a.approved[p] = true
		a.mu.Unlock()
	}
	return wrap(p, err)
}

func (a *App) PickDataFile() (string, error) {
	return a.pick("Import data", "*.csv;*.tsv;*.txt;*.json;*.ndjson;*.jsonl;*.xlsx", "Data files")
}

func (a *App) PreviewImport(path string, s transfer.Source) (p transfer.ImportPreview, err error) {
	if err := a.allowed(path); err != nil {
		return p, err
	}
	return wrap(transfer.Preview(path, s))
}

func (a *App) ImportData(profileID string, ref domain.ObjectRef, path string, im transfer.Import) (transfer.Status, error) {
	if err := a.allowed(path); err != nil {
		return transfer.Status{}, err
	}
	c, st, err := a.table(profileID, ref)
	if err != nil {
		return transfer.Status{}, err
	}
	return wrap(a.xfer.Import(c, st, path, im))
}

type FileHead struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Encoding string `json:"encoding"`
	Text     string `json:"text"` // the beginning of the file
}

// PreviewSQLFile shows the start of a file of any size.
func (a *App) PreviewSQLFile(path, encoding string) (h FileHead, err error) {
	if err := a.allowed(path); err != nil {
		return h, err
	}
	f, err := sqlfile.Stream(path, encoding)
	if err != nil {
		return h, domain.AsError(err)
	}
	defer f.Close()
	h = FileHead{Name: filepath.Base(path), Size: f.Size, Encoding: f.Enc}
	h.Text, err = sqlscript.Head(f, 64<<10)
	return wrap(h, err)
}

// ScanScript checks a SQL file without running it.
func (a *App) ScanScript(profileID string, x transfer.Script) (transfer.Status, error) {
	if err := a.allowed(x.Path); err != nil {
		return transfer.Status{}, err
	}
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return transfer.Status{}, domain.AsError(err)
	}
	return wrap(a.xfer.ScanScript(c, x))
}

func (a *App) RunScript(profileID string, x transfer.Script, token string) (transfer.Status, error) {
	if err := a.allowed(x.Path); err != nil {
		return transfer.Status{}, err
	}
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return transfer.Status{}, domain.AsError(err)
	}
	return wrap(a.xfer.RunScript(c, x, token))
}

// ---- files ----

const (
	sqlPattern = "*.sql;*.txt"
	sqlLabel   = "SQL files"
)

func (a *App) approve(path string) {
	a.mu.Lock()
	a.approved[path] = true
	a.mu.Unlock()
	if err := a.store.AddRecent(path); err != nil {
		a.log.Warn("recent file", "error", err.Error())
	}
}

func (a *App) allowed(path string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.approved[path] {
		return domain.NewError(domain.CodePermission, "Choose the file with the file dialog first")
	}
	return nil
}

// PickSQLFile returns "" when the dialog was cancelled. The path is approved
// for OpenSQLFile, also when a first attempt needs an encoding.
func (a *App) PickSQLFile() (string, error) {
	return a.pick("Open SQL file", sqlPattern, sqlLabel)
}

func (a *App) OpenSQLFile(path, encoding string) (*sqlfile.File, error) {
	if err := a.allowed(path); err != nil {
		return nil, err
	}
	f, err := sqlfile.Open(path, encoding)
	if err != nil {
		if domain.AsError(err).Code == domain.CodeConflict {
			_ = a.store.RemoveRecent(path)
		}
		return nil, domain.AsError(err)
	}
	a.approve(path)
	return f, nil
}

// SaveSQLFile writes f. With an empty path it asks for one; nil means the
// dialog was cancelled.
func (a *App) SaveSQLFile(f sqlfile.File, overwrite bool) (*sqlfile.File, error) {
	if f.Path == "" {
		p, err := a.host.SaveFile("Save SQL file", safeName(strings.TrimSuffix(f.Name, ".sql"))+".sql", "*.sql", sqlLabel)
		if err != nil || p == "" {
			return nil, plain(err)
		}
		if filepath.Ext(p) == "" {
			p += ".sql"
		}
		f.Path, f.Version = p, "" // the dialog already confirmed replacing
		a.approve(p)
	} else if err := a.allowed(f.Path); err != nil {
		return nil, err
	}
	return wrap(sqlfile.Save(f, overwrite))
}

func (a *App) FileChanged(path, version string) (bool, error) {
	if err := a.allowed(path); err != nil {
		return false, err
	}
	return wrap(sqlfile.Changed(path, version))
}

func (a *App) RecentFiles() ([]workspace.RecentFile, error) { return wrap(a.store.Recent()) }

// ---- preferences ----

func (a *App) UpdateSettings(s workspace.Settings) (workspace.Settings, error) {
	old, err := a.store.Settings()
	if err != nil {
		return s, domain.AsError(err)
	}
	if old.RestoreTabs && !s.RestoreTabs {
		_ = a.store.SaveTabs(nil)
	}
	return wrap(a.store.SaveSettings(s))
}

func (a *App) ResetSettings() (workspace.Settings, error) {
	return a.UpdateSettings(workspace.Defaults())
}

func (a *App) History(limit int) ([]workspace.History, error) { return wrap(a.store.History(limit)) }

func (a *App) ClearHistory() error { return plain(a.store.ClearHistory()) }

// SaveTabs keeps restorable tabs, only while the user has opted in.
func (a *App) SaveTabs(tabs []string) error {
	s, err := a.store.Settings()
	if err != nil || !s.RestoreTabs {
		return plain(err)
	}
	return plain(a.store.SaveTabs(tabs))
}

func wrap[T any](v T, err error) (T, error) {
	return v, plain(err)
}

// plain avoids returning a typed nil.
func plain(err error) error {
	if err == nil {
		return nil
	}
	return domain.AsError(err)
}
