package app

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The TypeScript wrapper is written by hand, so check it against the real
// methods: every call must exist with the same number of arguments.
func TestBindings(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/bindings/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	typ := reflect.TypeFor[*App]()
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`call<.*>\('(\w+)'([^)]*)\)`).FindAllStringSubmatch(string(src), -1) {
		used[m[1]] = true
		f, ok := typ.MethodByName(m[1])
		if !ok {
			t.Errorf("%s does not exist in Go", m[1])
			continue
		}
		if got, want := strings.Count(m[2], ","), f.Type.NumIn()-1; got != want {
			t.Errorf("%s: %d arguments in TypeScript, %d in Go", m[1], got, want)
		}
	}
	for i := range typ.NumMethod() {
		n := typ.Method(i).Name
		if !used[n] && n != "Shutdown" && n != "BeforeClose" {
			t.Errorf("%s is not used by the UI", n)
		}
	}
	if len(used) < 30 {
		t.Errorf("only %d calls found", len(used))
	}
}
