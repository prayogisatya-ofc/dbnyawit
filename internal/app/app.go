// Package app is the facade bound to the UI. Every method validates its input
// and returns *domain.Error; no method ever returns a stored secret.
package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"dbnyawit/internal/admin"
	"dbnyawit/internal/compose"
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
	"dbnyawit/internal/sshtunnel"
	"dbnyawit/internal/tabledata"
	"dbnyawit/internal/transfer"
	"dbnyawit/internal/update"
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
	OpenURL(url string)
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
	download string // address found by CheckUpdate

	undos undoList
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
	mgr := connection.NewManager(sshtunnel.NewHosts(dir))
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

// Typed holds secrets entered by the user; nil when a field was not touched.
type Typed struct {
	Password *string `json:"password"`
	SSH      *string `json:"ssh"` // SSH password or key passphrase
}

func sshID(id string) string { return id + "/ssh" }

// SaveProfile stores a profile. Secrets go to the credential store or nowhere.
func (a *App) SaveProfile(p domain.Profile, typed Typed) (SavedProfile, error) {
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
	if !saved.SavePassword || saved.SSHHost == "" {
		_ = a.secrets.Delete(sshID(saved.ID))
	}
	if !saved.SavePassword {
		_ = a.secrets.Delete(saved.ID)
		return r, nil
	}
	for _, x := range []struct {
		id string
		v  *string
	}{{saved.ID, typed.Password}, {sshID(saved.ID), typed.SSH}} {
		if x.v == nil || (x.id != saved.ID && saved.SSHHost == "") {
			continue
		}
		if err := a.secrets.Set(x.id, *x.v); err != nil {
			r.Warning = domain.AsError(err).Message
			saved.SavePassword = false
			if r.Profile, err = a.store.SaveProfile(saved); err != nil {
				return r, domain.AsError(err)
			}
			break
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
	p.ID, p.Name, p.SavePassword, p.LastUsed = "", p.Name+" (salinan)", false, ""
	return wrap(a.store.SaveProfile(p))
}

func (a *App) DeleteProfile(id string) error {
	a.mgr.Disconnect(id)
	_ = a.secrets.Delete(sshID(id))
	if err := a.secrets.Delete(id); err != nil {
		a.log.Warn("secret not deleted", "profile", id)
	}
	return plain(a.store.DeleteProfile(id))
}

// login resolves the secrets: typed now, or saved.
func (a *App) login(p domain.Profile, typed Typed) (l connection.Login, err error) {
	get := func(id string, typed *string) (string, bool) {
		if typed != nil {
			return *typed, true
		}
		if p.ID != "" && p.SavePassword {
			return a.secrets.Get(id)
		}
		return "", false
	}
	var ok bool
	if p.SSHHost != "" {
		// A key may have no passphrase; the tunnel asks when it needs one.
		if l.SSH, ok = get(sshID(p.ID), typed.SSH); !ok && p.SSHAuth != domain.SSHKey {
			return l, domain.NewError(domain.CodeSSHPassword, "Masukkan password SSH untuk %s@%s", p.SSHUser, p.SSHHost)
		}
	}
	if l.Password, ok = get(p.ID, typed.Password); !ok {
		return l, domain.NewError(domain.CodePassword, "Masukkan password untuk %s", p.User)
	}
	return l, nil
}

func (a *App) TestConnection(p domain.Profile, typed Typed) (connection.TestResult, error) {
	p.Normalize()
	l, err := a.login(p, typed)
	if err != nil {
		return connection.TestResult{}, err
	}
	return wrap(a.mgr.Test(context.Background(), p, l))
}

func (a *App) Connect(id string, typed Typed) (connection.State, error) {
	p, err := a.store.Profile(id)
	if err != nil {
		return connection.State{}, domain.AsError(err)
	}
	l, err := a.login(p, typed)
	if err != nil {
		return connection.State{}, err
	}
	s, err := a.mgr.Connect(context.Background(), p, l)
	if err == nil {
		_ = a.store.TouchProfile(id)
	}
	return wrap(s, err)
}

// TrustHost stores the key of a SSH server after the user reviewed it.
func (a *App) TrustHost(host string, port int, fingerprint string) error {
	return plain(a.mgr.Hosts.Trust(host, port, fingerprint))
}

func (a *App) ForgetHost(host string, port int) error { return plain(a.mgr.Hosts.Forget(host, port)) }

func (a *App) PickKeyFile() (string, error) {
	return wrap(a.host.OpenFile("Pilih private key SSH", "*", "Semua file"))
}

func (a *App) Disconnect(id string) { a.mgr.Disconnect(id) }

func (a *App) UnlockWrites(id, typedName string) (connection.State, error) {
	a.log.Info("unlock writes", "profile", id)
	return wrap(a.mgr.Unlock(id, typedName))
}

func (a *App) LockWrites(id string) (connection.State, error) { return wrap(a.mgr.Lock(id)) }

func (a *App) PickCAFile() (string, error) {
	return wrap(a.host.OpenFile("Sertifikat CA", "*.pem;*.crt;*.cer", "Sertifikat"))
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

// Template drafts a select, insert, update or delete statement.
func (a *App) Template(id string, ref domain.ObjectRef, verb string) (string, error) {
	c, st, err := a.table(id, ref)
	if err != nil {
		return "", err
	}
	if verb != "select" {
		return wrap(tabledata.ChangeTemplate(c.Adapter, st, verb))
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

// ---- server information ----

// FindObjects searches object names; database limits SQL Server to one database.
func (a *App) FindObjects(profileID, database, text string) ([]domain.ObjectRef, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	return wrap(admin.Find(context.Background(), c, database, text))
}

func (a *App) ServerSessions(profileID string) (admin.Table, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return admin.Table{}, domain.AsError(err)
	}
	return wrap(admin.Sessions(context.Background(), c))
}

func (a *App) Explain(profileID, database, sql string, cursor int) (admin.Table, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return admin.Table{}, domain.AsError(err)
	}
	return wrap(admin.Explain(context.Background(), c, database, sql, cursor))
}

// MaxDiagram bounds the tables of one diagram.
const MaxDiagram = 80

// Diagram returns the structure of the named tables.
func (a *App) Diagram(profileID, database, schema string, tables []string) ([]*domain.Structure, error) {
	if len(tables) == 0 || len(tables) > MaxDiagram {
		return nil, domain.NewError(domain.CodeValidation, "Pilih 1 sampai %d tabel", MaxDiagram)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out := []*domain.Structure{}
	for _, t := range tables {
		st, err := a.meta.Structure(ctx, profileID, domain.ObjectRef{Database: database, Schema: schema, Name: t, Kind: domain.ObjTable}, false)
		if err != nil {
			return nil, domain.AsError(err)
		}
		out = append(out, st)
	}
	return out, nil
}

// SaveDiagram writes a picture drawn by the UI.
func (a *App) SaveDiagram(name, svg string) (string, error) {
	p, err := a.host.SaveFile("Export diagram", safeName(name)+".svg", "*.svg", "Gambar SVG")
	if err != nil || p == "" {
		return "", plain(err)
	}
	if filepath.Ext(p) == "" {
		p += ".svg"
	}
	return wrap(p, sqlfile.WriteAtomic(p, func(f *os.File) error { _, err := f.WriteString(svg); return err }))
}

// SavePicture writes a PNG drawn by the UI.
func (a *App) SavePicture(name, data string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return "", domain.NewError(domain.CodeValidation, "Gambarnya tidak bisa dibaca")
	}
	p, err := a.host.SaveFile("Simpan gambar", safeName(name)+".png", "*.png", "Gambar PNG")
	if err != nil || p == "" {
		return "", plain(err)
	}
	if filepath.Ext(p) == "" {
		p += ".png"
	}
	return wrap(p, sqlfile.WriteAtomic(p, func(f *os.File) error { _, err := f.Write(b); return err }))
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

// Applied tells what a save did. Undo names it for ReviewUndo; when it cannot
// be taken back Undo is empty and Why says the reason.
type Applied struct {
	Count int    `json:"count"`
	Undo  string `json:"undo"`
	Why   string `json:"why"`
}

func (a *App) ApplyChanges(profileID string, r rowedit.Request, token string) (Applied, error) {
	c, st, err := a.table(profileID, r.Ref)
	if err != nil {
		return Applied{}, err
	}
	res, err := a.apply(c, st, r, token, "%d perubahan lewat tabel di %s")
	if err != nil {
		return Applied{}, err
	}
	out := Applied{Count: res.Count, Why: res.Why}
	if res.Undo != nil {
		out.Undo = a.undos.add(server(c.Profile), res.Undo)
	}
	return out, nil
}

func (a *App) apply(c *connection.Conn, st *domain.Structure, r rowedit.Request, token, what string) (rowedit.Applied, error) {
	start := time.Now()
	res, err := rowedit.Apply(context.Background(), c, st, r, token)
	status := "completed"
	if err != nil {
		status = "failed"
		if domain.AsError(err).Code == domain.CodeUnknown {
			status = "unknown-outcome"
		}
	}
	a.history(execution.HistoryEntry{ProfileID: c.Profile.ID, Database: r.Ref.Database, SQL: "-- " + fmt.Sprintf(what, len(r.Changes), r.Ref),
		Status: status, StartedAt: start, DurationMS: float64(time.Since(start).Microseconds()) / 1000})
	return res, plain(err)
}

func (a *App) undo(profileID, id string) (*connection.Conn, *domain.Structure, *rowedit.Undo, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return nil, nil, nil, domain.AsError(err)
	}
	u := a.undos.get(id, server(c.Profile))
	if u == nil {
		return nil, nil, nil, domain.NewError(domain.CodeGone, "Isi lama buat simpanan ini sudah tidak ada di memori, jadi tidak bisa diurungkan lagi")
	}
	c, st, err := a.table(profileID, u.Request.Ref)
	return c, st, u, err
}

// ReviewUndo shows how a save would be taken back. Nothing is executed.
func (a *App) ReviewUndo(profileID, id string) (rowedit.Preview, error) {
	c, st, u, err := a.undo(profileID, id)
	if err != nil {
		return rowedit.Preview{}, err
	}
	p, err := rowedit.Review(context.Background(), c, st, u.Request)
	if err != nil {
		return p, plain(err)
	}
	if u.Deletes() {
		rel, err := a.meta.Relations(context.Background(), profileID, st.Ref.Database, true)
		lost := []string{}
		for _, r := range rel.Items {
			if r.To == st.Ref && r.OnDelete != "NO ACTION" && r.OnDelete != "RESTRICT" && !slices.Contains(lost, r.From.Name) {
				lost = append(lost, r.From.Name)
			}
		}
		if err != nil || rel.Error != nil {
			p.Warnings = append(p.Warnings, "Relasinya tidak bisa dicek. Kalau ada data di tabel lain yang ikut terhapus, data itu tidak ikut kembali.")
		} else if len(lost) > 0 {
			p.Warnings = append(p.Warnings, fmt.Sprintf("Baris yang dihapus bisa ikut menghapus atau mengosongkan data di %s. Data itu tidak ikut kembali.", strings.Join(lost, ", ")))
		}
	}
	if slices.ContainsFunc(st.Triggers, func(t domain.Rule) bool { return !t.Disabled }) {
		p.Warnings = append(p.Warnings, "Tabel ini punya trigger. Trigger bisa jalan lagi waktu diurungkan, dan perubahan yang dulu dibuatnya di tabel lain tidak ikut kembali.")
	}
	return p, nil
}

// ApplyUndo takes a save back. Rows changed by others since are refused.
func (a *App) ApplyUndo(profileID, id, token string) (int, error) {
	c, st, u, err := a.undo(profileID, id)
	if err != nil {
		return 0, err
	}
	res, err := a.apply(c, st, u.Request, token, "%d perubahan diurungkan di %s")
	if err != nil {
		if domain.AsError(err).Code == domain.CodeUnknown {
			a.undos.drop(id) // it may have worked, and must not run twice
		}
		return 0, err
	}
	a.undos.drop(id)
	return res.Count, nil
}

// ---- query builder ----

func (a *App) Relations(profileID, database string, refresh bool) (metadata.Listing[domain.Relation], error) {
	return wrap(a.meta.Relations(context.Background(), profileID, database, refresh))
}

// Compose writes a SELECT from the choices in the query builder.
func (a *App) Compose(profileID string, s compose.Spec) (compose.Result, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return compose.Result{}, domain.AsError(err)
	}
	if len(s.Tables) > compose.MaxTables {
		return compose.Result{}, domain.NewError(domain.CodeValidation, "Maksimal %d tabel", compose.MaxTables)
	}
	st := make([]*domain.Structure, len(s.Tables))
	for i, t := range s.Tables {
		if st[i], err = a.meta.Structure(context.Background(), profileID, t.Ref, false); err != nil {
			return compose.Result{}, domain.AsError(err)
		}
	}
	return wrap(compose.Build(c.Adapter, s, st))
}

// GuessJoin suggests how two tables without a foreign key may belong together.
func (a *App) GuessJoin(profileID string, left, right domain.ObjectRef) ([]compose.Pair, error) {
	_, l, err := a.table(profileID, left)
	if err != nil {
		return nil, err
	}
	_, r, err := a.table(profileID, right)
	if err != nil {
		return nil, err
	}
	if p, ok := compose.Guess(l, r); ok {
		return []compose.Pair{p}, nil
	}
	return []compose.Pair{}, nil
}

// JoinOptions completes the word JOIN in the editor.
func (a *App) JoinOptions(profileID, database string, used []compose.Used) ([]compose.Option, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	rel, err := a.meta.Relations(context.Background(), profileID, database, false)
	if err != nil {
		return nil, domain.AsError(err)
	}
	return wrap(compose.Joins(c.Adapter, database, rel.Items, used))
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

// ExportQuery runs the reading statement behind a result again, on a separate
// connection, and streams every row.
func (a *App) ExportQuery(profileID, database string, r ExportResult) (*transfer.Status, error) {
	c, err := a.mgr.Get(profileID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	j, err := a.exec.Job(r.JobID)
	if err != nil {
		return nil, domain.AsError(err)
	}
	q, err := j.Query(r.Result)
	if err != nil {
		return nil, domain.AsError(err)
	}
	if j.Snapshot().ProfileID != profileID || r.CSV.Format == "sql" || database == "" {
		return nil, domain.NewError(domain.CodeValidation, "Hasil ini tidak bisa diekspor dengan cara itu")
	}
	path, err := a.exportPath(r.Name, r.CSV)
	if err != nil || path == "" {
		return nil, plain(err)
	}
	s, err := a.xfer.Table(c, path, tabledata.Statement{SQL: q, Database: database}, r.Name, r.CSV, nil)
	return wrap(&s, err)
}

// CopyRequest selects a block of loaded cells.
type CopyRequest struct {
	JobID     string            `json:"jobId"`
	Result    int               `json:"result"`
	From      int               `json:"from"`
	To        int               `json:"to"`
	Columns   []int             `json:"columns"`
	Format    string            `json:"format"` // csv, json, insert
	ProfileID string            `json:"profileId"`
	Ref       *domain.ObjectRef `json:"ref"` // the table, when known
}

// CopyRows returns loaded cells as text for the clipboard.
func (a *App) CopyRows(r CopyRequest) (string, error) {
	j, err := a.exec.Job(r.JobID)
	if err != nil {
		return "", domain.AsError(err)
	}
	cols, rows, err := j.Rows(r.Result)
	if err != nil {
		return "", domain.AsError(err)
	}
	if r.From < 0 || r.To >= len(rows) || r.From > r.To || len(r.Columns) == 0 || (r.To-r.From+1)*len(r.Columns) > 100_000 {
		return "", domain.NewError(domain.CodeValidation, "Pilih 1 sampai 100.000 sel")
	}
	use := make([]domain.ResultColumn, len(r.Columns))
	for i, k := range r.Columns {
		if k < 0 || k >= len(cols) {
			return "", domain.NewError(domain.CodeValidation, "Kolom tidak dikenal")
		}
		use[i] = cols[k]
	}
	out := make([][]domain.Cell, 0, r.To-r.From+1)
	for _, row := range rows[r.From : r.To+1] {
		line := make([]domain.Cell, len(use))
		for i, k := range r.Columns {
			line[i] = row[k]
		}
		out = append(out, line)
	}
	var t *transfer.Target
	if r.Format == "insert" {
		c, err := a.mgr.Get(r.ProfileID)
		if err != nil {
			return "", domain.AsError(err)
		}
		t = &transfer.Target{TSQL: c.Profile.Engine.Dialect() == domain.DialectTSQL, Quote: c.Adapter.QuoteIdentifier, Name: "table_name"}
		known := map[string]domain.Column{}
		if r.Ref != nil {
			if t.Name, err = c.Adapter.QuoteRef(*r.Ref); err != nil {
				return "", domain.AsError(err)
			}
			_, st, err := a.table(r.ProfileID, *r.Ref)
			if err != nil {
				return "", err
			}
			for _, x := range st.Columns {
				known[x.Name] = x
			}
		}
		for _, x := range use {
			col, ok := known[x.Name]
			if !ok {
				col = domain.Column{Name: x.Name, Kind: x.Kind}
				if col.Kind == domain.KindUnknown {
					col.Kind = domain.KindText // unknown kinds are not writable and would be left out
				}
			}
			t.Columns = append(t.Columns, col)
		}
	}
	return wrap(transfer.Copy(use, out, r.Format, t))
}

// SaveCell writes one loaded value to a file: bytes for binary columns, UTF-8
// text for the others. An empty path means the dialog was cancelled.
func (a *App) SaveCell(jobID string, result, row, col int) (string, error) {
	j, err := a.exec.Job(jobID)
	if err != nil {
		return "", domain.AsError(err)
	}
	cols, _, err := j.Rows(result)
	if err != nil {
		return "", domain.AsError(err)
	}
	v, err := j.Cell(result, row, col)
	if err != nil {
		return "", domain.AsError(err)
	}
	if v.Null || v.Truncated {
		return "", domain.NewError(domain.CodeUnsupported, "Cuma isi yang sudah dimuat lengkap yang bisa disimpan")
	}
	data, ext := []byte(v.Text), "txt"
	if cols[col].Kind == domain.KindBinary {
		if data, err = hex.DecodeString(strings.TrimPrefix(v.Text, "0x")); err != nil {
			return "", domain.AsError(err)
		}
		ext = "bin"
	}
	p, err := a.host.SaveFile("Simpan isi sel", safeName(cols[col].Name)+"."+ext, "*", "Semua file")
	if err != nil || p == "" {
		return "", plain(err)
	}
	return wrap(p, sqlfile.WriteAtomic(p, func(f *os.File) error { _, err := f.Write(data); return err }))
}

// MaxValueFile bounds files that become one cell.
const MaxValueFile = 4 << 20

// LoadValue reads a file chosen by the user as a cell value; nil when the
// dialog was cancelled.
func (a *App) LoadValue(binary bool) (*string, error) {
	p, err := a.host.OpenFile("Ambil isi sel dari file", "*", "Semua file")
	if err != nil || p == "" {
		return nil, plain(err)
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, domain.AsError(err)
	}
	if st.Size() > MaxValueFile {
		return nil, domain.NewError(domain.CodeUnsupported, "Isi sel cuma bisa diambil dari file sampai 4 MiB")
	}
	if !binary {
		f, err := sqlfile.Open(p, "")
		if err != nil {
			return nil, domain.AsError(err)
		}
		return &f.Text, nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, domain.AsError(err)
	}
	x := "0x" + strings.ToUpper(hex.EncodeToString(b))
	return &x, nil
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
	return a.pick("Import data", "*.csv;*.tsv;*.txt;*.json;*.ndjson;*.jsonl;*.xlsx", "File data")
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
	sqlLabel   = "File SQL"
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
		return domain.NewError(domain.CodePermission, "Pilih filenya dulu lewat dialog file")
	}
	return nil
}

// PickSQLFile returns "" when the dialog was cancelled. The path is approved
// for OpenSQLFile, also when a first attempt needs an encoding.
func (a *App) PickSQLFile() (string, error) {
	return a.pick("Buka file SQL", sqlPattern, sqlLabel)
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
		p, err := a.host.SaveFile("Simpan file SQL", safeName(strings.TrimSuffix(f.Name, ".sql"))+".sql", "*.sql", sqlLabel)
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

// Activity counts statements per day since the given start of each day. The
// interface sends local midnights, because only it knows the user's calendar.
func (a *App) Activity(days []string) ([]workspace.Day, error) { return wrap(a.store.Activity(days)) }

func (a *App) ClearHistory() error { return plain(a.store.ClearHistory()) }

// ---- saved queries ----

func (a *App) SavedQueries() ([]workspace.SavedQuery, error) { return wrap(a.store.SavedQueries()) }

func (a *App) SaveQuery(q workspace.SavedQuery) (workspace.SavedQuery, error) {
	return wrap(a.store.SaveQuery(q))
}

func (a *App) DeleteQuery(id string) error { return plain(a.store.DeleteQuery(id)) }

// ---- moving profiles and support ----

type profileFile struct {
	App      string           `json:"app"`
	Version  int              `json:"version"`
	Profiles []domain.Profile `json:"profiles"`
}

// ExportProfiles writes all profiles without secrets and returns the path.
func (a *App) ExportProfiles() (string, error) {
	ps, err := a.store.Profiles()
	if err != nil {
		return "", domain.AsError(err)
	}
	for i := range ps {
		ps[i].ID, ps[i].LastUsed, ps[i].SavePassword = "", "", false
	}
	p, err := a.host.SaveFile("Export koneksi", "dbnyawit-connections.json", "*.json", "File JSON")
	if err != nil || p == "" {
		return "", plain(err)
	}
	if filepath.Ext(p) == "" {
		p += ".json"
	}
	b, err := json.MarshalIndent(profileFile{Name, 1, ps}, "", "  ")
	if err != nil {
		return "", domain.AsError(err)
	}
	return wrap(p, sqlfile.WriteAtomic(p, func(f *os.File) error { _, err := f.Write(b); return err }))
}

// ImportProfiles adds the profiles of an exported file. Existing ones stay.
func (a *App) ImportProfiles() (int, error) {
	p, err := a.host.OpenFile("Import koneksi", "*.json", "File JSON")
	if err != nil || p == "" {
		return 0, plain(err)
	}
	f, err := sqlfile.Open(p, "")
	if err != nil {
		return 0, domain.AsError(err)
	}
	var x profileFile
	if err := json.Unmarshal([]byte(f.Text), &x); err != nil || x.App != Name || x.Version != 1 {
		return 0, domain.NewError(domain.CodeValidation, "Ini bukan file koneksi DBNyawit")
	}
	have, err := a.store.Profiles()
	if err != nil {
		return 0, domain.AsError(err)
	}
	used := map[string]bool{}
	for _, h := range have {
		used[h.Name] = true
	}
	for i := range x.Profiles {
		q := &x.Profiles[i]
		q.ID, q.LastUsed, q.SavePassword = "", "", false
		q.Normalize()
		if err := q.Validate(); err != nil { // all or nothing
			return 0, domain.NewError(domain.CodeValidation, "Koneksi %d (%s): %s", i+1, q.Name, domain.AsError(err).Message)
		}
		for n, base := 2, q.Name; used[q.Name]; n++ {
			q.Name = fmt.Sprintf("%s (%d)", base, n)
		}
		used[q.Name] = true
	}
	for _, q := range x.Profiles {
		if _, err := a.store.SaveProfile(q); err != nil {
			return 0, domain.AsError(err)
		}
	}
	return len(x.Profiles), nil
}

// ---- updates ----

// CheckUpdate asks GitHub for a newer release. It runs only when the user asks.
func (a *App) CheckUpdate() (update.Info, error) {
	exe, _ := os.Executable()
	i, err := update.Check(context.Background(), Version, update.System{OS: runtime.GOOS, Arch: runtime.GOARCH, Executable: exe})
	a.mu.Lock()
	a.download = i.URL
	a.mu.Unlock()
	return wrap(i, err)
}

// OpenDownload opens what CheckUpdate found in the browser of the system.
func (a *App) OpenDownload() error {
	a.mu.Lock()
	u := a.download
	a.mu.Unlock()
	if u == "" {
		return domain.NewError(domain.CodeValidation, "Cek pembaruan dulu")
	}
	a.host.OpenURL(u)
	return nil
}

// Diagnostics describes the installation without names, hosts or SQL.
func (a *App) Diagnostics() string {
	jobs, sessions, mem := a.exec.Counts()
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n%s/%s, %s\nPenyimpanan kredensial tersedia: %t\nJob tersimpan: %d (%.1f MiB), sesi SQL: %d\n", Name, Version, runtime.GOOS, runtime.GOARCH, runtime.Version(), a.secrets.Available(), jobs, float64(mem)/(1<<20), sessions)
	for _, s := range a.mgr.States() {
		if s.Info != nil {
			fmt.Fprintf(&b, "Tersambung: %s %s, terenkripsi: %t, hanya baca: %t\n", s.Info.Product, s.Info.Version, s.Info.Encrypted, s.ReadOnly)
		} else if s.Error != nil {
			fmt.Fprintf(&b, "Error koneksi: %s %d\n", s.Error.Code, s.Error.EngineCode)
		}
	}
	return b.String()
}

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
