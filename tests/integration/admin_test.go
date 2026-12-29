package integration

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dbnyawit/internal/admin"
	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/sshtunnel"
)

func TestSessionsAndPlans(t *testing.T) {
	Need(t)
	for _, srv := range Servers() {
		t.Run(srv.Key, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, srv, nil)
			c, _ := r.mgr.Get(r.p.ID)
			ctx := context.Background()
			s, err := admin.Sessions(ctx, c)
			if err != nil || len(s.Rows) == 0 || len(s.Columns) < 6 {
				t.Fatalf("%v %+v", err, s)
			}
			r.run("t", "DROP TABLE IF EXISTS plan_t")
			r.ok("t", "CREATE TABLE plan_t (id INT PRIMARY KEY)")
			r.ok("t", "INSERT INTO plan_t VALUES (1)")
			for _, q := range []string{"SELECT * FROM plan_t WHERE id = 1", "DELETE FROM plan_t WHERE id = 1"} {
				p, err := admin.Explain(ctx, c, "dbn_test", q, 0)
				if err != nil || len(p.Rows) == 0 {
					t.Errorf("%s: %v", q, err)
				}
			}
			for _, q := range []string{"ANALYZE DELETE FROM plan_t", "/*!80018 ANALYZE */ DELETE FROM plan_t", "ANALYZE FORMAT=JSON DELETE FROM plan_t"} {
				if !r.ms {
					if _, err := admin.Explain(ctx, c, "dbn_test", q, 0); domain.AsError(err).Code != domain.CodeUnsupported {
						t.Errorf("%s: %v", q, err)
					}
				}
			}
			if r.val("t", "SELECT COUNT(*) FROM plan_t") != "1" {
				t.Error("explaining executed the statement")
			}
		})
	}
}

// startSSHD runs a private server; it needs the OpenSSH server binary.
func startSSHD(t *testing.T, dir string, port int, hostKey string) {
	t.Helper()
	bin, err := exec.LookPath("/usr/sbin/sshd")
	if err != nil {
		t.Skip("sshd is not installed")
	}
	conf := filepath.Join(dir, fmt.Sprintf("sshd%d.conf", port))
	text := fmt.Sprintf("Port %d\nListenAddress 127.0.0.1\nHostKey %s\nAuthorizedKeysFile %s\nPasswordAuthentication no\nUsePAM no\nStrictModes no\nPermitRootLogin yes\nPidFile none\nAllowTcpForwarding yes\n", port, hostKey, filepath.Join(dir, "client.pub"))
	if err := os.WriteFile(conf, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll("/run/sshd", 0o755)
	cmd := exec.Command(bin, "-D", "-e", "-f", conf)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	time.Sleep(300 * time.Millisecond)
}

func TestSSHTunnel(t *testing.T) {
	Need(t)
	dir := t.TempDir()
	keygen := func(name, pass string) string {
		f := filepath.Join(dir, name)
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-f", f).CombinedOutput(); err != nil {
			t.Skipf("ssh-keygen: %s", out)
		}
		return f
	}
	key, hostKey, other := keygen("client", "phrase-1"), keygen("host", ""), keygen("host2", "")
	const port = 22822
	startSSHD(t, dir, port, hostKey)
	startSSHD(t, dir, port+1, other)
	me, _ := user.Current()
	for _, srv := range Servers() {
		if srv.Key != "mysql84" && srv.Key != "mssql2022" {
			continue
		}
		t.Run(srv.Key, func(t *testing.T) {
			ctx := context.Background()
			hosts := sshtunnel.NewHosts(t.TempDir())
			m := connection.NewManager(hosts)
			p := srv.Profile
			p.ID, p.Name = "ssh", "ssh"
			p.SSHHost, p.SSHPort, p.SSHUser, p.SSHAuth, p.SSHKeyFile = "127.0.0.1", port, me.Username, domain.SSHKey, key
			l := connection.Login{Password: Password, SSH: "phrase-1"}
			code := func(p domain.Profile, l connection.Login) (domain.Code, *domain.Error) {
				_, err := m.Test(ctx, p, l)
				if err == nil {
					return "", nil
				}
				return domain.AsError(err).Code, domain.AsError(err)
			}
			if c, _ := code(p, connection.Login{Password: Password}); c != domain.CodeSSHPassword {
				t.Errorf("no passphrase: %s", c)
			}
			if c, _ := code(p, connection.Login{Password: Password, SSH: "wrong-phrase"}); c != domain.CodeAuth {
				t.Errorf("wrong passphrase: %s", c)
			}
			c, e := code(p, l)
			if c != domain.CodeHostKey || !strings.Contains(e.Hint, "SHA256:") {
				t.Fatalf("unknown host: %s %+v", c, e)
			}
			out, _ := exec.Command("ssh-keygen", "-lf", hostKey+".pub").Output()
			print := e.Hint[strings.Index(e.Hint, "SHA256:"):]
			if !strings.Contains(string(out), print) {
				t.Errorf("fingerprint %s, OpenSSH says %s", print, out)
			}
			if err := hosts.Trust(p.SSHHost, port, "SHA256:other"); err == nil {
				t.Error("another fingerprint was accepted")
			}
			if err := hosts.Trust(p.SSHHost, port, print); err != nil {
				t.Fatal(err)
			}
			if c, e := code(p, l); c != "" {
				t.Fatalf("%+v", e)
			}
			// The database is reached from the SSH server, and closes with the profile.
			if _, err := m.Connect(ctx, p, l); err != nil {
				t.Fatal(err)
			}
			conn, _ := m.Get("ssh")
			var one int
			if err := conn.DB.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil || one != 1 {
				t.Error(err)
			}
			m.Disconnect("ssh")
			if err := conn.DB.PingContext(ctx); err == nil {
				t.Error("still connected")
			}
			bad := p
			bad.Port = 1
			if c, e := code(bad, l); c != domain.CodeNetwork || !strings.Contains(e.Message, "Server SSH tidak bisa menghubungi") {
				t.Errorf("unreachable database: %+v", e)
			}
			bad = p
			bad.SSHUser = "nobody-here"
			if c, e := code(bad, l); c != domain.CodeAuth {
				t.Errorf("wrong user: %+v", e)
			}
			// The same address answers with another key: pretend by moving the entry.
			known := hosts.Path()
			b, _ := os.ReadFile(known)
			if err := os.WriteFile(known, []byte(strings.Replace(string(b), fmt.Sprint(port), fmt.Sprint(port+1), 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			bad = p
			bad.SSHPort = port + 1
			if c, e := code(bad, l); c != domain.CodeHostChanged {
				t.Errorf("changed host: %+v", e)
			}
			if err := hosts.Forget(p.SSHHost, port+1); err != nil {
				t.Fatal(err)
			}
			if c, _ := code(bad, l); c != domain.CodeHostKey {
				t.Errorf("after forgetting: %s", c)
			}
		})
	}
}
