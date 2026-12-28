package sqlfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dbnyawit/internal/domain"
)

func u16(s string, big bool) []byte {
	var b []byte
	for _, r := range "\uFEFF" + s {
		if big {
			b = append(b, byte(r>>8), byte(r))
		} else {
			b = append(b, byte(r), byte(r>>8))
		}
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	text := "SELECT 'é漢';\r\nGO\r\n"
	for name, c := range map[string]struct {
		raw      []byte
		enc, eol string
	}{
		"utf-8 lf":   {[]byte("SELECT 'é';\n"), "utf-8", "lf"},
		"utf-8 crlf": {[]byte(text), "utf-8", "crlf"},
		"bom":        {append([]byte{0xEF, 0xBB, 0xBF}, text...), "utf-8-bom", "crlf"},
		"utf-16le":   {u16(text, false), "utf-16le", "crlf"},
		"utf-16be":   {u16(text, true), "utf-16be", "crlf"},
		"empty":      {nil, "utf-8", "lf"},
	} {
		p := filepath.Join(t.TempDir(), "a.sql")
		_ = os.WriteFile(p, c.raw, 0o600)
		f, err := Open(p, "")
		if err != nil || f.Encoding != c.enc || f.EOL != c.eol || f.MixedEOL || bytes.Contains([]byte(f.Text), []byte("\r")) {
			t.Errorf("%s: %+v %v", name, f, err)
			continue
		}
		if _, err := Save(*f, false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		got, _ := os.ReadFile(p)
		if !bytes.Equal(got, c.raw) {
			t.Errorf("%s: bytes changed: % x", name, got)
		}
		if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Errorf("%s: permissions changed to %v", name, st.Mode())
		}
	}
}

func TestEncodingIsNeverGuessed(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.sql")
	_ = os.WriteFile(p, []byte("SELECT 'caf\xe9'"), 0o600)
	if _, err := Open(p, ""); err == nil || domain.AsError(err).Hint != "choose-encoding" {
		t.Fatal(err)
	}
	f, err := Open(p, "windows-1252")
	if err != nil || f.Text != "SELECT 'café'" {
		t.Fatalf("%+v %v", f, err)
	}
	f.Text += " 漢"
	if _, err := Save(*f, false); err == nil {
		t.Error("lossy save accepted")
	}
}

func TestExternalChangeIsNotOverwritten(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.sql")
	_ = os.WriteFile(p, []byte("one"), 0o600)
	f, _ := Open(p, "")
	_ = os.WriteFile(p, []byte("two"), 0o600)
	f.Text = "mine"
	if _, err := Save(*f, false); domain.AsError(err) == nil || domain.AsError(err).Code != domain.CodeConflict {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "two" {
		t.Fatal("overwritten")
	}
	if _, err := Save(*f, true); err != nil {
		t.Fatal(err)
	}
}

func TestWriteAtomicFailureKeepsOriginal(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "a.csv")
	_ = os.WriteFile(p, []byte("old"), 0o600)
	err := WriteAtomic(p, func(f *os.File) error { _, _ = f.WriteString("half"); return errors.New("disk full") })
	if b, _ := os.ReadFile(p); err == nil || string(b) != "old" {
		t.Fatal(err, string(b))
	}
	if e, _ := os.ReadDir(d); len(e) != 1 {
		t.Fatal("temporary file left behind")
	}
}
