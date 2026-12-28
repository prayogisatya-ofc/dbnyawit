// Package integration runs against the disposable servers in
// tests/docker-compose.yml. Tests skip unless DBN_INTEGRATION=1.
package integration

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dbnyawit/internal/domain"
)

type Server struct {
	Key     string
	Profile domain.Profile
	// HasCA is true when the server presents the fixture certificate.
	HasCA bool
}

var Password = cmp.Or(os.Getenv("DBN_TEST_PASSWORD"), "Nyawit_Test1")

func FixturePath(name string) string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(f), "..", "fixtures", name)
}

func Servers() []Server {
	mk := func(key string, e domain.Engine, port int, ca bool) Server {
		p := domain.Profile{ID: key, Name: key, Engine: e, Host: "localhost", Port: port, User: "root", Database: "dbn_test", TLSMode: domain.TLSInsecure}
		if e == domain.SQLServer {
			p.User = "sa"
		}
		if ca {
			p.TLSMode, p.TLSCAFile = domain.TLSVerify, FixturePath("certs/ca.pem")
		}
		if key == "mariadb106" || key == "mariadb1011" {
			p.TLSMode = domain.TLSDisabled // these images ship without a certificate
		}
		if key == "mysql57" {
			p.TLSCompat = domain.TLSRSA
		}
		p.Normalize()
		return Server{key, p, ca}
	}
	return []Server{
		mk("mysql84", domain.MySQL, 13384, true), mk("mysql80", domain.MySQL, 13380, false), mk("mysql57", domain.MySQL, 13357, false),
		mk("mariadb106", domain.MariaDB, 13106, false), mk("mariadb1011", domain.MariaDB, 13111, false), mk("mariadb114", domain.MariaDB, 13114, true),
		mk("mssql2022", domain.SQLServer, 14322, true), mk("mssql2019", domain.SQLServer, 14319, false), mk("mssql2017", domain.SQLServer, 14317, false),
	}
}

// Primary returns one MySQL and one SQL Server for service-level tests.
func Primary() []Server {
	s := Servers()
	return []Server{s[0], s[6]}
}

func Need(t testing.TB) {
	t.Helper()
	if os.Getenv("DBN_INTEGRATION") == "" {
		t.Skip("set DBN_INTEGRATION=1 and start ./scripts/fixtures.sh up")
	}
}
