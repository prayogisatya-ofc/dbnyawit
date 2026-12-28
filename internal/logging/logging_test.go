package logging

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	for _, s := range []string{"password=hunter2;x", "Pwd: 'hunter2'", "sqlserver://sa:hunter2@host/db", "CREATE USER a IDENTIFIED BY 'hunter2'", `token="hunter2"`} {
		if r := Redact(s); strings.Contains(r, "hunter2") {
			t.Errorf("%q → %q", s, r)
		}
	}
}
