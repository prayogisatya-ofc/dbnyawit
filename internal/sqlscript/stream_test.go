package sqlscript

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"dbnyawit/internal/domain"
)

func drain(s *Stream) (out []Unit, err error) {
	for {
		u, err := s.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, u)
	}
}

// The stream must find exactly what Split finds, wherever the reads end.
func TestStreamMatchesSplit(t *testing.T) {
	my := "-- c; x\nINSERT INTO t VALUES ('a;''b\\';\n', \"q\"); SELECT 1; DELIMITER in text;\nDELIMITER $$\nCREATE PROCEDURE p() BEGIN SELECT ';'; END$$\n/* ; $$ */ SELECT 2 $$\ndelimiter ;\nSELECT '漢字';\n# done;\nSELECT 3"
	ms := "SELECT 'x\nGO\n' AS [G;O]\nGO\n/* GO\n /* nested\nGO\n*/ */ CREATE PROC p AS SELECT 1; SELECT 2\ngo 3\r\nSELECT 4 AS\n GOTO_x\nGO\n\nGO\nSELECT 'end'"
	pad := strings.Repeat("-- padding ' line ;\n", 20000) // several buffers
	for _, c := range []struct {
		d   domain.Dialect
		src string
	}{{domain.DialectMySQL, my}, {domain.DialectTSQL, ms}, {domain.DialectMySQL, my + "\n;\n" + pad + my}, {domain.DialectTSQL, ms + "\nGO\n" + strings.Repeat("SELECT 'GO\nGO' -- x\nGO\n", 40000) + ms}} {
		want, err := Split(c.src, c.d)
		if err != nil {
			t.Fatal(err)
		}
		got, err := drain(NewStream(strings.NewReader(c.src), c.d))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, %d and %d units", c.d, err, len(got), len(want))
		}
	}
	// Every possible cut.
	for _, c := range []struct {
		d   domain.Dialect
		src string
	}{{domain.DialectMySQL, my}, {domain.DialectTSQL, ms}} {
		want, _ := Split(c.src, c.d)
		for i := range len(c.src) {
			s := NewStream(iotest.HalfReader(strings.NewReader(c.src[i:])), c.d)
			s.buf = []byte(c.src[:i])
			got, err := drain(s)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s cut at %d: %v %v", c.d, i, err, got)
			}
			// Splitting a prefix must never yield a unit that is not in the whole.
			n := strings.LastIndexByte(c.src[:i], '\n') + 1
			b, err := split(c.src[:n], c.d, position{line: 1, clean: true, delim: ";"}, false)
			if err != nil || len(b.units) > len(want) || !reflect.DeepEqual(append([]Unit{}, b.units...), append([]Unit{}, want[:len(b.units)]...)) {
				t.Fatalf("%s prefix %d: %v %v", c.d, n, err, b.units)
			}
		}
	}
}

func TestStreamErrors(t *testing.T) {
	for _, src := range []string{"SELECT 1;\nSELECT 'open", "SELECT 1;\n/* open"} {
		got, err := drain(NewStream(strings.NewReader(src), domain.DialectMySQL))
		if err == nil || domain.AsError(err).Line != 2 {
			t.Errorf("%q: %v %v", src, got, err)
		}
	}
	s := NewStream(strings.NewReader("SELECT '"+strings.Repeat("x\n", 1<<20)+"'"), domain.DialectTSQL)
	s.Max = 1 << 20
	if _, err := drain(s); err == nil {
		t.Error("a too large unit was accepted")
	}
}
