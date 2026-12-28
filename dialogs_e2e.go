//go:build e2e

package main

import (
	"os"
	"strings"
)

// Browser tests cannot operate native dialogs, so the e2e build reads the
// answer from the file named by DBN_E2E_DIALOG. Never shipped.
func answer() (string, error) {
	b, err := os.ReadFile(os.Getenv("DBN_E2E_DIALOG"))
	return strings.TrimSpace(string(b)), err
}

func (h *host) OpenFile(_, _, _ string) (string, error)    { return answer() }
func (h *host) SaveFile(_, _, _, _ string) (string, error) { return answer() }
