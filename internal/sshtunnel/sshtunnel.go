// Package sshtunnel reaches a database through an SSH server. Host keys are
// always verified against the application's own known_hosts file; an unknown
// key needs the user's review and a changed key is refused.
package sshtunnel

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"dbnyawit/internal/domain"
)

// Hosts keeps verified host keys, and unknown ones until the user decides.
type Hosts struct {
	path    string
	mu      sync.Mutex
	pending map[string]ssh.PublicKey
}

func NewHosts(dir string) *Hosts {
	return &Hosts{path: filepath.Join(dir, "known_hosts"), pending: map[string]ssh.PublicKey{}}
}

// Path is where trusted keys are stored.
func (h *Hosts) Path() string { return h.path }

func address(host string, port int) string {
	return knownhosts.Normalize(net.JoinHostPort(host, strconv.Itoa(port)))
}

func (h *Hosts) read() ([]byte, error) {
	b, err := os.ReadFile(h.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

func (h *Hosts) callback(addr string) ssh.HostKeyCallback {
	return func(name string, remote net.Addr, key ssh.PublicKey) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		unknown := func() error {
			h.pending[addr] = key
			e := domain.NewError(domain.CodeHostKey, "The SSH server %s is not known yet", addr)
			e.Hint = key.Type() + " " + ssh.FingerprintSHA256(key)
			return e
		}
		if _, err := os.Stat(h.path); os.IsNotExist(err) {
			return unknown()
		}
		check, err := knownhosts.New(h.path)
		if err != nil {
			return domain.WrapError(domain.CodeInternal, err, "The list of known SSH servers cannot be read")
		}
		err = check(name, remote, key)
		var ke *knownhosts.KeyError
		switch {
		case err == nil:
			return nil
		case errors.As(err, &ke) && len(ke.Want) == 0:
			return unknown()
		}
		e := domain.NewError(domain.CodeHostChanged, "The identity of the SSH server %s has changed. The connection was refused.", addr)
		e.Hint = fmt.Sprintf("Someone may be intercepting the connection, or the server was reinstalled. It now presents %s %s. Ask its administrator. If the change is expected, remove the stored key in the connection's SSH tab.", key.Type(), ssh.FingerprintSHA256(key))
		return e
	}
}

// algorithms asks for the key types already stored for a server, so that a
// server with several keys is not mistaken for a changed one.
func (h *Hosts) algorithms(addr string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, _ := h.read()
	var out []string
	for len(b) > 0 {
		_, hosts, key, _, rest, err := ssh.ParseKnownHosts(b)
		if err != nil {
			break
		}
		for _, x := range hosts {
			if x == addr {
				if key.Type() == ssh.KeyAlgoRSA {
					out = append(out, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
				} else {
					out = append(out, key.Type())
				}
			}
		}
		b = rest
	}
	return out
}

// Trust stores the key that was shown to the user with this fingerprint.
func (h *Hosts) Trust(host string, port int, fingerprint string) error {
	addr := address(host, port)
	h.mu.Lock()
	defer h.mu.Unlock()
	key := h.pending[addr]
	if key == nil || subtle.ConstantTimeCompare([]byte(ssh.FingerprintSHA256(key)), []byte(fingerprint)) != 1 {
		return domain.NewError(domain.CodeValidation, "Connect again and review the fingerprint first")
	}
	f, err := os.OpenFile(h.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(knownhosts.Line([]string{addr}, key) + "\n")
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		delete(h.pending, addr)
	}
	return err
}

// Forget removes the stored keys of a server.
func (h *Hosts) Forget(host string, port int) error {
	addr := address(host, port)
	h.mu.Lock()
	defer h.mu.Unlock()
	b, err := h.read()
	if err != nil {
		return err
	}
	var keep []string
	for l := range strings.Lines(string(b)) {
		if name, _, _ := strings.Cut(l, " "); name != addr {
			keep = append(keep, l)
		}
	}
	return os.WriteFile(h.path, []byte(strings.Join(keep, "")), 0o600)
}

// Tunnel is one SSH connection that carries every database connection.
type Tunnel struct {
	p      domain.Profile
	secret string
	hosts  *Hosts
	mu     sync.Mutex
	client *ssh.Client
	closed bool
}

func Open(ctx context.Context, p domain.Profile, secret string, hosts *Hosts) (*Tunnel, error) {
	t := &Tunnel{p: p, secret: secret, hosts: hosts}
	c, err := t.connect(ctx)
	if err != nil {
		return nil, err
	}
	t.client = c
	return t, nil
}

func (t *Tunnel) auth() ([]ssh.AuthMethod, error) {
	if t.p.SSHAuth != domain.SSHKey {
		return []ssh.AuthMethod{ssh.Password(t.secret), ssh.KeyboardInteractive(func(_, _ string, q []string, echo []bool) ([]string, error) {
			out := make([]string, len(q))
			for i := range q {
				if !echo[i] { // only hidden prompts ask for the password
					out[i] = t.secret
				}
			}
			return out, nil
		})}, nil
	}
	b, err := os.ReadFile(t.p.SSHKeyFile)
	if err != nil {
		return nil, domain.WrapError(domain.CodeValidation, err, "The SSH key file cannot be read")
	}
	k, err := ssh.ParsePrivateKey(b)
	var need *ssh.PassphraseMissingError
	if errors.As(err, &need) {
		if t.secret == "" {
			return nil, domain.NewError(domain.CodeSSHPassword, "Enter the passphrase of the SSH key")
		}
		k, err = ssh.ParsePrivateKeyWithPassphrase(b, []byte(t.secret))
	}
	if err != nil {
		e := domain.WrapError(domain.CodeAuth, err, "The SSH key cannot be used. Check the passphrase and the file format.")
		return nil, e
	}
	return []ssh.AuthMethod{ssh.PublicKeys(k)}, nil
}

func (t *Tunnel) connect(ctx context.Context) (*ssh.Client, error) {
	auth, err := t.auth()
	if err != nil {
		return nil, err
	}
	limit := time.Duration(t.p.ConnectTimeout) * time.Second
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	addr := address(t.p.SSHHost, t.p.SSHPort)
	raw := net.JoinHostPort(t.p.SSHHost, strconv.Itoa(t.p.SSHPort))
	conn, err := (&net.Dialer{KeepAlive: 30 * time.Second}).DialContext(ctx, "tcp", raw)
	if err != nil {
		return nil, domain.WrapError(domain.CodeNetwork, err, "Cannot reach the SSH server %s", addr)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() }) // bounds the handshake
	defer stop()
	c, chans, reqs, err := ssh.NewClientConn(conn, raw, &ssh.ClientConfig{User: t.p.SSHUser, Auth: auth,
		HostKeyCallback: t.hosts.callback(addr), HostKeyAlgorithms: t.hosts.algorithms(addr)})
	if err != nil {
		_ = conn.Close()
		var de *domain.Error
		switch {
		case errors.As(err, &de):
			return nil, de
		case ctx.Err() != nil:
			return nil, domain.WrapError(domain.CodeTimeout, err, "The SSH server %s did not respond within %d seconds", addr, t.p.ConnectTimeout)
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, domain.WrapError(domain.CodeAuth, err, "The SSH server %s rejected the login of %s", addr, t.p.SSHUser)
		}
		return nil, domain.WrapError(domain.CodeNetwork, err, "The SSH connection to %s failed", addr)
	}
	client := ssh.NewClient(c, chans, reqs)
	go keepAlive(client)
	return client, nil
}

// keepAlive notices a dead connection that TCP does not report.
func keepAlive(c *ssh.Client) {
	gone := make(chan struct{})
	go func() { _ = c.Wait(); close(gone) }()
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-gone:
			return
		case <-tick.C:
			dead := time.AfterFunc(20*time.Second, func() { _ = c.Close() })
			_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
			dead.Stop()
			if err != nil {
				_ = c.Close()
				return
			}
		}
	}
}

// Dial opens a connection to the database as seen from the SSH server. When
// the SSH connection was lost it is opened again; running statements are not
// affected by that, they already failed with the old one.
func (t *Tunnel) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil, domain.NewError(domain.CodeNetwork, "The SSH tunnel is closed")
	}
	if t.client != nil {
		conn, err := t.client.DialContext(ctx, network, addr)
		var refused *ssh.OpenChannelError
		if err == nil {
			return conn, nil
		}
		if errors.As(err, &refused) {
			return nil, domain.WrapError(domain.CodeNetwork, err, "The SSH server cannot reach %s: %s", addr, refused.Message)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		_ = t.client.Close()
		t.client = nil
	}
	c, err := t.connect(ctx)
	if err != nil {
		return nil, err
	}
	t.client = c
	return c.DialContext(ctx, network, addr)
}

func (t *Tunnel) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	if t.client != nil {
		_ = t.client.Close()
	}
}
