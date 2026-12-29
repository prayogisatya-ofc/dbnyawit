//go:build e2e

package main

import (
	"os"
	"strings"

	"dbnyawit/internal/update"
)

// Browser tests cannot operate native dialogs, so the e2e build reads the
// answer from the file named by DBN_E2E_DIALOG. Never shipped.
func answer() (string, error) {
	b, err := os.ReadFile(os.Getenv("DBN_E2E_DIALOG"))
	return strings.TrimSpace(string(b)), err
}

func (h *host) OpenFile(_, _, _ string) (string, error)    { return answer() }
func (h *host) SaveFile(_, _, _, _ string) (string, error) { return answer() }

// The tests answer the update check, and read which page would have opened.
func init() {
	if u := os.Getenv("DBN_E2E_RELEASES"); u != "" {
		update.Source = u
	}
}

func (h *host) OpenURL(url string) {
	_ = os.WriteFile(os.Getenv("DBN_E2E_DIALOG")+".url", []byte(url), 0o600)
}
