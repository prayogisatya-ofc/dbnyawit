package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dbnyawit/internal/domain"
)

const list = `[
 {"tag_name":"v9.0.0","draft":true,"body":"draft"},
 {"tag_name":"nightly","body":"not a version"},
 {"tag_name":"v1.0.0-rc.9","prerelease":true},
 {"tag_name":"v1.0.0-rc.10","prerelease":true,"body":"New\r\nthings","assets":[{"name":"dbnyawit_1.0.0-rc.10_amd64.deb","browser_download_url":"https://evil.example/x"},{"name":"dbnyawit-1.0.0-rc.10-windows-x64-installer.exe"}]},
 {"tag_name":"v0.9.0","body":"old final"}]`

func serve(t *testing.T, status int, body string) *http.Header {
	t.Helper()
	var got http.Header
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	old := Source
	Source = s.URL
	t.Cleanup(func() { Source = old; s.Close() })
	return &got
}

func TestCheckPicksTheNewestRelease(t *testing.T) {
	sent := serve(t, 200, list)
	deb := System{"linux", "amd64", "/usr/bin/dbnyawit"}
	for _, x := range []struct {
		current string
		sys     System
		newer   bool
		latest  string
		url     string
	}{
		{"1.0.0-rc.5", deb, true, "1.0.0-rc.10", page + "/download/v1.0.0-rc.10/dbnyawit_1.0.0-rc.10_amd64.deb"}, // 10 is above 9
		{"1.0.0-rc.5", System{"linux", "amd64", "/home/me/dbnyawit"}, true, "1.0.0-rc.10", page + "/tag/v1.0.0-rc.10"},
		{"1.0.0-rc.5", System{"linux", "arm64", "/usr/bin/dbnyawit"}, true, "1.0.0-rc.10", page + "/tag/v1.0.0-rc.10"},
		{"1.0.0-rc.5", System{"windows", "amd64", `C:\Program Files\DBNyawit\dbnyawit.exe`}, true, "1.0.0-rc.10", page + "/download/v1.0.0-rc.10/dbnyawit-1.0.0-rc.10-windows-x64-installer.exe"},
		{"1.0.0-rc.5", System{"windows", "amd64", `C:\Users\me\AppData\Local\Programs\DBNyawit\dbnyawit.exe`}, true, "1.0.0-rc.10", page + "/download/v1.0.0-rc.10/dbnyawit-1.0.0-rc.10-windows-x64-installer.exe"},
		{"1.0.0-rc.5", System{"windows", "amd64", `D:\tools\dbnyawit.exe`}, true, "1.0.0-rc.10", page + "/tag/v1.0.0-rc.10"},
		{"1.0.0-rc.10", deb, false, "1.0.0-rc.10", ""},
		{"1.0.0", deb, false, "0.9.0", ""},                  // a final version is above its candidates
		{"0.8.0", deb, true, "0.9.0", page + "/tag/v0.9.0"}, // and is not offered candidates
		{"0.1.0-dev", deb, true, "1.0.0-rc.10", page + "/download/v1.0.0-rc.10/dbnyawit_1.0.0-rc.10_amd64.deb"},
	} {
		i, err := Check(context.Background(), x.current, x.sys)
		if err != nil || i.Newer != x.newer || i.Latest != x.latest || i.URL != x.url {
			t.Errorf("%s on %+v: %+v %v", x.current, x.sys, i, err)
		}
		if (i.Command != "") != strings.HasSuffix(i.URL, ".deb") {
			t.Errorf("command %q for %s", i.Command, i.URL)
		}
		if i.Newer && i.Latest == "1.0.0-rc.10" && i.Notes != "New\nthings" {
			t.Errorf("notes %q", i.Notes)
		}
	}
	// Nothing about this computer or its version is sent.
	if (*sent).Get("User-Agent") != "DBNyawit" || len(*sent) != 3 {
		t.Errorf("sent %v", *sent)
	}
}

func TestCheckWithoutAnAnswer(t *testing.T) {
	check := func(status int, body, want string) {
		t.Helper()
		serve(t, status, body)
		if _, err := Check(context.Background(), "1.0.0", System{}); err == nil || domain.AsError(err).Code != domain.CodeNetwork || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
	check(404, "{}", "404")
	check(403, "{}", "membatasi")
	check(200, "<html>", "tidak bisa dibaca")
	serve(t, 200, "[]")
	if i, err := Check(context.Background(), "1.0.0", System{}); err != nil || i.Newer {
		t.Errorf("no releases: %+v %v", i, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(ctx, "1.0.0", System{}); err == nil || domain.AsError(err).Code != domain.CodeNetwork {
		t.Errorf("%v", err)
	}
}

// People who tried a candidate must hear about the final version.
func TestCandidateIsOfferedTheFinalVersion(t *testing.T) {
	serve(t, 200, `[{"tag_name":"v1.0.0-rc.5","prerelease":true},{"tag_name":"v1.0.0","assets":[{"name":"dbnyawit_1.0.0_amd64.deb"}]},{"tag_name":"v1.1.0-rc.1","prerelease":true}]`)
	sys := System{"linux", "amd64", "/usr/bin/dbnyawit"}
	if i, err := Check(context.Background(), "1.0.0", sys); err != nil || i.Newer {
		t.Errorf("the final version was offered a candidate: %+v %v", i, err)
	}
	serve(t, 200, `[{"tag_name":"v1.0.0-rc.5","prerelease":true},{"tag_name":"v1.0.0","assets":[{"name":"dbnyawit_1.0.0_amd64.deb"}]}]`)
	i, err := Check(context.Background(), "1.0.0-rc.5", sys)
	if err != nil || !i.Newer || i.Latest != "1.0.0" || i.URL != page+"/download/v1.0.0/dbnyawit_1.0.0_amd64.deb" {
		t.Errorf("%+v %v", i, err)
	}
}
