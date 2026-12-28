package credentials

import (
	"strings"
	"testing"
)

// Runs against the real store: Secret Service on Linux (scripts/with-keyring.sh)
// or Credential Manager on Windows.
func TestStore(t *testing.T) {
	var s Store
	if !s.Available() {
		t.Skip("no credential store in this environment")
	}
	const id = "test-profile/ssh"
	secret := `p@ss "word" é 漢 ` + strings.Repeat("x", 200)
	if err := s.Set(id, secret); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Get(id); !ok || got != secret {
		t.Errorf("%v %q", ok, got)
	}
	for range 2 { // deleting twice is fine
		if err := s.Delete(id); err != nil {
			t.Error(err)
		}
	}
	if _, ok := s.Get(id); ok {
		t.Error("still stored")
	}
}
