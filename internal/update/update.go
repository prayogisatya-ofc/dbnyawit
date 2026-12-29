// Package update asks GitHub for the newest release when the user wants to
// know. It downloads and installs nothing: the browser and the user do that.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbnyawit/internal/domain"
)

const (
	page    = "https://github.com/prayogisatya-ofc/dbnyawit/releases"
	timeout = 15 * time.Second
	maxBody = 4 << 20
)

// Source is the list of releases; the e2e build replaces it.
var Source = "https://api.github.com/repos/prayogisatya-ofc/dbnyawit/releases?per_page=30"

// System says how this copy was installed.
type System struct{ OS, Arch, Executable string }

type Info struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"`
	Notes   string `json:"notes"`
	File    string `json:"file"`    // name of the package for this system, or empty
	Command string `json:"command"` // installs the downloaded file, or empty
	// URL stays in the backend, so that the interface cannot open anything else.
	URL string `json:"-"`
}

type release struct {
	Tag    string `json:"tag_name"`
	Notes  string `json:"body"`
	Draft  bool   `json:"draft"`
	Assets []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

var format = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})(?:-rc\.(\d{1,6}))?$`)

// installed matches the two folders the Windows installer uses.
var installed = regexp.MustCompile(`(?i)\\(program files|appdata\\local\\programs)\\`)

// parse makes versions comparable; a final version is above its candidates.
func parse(s string) (v [4]int, ok bool) {
	m := format.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	if m[4] == "" {
		v[3] = math.MaxInt
	}
	return v, true
}

func less(a, b [4]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// Check finds the newest release. A final version is only offered other final
// versions; a release candidate, and a development build, are offered both.
func Check(ctx context.Context, current string, sys System) (Info, error) {
	out := Info{Current: current}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Source, nil)
	if err != nil {
		return out, domain.NewError(domain.CodeInternal, "Alamat pembaruan tidak bisa dibaca")
	}
	req.Header.Set("User-Agent", "DBNyawit")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return out, &domain.Error{Code: domain.CodeNetwork, Message: "GitHub tidak bisa dihubungi. Periksa koneksi internet kamu", Hint: "Rilis terbaru juga bisa dilihat di " + page}
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		return out, domain.NewError(domain.CodeNetwork, "GitHub lagi membatasi permintaan dari jaringan ini. Coba lagi sejam lagi")
	case res.StatusCode != http.StatusOK:
		return out, domain.NewError(domain.CodeNetwork, "Daftar rilis tidak bisa dibaca dari GitHub (HTTP %d)", res.StatusCode)
	}
	var all []release
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&all); err != nil {
		return out, domain.NewError(domain.CodeNetwork, "Jawaban GitHub tidak bisa dibaca")
	}
	mine, known := parse(current)
	var best release
	var top [4]int
	for _, r := range all {
		v, ok := parse(r.Tag)
		if !ok || r.Draft || (known && mine[3] == math.MaxInt && v[3] != math.MaxInt) {
			continue
		}
		if best.Tag == "" || less(top, v) {
			best, top = r, v
		}
	}
	if best.Tag == "" {
		out.Latest = current
		return out, nil
	}
	out.Latest = strings.TrimPrefix(best.Tag, "v")
	if known && !less(mine, top) {
		return out, nil
	}
	out.Newer, out.Notes, out.URL = true, strings.ReplaceAll(best.Notes, "\r\n", "\n"), page+"/tag/"+best.Tag
	want := out.wanted(sys)
	for _, a := range best.Assets {
		if want != "" && a.Name == want {
			out.File, out.URL = want, page+"/download/"+best.Tag+"/"+want
			if sys.OS == "linux" {
				out.Command = "sudo apt install ./" + want
			}
		}
	}
	return out, nil
}

// wanted names the package that replaces this copy. Portable copies get the
// release page, because their folder is the user's own choice.
func (i Info) wanted(sys System) string {
	switch {
	case sys.Arch != "amd64":
	case sys.OS == "linux" && strings.HasPrefix(sys.Executable, "/usr/"):
		return fmt.Sprintf("dbnyawit_%s_amd64.deb", i.Latest)
	case sys.OS == "windows" && installed.MatchString(sys.Executable):
		return fmt.Sprintf("dbnyawit-%s-windows-x64-installer.exe", i.Latest)
	}
	return ""
}
