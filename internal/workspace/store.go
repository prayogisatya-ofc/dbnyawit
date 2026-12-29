// Package workspace persists local preferences in SQLite. It never stores
// passwords or query results, and SQL text only when the user opts in.
package workspace

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure Go driver, keeps cross-compiling simple

	"dbnyawit/internal/domain"
)

var migrations = []string{
	`CREATE TABLE connection_profiles (id TEXT PRIMARY KEY, name TEXT NOT NULL, engine TEXT NOT NULL, config TEXT NOT NULL, last_used TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
	 CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	 CREATE TABLE query_history (id INTEGER PRIMARY KEY AUTOINCREMENT, profile_id TEXT NOT NULL, profile_name TEXT NOT NULL, database TEXT NOT NULL, started_at TEXT NOT NULL, duration_ms REAL NOT NULL, status TEXT NOT NULL, sql_text TEXT);
	 CREATE INDEX query_history_started ON query_history(started_at);
	 CREATE TABLE recent_files (path TEXT PRIMARY KEY, opened_at TEXT NOT NULL);`,
	`CREATE TABLE workspace_tabs (position INTEGER PRIMARY KEY, data TEXT NOT NULL);
	 CREATE TABLE saved_queries (id TEXT PRIMARY KEY, title TEXT NOT NULL, sql TEXT NOT NULL, dialect TEXT NOT NULL, folder TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL);`,
}

type Store struct{ db *sql.DB }

// Open creates or upgrades the store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "workspace.db")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)"); err != nil {
		return err
	}
	var v int
	if err := s.db.QueryRow("SELECT IFNULL(MAX(version),0) FROM schema_migrations").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return errors.New("data aplikasi ini dibuat DBNyawit versi lebih baru")
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(migrations[i]); err == nil {
			_, err = tx.Exec("INSERT INTO schema_migrations VALUES (?, ?)", i+1, domain.NowUTC())
		}
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func NewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- profiles ----

func (s *Store) Profiles() ([]domain.Profile, error) {
	rows, err := s.db.Query("SELECT id, config, last_used FROM connection_profiles ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Profile{}
	for rows.Next() {
		var id, cfg, used string
		if err := rows.Scan(&id, &cfg, &used); err != nil {
			return nil, err
		}
		var p domain.Profile
		if err := json.Unmarshal([]byte(cfg), &p); err != nil {
			return nil, err
		}
		p.ID, p.LastUsed = id, used
		p.Normalize()
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Profile(id string) (domain.Profile, error) {
	ps, err := s.Profiles()
	if err != nil {
		return domain.Profile{}, err
	}
	for _, p := range ps {
		if p.ID == id {
			return p, nil
		}
	}
	return domain.Profile{}, domain.NewError(domain.CodeConflict, "Profil koneksi ini sudah tidak ada")
}

// SaveProfile inserts or updates. domain.Profile has no secret field, so none
// can end up here.
func (s *Store) SaveProfile(p domain.Profile) (domain.Profile, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return p, err
	}
	if p.ID == "" {
		p.ID = NewID()
	}
	cfg, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	_, err = s.db.Exec(`INSERT INTO connection_profiles (id, name, engine, config, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, engine = excluded.engine, config = excluded.config`, p.ID, p.Name, string(p.Engine), string(cfg), domain.NowUTC())
	return p, err
}

func (s *Store) DeleteProfile(id string) error {
	_, err := s.db.Exec("DELETE FROM connection_profiles WHERE id = ?", id)
	return err
}

func (s *Store) TouchProfile(id string) error {
	_, err := s.db.Exec("UPDATE connection_profiles SET last_used = ? WHERE id = ?", domain.NowUTC(), id)
	return err
}

// ---- settings ----

type Settings struct {
	Theme          string  `json:"theme"` // system, light, dark
	FontSize       int     `json:"fontSize"`
	EditorFontSize int     `json:"editorFontSize"`
	TabSize        int     `json:"tabSize"`
	PageSize       int     `json:"pageSize"`
	RowCap         int     `json:"rowCap"`
	HistorySQL     bool    `json:"historySql"`  // store SQL text; off by default
	HistoryDays    int     `json:"historyDays"` // entries older than this are deleted
	RestoreTabs    bool    `json:"restoreTabs"`
	ExplorerWidth  int     `json:"explorerWidth"`
	EditorRatio    float64 `json:"editorRatio"`
	WindowWidth    int     `json:"windowWidth"`
	WindowHeight   int     `json:"windowHeight"`
	Maximised      bool    `json:"maximised"`
	// Favorites and RecentObjects name database objects; newest first.
	Favorites     []Mark            `json:"favorites"`
	RecentObjects []Mark            `json:"recentObjects"`
	Shortcuts     map[string]string `json:"shortcuts"` // action to keys, only changed ones
}

type Mark struct {
	ProfileID string           `json:"profileId"`
	Ref       domain.ObjectRef `json:"ref"`
}

func Defaults() Settings {
	return Settings{Theme: "system", FontSize: 13, EditorFontSize: 13, TabSize: 4, PageSize: 200, RowCap: 1000, HistoryDays: 30,
		ExplorerWidth: 270, EditorRatio: 0.45, WindowWidth: 1280, WindowHeight: 800, Favorites: []Mark{}, RecentObjects: []Mark{}, Shortcuts: map[string]string{}}
}

func clamp[T int | float64](v *T, lo, hi T) { *v = max(lo, min(hi, *v)) }

func (c *Settings) normalize() {
	if c.Theme != "light" && c.Theme != "dark" {
		c.Theme = "system"
	}
	clamp(&c.FontSize, 10, 20)
	clamp(&c.EditorFontSize, 9, 28)
	clamp(&c.TabSize, 1, 8)
	clamp(&c.PageSize, 10, 5000)
	clamp(&c.RowCap, 10, 100000)
	clamp(&c.HistoryDays, 1, 365)
	clamp(&c.ExplorerWidth, 180, 600)
	clamp(&c.EditorRatio, 0.15, 0.85)
	clamp(&c.WindowWidth, 1024, 10000)
	clamp(&c.WindowHeight, 700, 10000)
	list := func(m []Mark, n int) []Mark {
		if m == nil {
			return []Mark{}
		}
		return m[:min(len(m), n)]
	}
	c.Favorites, c.RecentObjects = list(c.Favorites, 200), list(c.RecentObjects, 20)
	if c.Shortcuts == nil {
		c.Shortcuts = map[string]string{}
	}
}

func (s *Store) Settings() (Settings, error) {
	c := Defaults()
	var v string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = 'preferences'").Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if json.Unmarshal([]byte(v), &c) != nil {
		c = Defaults() // a damaged value must not stop the app from starting
	}
	c.normalize()
	return c, nil
}

func (s *Store) SaveSettings(c Settings) (Settings, error) {
	c.normalize()
	v, err := json.Marshal(c)
	if err != nil {
		return c, err
	}
	_, err = s.db.Exec("INSERT INTO settings VALUES ('preferences', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", string(v))
	return c, err
}

// ---- history ----

type History struct {
	ID          int64   `json:"id"`
	ProfileID   string  `json:"profileId"`
	ProfileName string  `json:"profileName"`
	Database    string  `json:"database"`
	StartedAt   string  `json:"startedAt"`
	DurationMS  float64 `json:"durationMs"`
	Status      string  `json:"status"`
	SQL         *string `json:"sql"`
}

func (s *Store) AddHistory(h History) error {
	c, err := s.Settings()
	if err != nil {
		return err
	}
	if !c.HistorySQL {
		h.SQL = nil
	}
	if _, err := s.db.Exec("INSERT INTO query_history (profile_id, profile_name, database, started_at, duration_ms, status, sql_text) VALUES (?,?,?,?,?,?,?)",
		h.ProfileID, h.ProfileName, h.Database, h.StartedAt, h.DurationMS, h.Status, h.SQL); err != nil {
		return err
	}
	_, err = s.db.Exec("DELETE FROM query_history WHERE started_at < ?", time.Now().UTC().AddDate(0, 0, -c.HistoryDays).Format(time.RFC3339Nano))
	return err
}

func (s *Store) History(limit int) ([]History, error) {
	rows, err := s.db.Query("SELECT id, profile_id, profile_name, database, started_at, duration_ms, status, sql_text FROM query_history ORDER BY id DESC LIMIT ?", min(max(limit, 1), 1000))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []History{}
	for rows.Next() {
		var h History
		if err := rows.Scan(&h.ID, &h.ProfileID, &h.ProfileName, &h.Database, &h.StartedAt, &h.DurationMS, &h.Status, &h.SQL); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Day counts the statements from Start until the next day of the list.
type Day struct {
	Start  string `json:"start"`
	Count  int    `json:"count"`
	Failed int    `json:"failed"`
}

// Activity counts history per day. days holds RFC 3339 times, oldest first; the
// last day has no end.
func (s *Store) Activity(days []string) ([]Day, error) {
	const layout = "2006-01-02T15:04:05.000Z07:00" // as AddHistory's caller writes it
	if len(days) > 31 {
		days = days[len(days)-31:]
	}
	out := make([]Day, len(days))
	at := make([]string, len(days)+1)
	at[len(days)] = "9999"
	for i, d := range days {
		t, err := time.Parse(time.RFC3339, d)
		if err != nil {
			return nil, err
		}
		at[i], out[i].Start = t.UTC().Format(layout), d
	}
	for i := range out {
		if err := s.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(status IN ('failed', 'unknown-outcome')), 0) FROM query_history WHERE started_at >= ? AND started_at < ?", at[i], at[i+1]).Scan(&out[i].Count, &out[i].Failed); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) ClearHistory() error {
	if _, err := s.db.Exec("DELETE FROM query_history"); err != nil {
		return err
	}
	// Remove the old pages from the WAL as well.
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// ---- files and tabs ----

type RecentFile struct {
	Path     string `json:"path"`
	OpenedAt string `json:"openedAt"`
}

func (s *Store) AddRecent(path string) error {
	_, err := s.db.Exec("INSERT INTO recent_files VALUES (?, ?) ON CONFLICT(path) DO UPDATE SET opened_at = excluded.opened_at", path, domain.NowUTC())
	if err == nil {
		_, err = s.db.Exec("DELETE FROM recent_files WHERE path NOT IN (SELECT path FROM recent_files ORDER BY opened_at DESC LIMIT 20)")
	}
	return err
}

func (s *Store) RemoveRecent(path string) error {
	_, err := s.db.Exec("DELETE FROM recent_files WHERE path = ?", path)
	return err
}

func (s *Store) Recent() ([]RecentFile, error) {
	rows, err := s.db.Query("SELECT path, opened_at FROM recent_files ORDER BY opened_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentFile{}
	for rows.Next() {
		var r RecentFile
		if err := rows.Scan(&r.Path, &r.OpenedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveTabs replaces the restorable tabs (opaque JSON from the UI).
func (s *Store) SaveTabs(tabs []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	if _, err := tx.Exec("DELETE FROM workspace_tabs"); err != nil {
		return err
	}
	for i, t := range tabs {
		if _, err := tx.Exec("INSERT INTO workspace_tabs VALUES (?, ?)", i, t); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Tabs() ([]string, error) {
	rows, err := s.db.Query("SELECT data FROM workspace_tabs ORDER BY position")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---- saved queries ----

type SavedQuery struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	SQL     string `json:"sql"`
	Dialect string `json:"dialect"` // empty for any
	Updated string `json:"updated"`
}

func (s *Store) SavedQueries() ([]SavedQuery, error) {
	rows, err := s.db.Query("SELECT id, title, sql, dialect, updated_at FROM saved_queries ORDER BY title COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedQuery{}
	for rows.Next() {
		var q SavedQuery
		if err := rows.Scan(&q.ID, &q.Title, &q.SQL, &q.Dialect, &q.Updated); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// SaveQuery inserts, or replaces the query with the same title.
func (s *Store) SaveQuery(q SavedQuery) (SavedQuery, error) {
	q.Title = strings.TrimSpace(q.Title)
	switch {
	case q.Title == "":
		return q, domain.NewError(domain.CodeValidation, "Isi judulnya dulu")
	case len(q.SQL) > 1<<20:
		return q, domain.NewError(domain.CodeValidation, "Query tersimpan maksimal 1 MiB. Simpan sebagai file saja.")
	}
	q.ID, q.Updated = NewID(), domain.NowUTC()
	tx, err := s.db.Begin()
	if err != nil {
		return q, err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after the commit
	if _, err := tx.Exec("DELETE FROM saved_queries WHERE title = ?", q.Title); err != nil {
		return q, err
	}
	if _, err := tx.Exec("INSERT INTO saved_queries (id, title, sql, dialect, updated_at) VALUES (?, ?, ?, ?, ?)", q.ID, q.Title, q.SQL, q.Dialect, q.Updated); err != nil {
		return q, err
	}
	return q, tx.Commit()
}

func (s *Store) DeleteQuery(id string) error {
	_, err := s.db.Exec("DELETE FROM saved_queries WHERE id = ?", id)
	return err
}
