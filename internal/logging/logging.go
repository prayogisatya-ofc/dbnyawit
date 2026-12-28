// Package logging writes a small local log. Callers log events, codes and
// ids, never SQL text, parameters or row data; Redact is a second line of
// defence for error texts.
package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
)

const maxSize = 2 << 20

var patterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|passphrase)(\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s;,&]+)`),
	regexp.MustCompile(`(?i)(identified\s+by\s+)('[^']*'|"[^"]*")()`),
	regexp.MustCompile(`(://[^:/@\s]+:)([^@\s]+)(@)`),
}

// Redact masks things that look like credentials.
func Redact(s string) string {
	s = patterns[0].ReplaceAllString(s, "$1$2•••")
	s = patterns[1].ReplaceAllString(s, "$1•••")
	return patterns[2].ReplaceAllString(s, "$1•••$3")
}

// New logs to dir/dbnyawit.log and keeps one older file.
func New(dir string) (*slog.Logger, io.Closer) {
	path := filepath.Join(dir, "dbnyawit.log")
	if st, err := os.Stat(path); err == nil && st.Size() > maxSize {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return slog.New(slog.DiscardHandler), io.NopCloser(nil)
	}
	return slog.New(slog.NewJSONHandler(f, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Value.Kind() == slog.KindString {
			a.Value = slog.StringValue(Redact(a.Value.String()))
		}
		return a
	}})), f
}
