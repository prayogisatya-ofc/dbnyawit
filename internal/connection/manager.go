// Package connection owns the connection pools and the write-protection state
// of every connected profile.
package connection

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"time"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/adapter/registry"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sshtunnel"
)

type Status string

const (
	Disconnected Status = "disconnected"
	Connecting   Status = "connecting"
	Connected    Status = "connected"
	Failed       Status = "error"
)

// UnlockFor is how long a write unlock lasts. It is never persisted.
const UnlockFor = 15 * time.Minute

// JobsPerProfile bounds concurrently running jobs.
const JobsPerProfile = 2

type State struct {
	ProfileID     string             `json:"profileId"`
	Status        Status             `json:"status"`
	Info          *domain.ServerInfo `json:"info"`
	Error         *domain.Error      `json:"error"`
	ReadOnly      bool               `json:"readOnly"`      // effective now
	UnlockedUntil string             `json:"unlockedUntil"` // RFC 3339, empty when locked
}

type Conn struct {
	Profile domain.Profile
	tunnel  *sshtunnel.Tunnel
	Adapter adapter.Adapter
	DB      *sql.DB
	Info    domain.ServerInfo
	Jobs    chan struct{}

	mu       sync.Mutex
	unlocked time.Time
	sessions int
}

// ReadOnly reports whether writes are blocked now.
func (c *Conn) ReadOnly() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Profile.ReadOnly && time.Now().After(c.unlocked)
}

// AcquireSession pins one physical connection. One pool slot always stays
// free for metadata and for cancelling.
func (c *Conn) AcquireSession(ctx context.Context) (*sql.Conn, error) {
	c.mu.Lock()
	if c.sessions >= c.Profile.MaxConns-1 {
		c.mu.Unlock()
		e := domain.NewError(domain.CodeValidation, "All %d sessions of this connection are in use", c.Profile.MaxConns-1)
		e.Hint = "Close a SQL tab, or raise the pool limit in the connection's Advanced tab."
		return nil, e
	}
	c.sessions++
	c.mu.Unlock()
	conn, err := c.DB.Conn(ctx)
	if err != nil {
		c.releaseSlot()
	}
	return conn, err
}

func (c *Conn) releaseSlot() {
	c.mu.Lock()
	c.sessions--
	c.mu.Unlock()
}

// ReleaseSession closes the physical connection, so no session state can leak
// into the pool. The server rolls back whatever was open.
func (c *Conn) ReleaseSession(conn *sql.Conn) {
	Discard(conn)
	c.releaseSlot()
}

func (c *Conn) Sessions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions
}

// Close closes the pool and then the tunnel below it.
func (c *Conn) Close() {
	_ = c.DB.Close()
	if c.tunnel != nil {
		c.tunnel.Close()
	}
}

// Login holds the secrets of one connection attempt.
type Login struct{ Password, SSH string }

func (l Login) scrub(e *domain.Error) *domain.Error { return scrub(scrub(e, l.Password), l.SSH) }

type Manager struct {
	Hosts  *sshtunnel.Hosts
	mu     sync.Mutex
	conns  map[string]*Conn
	states map[string]State
	// OnState is called after every change; OnClose before a pool closes.
	OnState func(State)
	OnClose func(profileID string)
}

func NewManager(hosts *sshtunnel.Hosts) *Manager {
	return &Manager{Hosts: hosts, conns: map[string]*Conn{}, states: map[string]State{}, OnState: func(State) {}, OnClose: func(string) {}}
}

func scrub(e *domain.Error, password string) *domain.Error {
	if e != nil && len(password) >= 4 {
		e.Message = strings.ReplaceAll(e.Message, password, "•••")
	}
	return e
}

func dial(ctx context.Context, p domain.Profile, l Login, hosts *sshtunnel.Hosts) (*Conn, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return nil, err
	}
	a, err := registry.For(p.Engine)
	if err != nil {
		return nil, err
	}
	var opt adapter.Options
	var tunnel *sshtunnel.Tunnel
	if p.SSHHost != "" {
		if tunnel, err = sshtunnel.Open(ctx, p, l.SSH, hosts); err != nil {
			return nil, l.scrub(domain.AsError(err))
		}
		opt.Dial = tunnel.Dial
	}
	fail := func(e *domain.Error) (*Conn, error) {
		if tunnel != nil {
			tunnel.Close()
		}
		return nil, l.scrub(e)
	}
	db, err := a.Open(p, l.Password, opt)
	if err != nil {
		return fail(a.MapError(err))
	}
	db.SetMaxOpenConns(p.MaxConns)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	// The driver timeouts cover dialing only; this also bounds TLS and login.
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.ConnectTimeout)*time.Second)
	defer cancel()
	info, err := a.Info(ctx, db, p)
	if err != nil {
		_ = db.Close()
		e := a.MapError(err)
		if ctx.Err() == context.DeadlineExceeded {
			e = domain.WrapError(domain.CodeTimeout, err, "The server did not respond within %d seconds", p.ConnectTimeout)
		}
		return fail(e)
	}
	return &Conn{Profile: p, tunnel: tunnel, Adapter: a, DB: db, Info: info, Jobs: make(chan struct{}, JobsPerProfile)}, nil
}

type TestResult struct {
	Info      domain.ServerInfo `json:"info"`
	LatencyMS float64           `json:"latencyMs"` // one round trip on an open connection
	ConnectMS float64           `json:"connectMs"`
}

// Test connects, measures and disconnects. Nothing is stored.
func (m *Manager) Test(ctx context.Context, p domain.Profile, l Login) (TestResult, error) {
	t := time.Now()
	c, err := dial(ctx, p, l, m.Hosts)
	if err != nil {
		return TestResult{}, err
	}
	defer c.Close()
	r := TestResult{Info: c.Info, ConnectMS: ms(time.Since(t))}
	t = time.Now()
	if err := c.DB.QueryRowContext(ctx, "SELECT 1").Scan(new(int)); err != nil {
		return r, l.scrub(c.Adapter.MapError(err))
	}
	r.LatencyMS = ms(time.Since(t))
	return r, nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (m *Manager) set(s State) {
	m.mu.Lock()
	m.states[s.ProfileID] = s
	m.mu.Unlock()
	m.OnState(s)
}

func (m *Manager) Connect(ctx context.Context, p domain.Profile, l Login) (State, error) {
	m.mu.Lock()
	if m.states[p.ID].Status == Connecting {
		m.mu.Unlock()
		return State{}, domain.NewError(domain.CodeConflict, "Already connecting")
	}
	if c := m.conns[p.ID]; c != nil {
		s := m.states[p.ID]
		m.mu.Unlock()
		return s, nil
	}
	m.states[p.ID] = State{ProfileID: p.ID, Status: Connecting, ReadOnly: p.ReadOnly}
	s := m.states[p.ID]
	m.mu.Unlock()
	m.OnState(s)

	c, err := dial(ctx, p, l, m.Hosts)
	if err != nil {
		e := domain.AsError(err)
		m.set(State{ProfileID: p.ID, Status: Failed, Error: e, ReadOnly: p.ReadOnly})
		return State{}, e
	}
	m.mu.Lock()
	m.conns[p.ID] = c
	m.mu.Unlock()
	s = State{ProfileID: p.ID, Status: Connected, Info: &c.Info, ReadOnly: p.ReadOnly}
	m.set(s)
	return s, nil
}

func (m *Manager) Get(profileID string) (*Conn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.conns[profileID]; c != nil {
		return c, nil
	}
	return nil, domain.NewError(domain.CodeNetwork, "Not connected")
}

func (m *Manager) Disconnect(profileID string) {
	m.OnClose(profileID)
	m.mu.Lock()
	c := m.conns[profileID]
	delete(m.conns, profileID)
	m.mu.Unlock()
	if c != nil {
		c.Close()
	}
	m.set(State{ProfileID: profileID, Status: Disconnected})
}

func (m *Manager) Close() {
	for _, s := range m.States() {
		m.Disconnect(s.ProfileID)
	}
}

func (m *Manager) States() []State {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]State, 0, len(m.states))
	for _, s := range m.states {
		if s.UnlockedUntil != "" {
			if t, err := time.Parse(time.RFC3339, s.UnlockedUntil); err == nil && time.Now().After(t) {
				s.UnlockedUntil, s.ReadOnly = "", true
			}
		}
		out = append(out, s)
	}
	return out
}

// Unlock allows writes on a read-only profile for a limited time. The user
// must type the profile name, which proves which server they mean.
func (m *Manager) Unlock(profileID, typedName string) (State, error) {
	c, err := m.Get(profileID)
	if err != nil {
		return State{}, err
	}
	if typedName != c.Profile.Name {
		return State{}, domain.NewError(domain.CodeValidation, "The name does not match %q", c.Profile.Name)
	}
	until := time.Now().Add(UnlockFor)
	c.mu.Lock()
	c.unlocked = until
	c.mu.Unlock()
	s := State{ProfileID: profileID, Status: Connected, Info: &c.Info, UnlockedUntil: until.UTC().Format(time.RFC3339)}
	m.set(s)
	time.AfterFunc(UnlockFor+time.Second, func() {
		c.mu.Lock()
		expired := time.Now().After(c.unlocked) && !c.unlocked.IsZero()
		c.mu.Unlock()
		if expired {
			_, _ = m.Lock(profileID)
		}
	})
	return s, nil
}

func (m *Manager) Lock(profileID string) (State, error) {
	c, err := m.Get(profileID)
	if err != nil {
		return State{}, err
	}
	c.mu.Lock()
	c.unlocked = time.Time{}
	c.mu.Unlock()
	s := State{ProfileID: profileID, Status: Connected, Info: &c.Info, ReadOnly: c.Profile.ReadOnly}
	m.set(s)
	return s, nil
}
