//go:build !e2e

package main

import "github.com/wailsapp/wails/v2/pkg/runtime"

func filters(pattern, label string) []runtime.FileFilter {
	return []runtime.FileFilter{{DisplayName: label, Pattern: pattern}, {DisplayName: "Semua file", Pattern: "*"}}
}

func (h *host) OpenURL(url string) { runtime.BrowserOpenURL(*h.ctx.Load(), url) }

func (h *host) OpenFile(title, pattern, label string) (string, error) {
	return runtime.OpenFileDialog(*h.ctx.Load(), runtime.OpenDialogOptions{Title: title, Filters: filters(pattern, label)})
}

func (h *host) SaveFile(title, name, pattern, label string) (string, error) {
	return runtime.SaveFileDialog(*h.ctx.Load(), runtime.SaveDialogOptions{Title: title, DefaultFilename: name, Filters: filters(pattern, label), CanCreateDirectories: true})
}
