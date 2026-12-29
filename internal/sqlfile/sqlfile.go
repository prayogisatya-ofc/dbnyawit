// Package sqlfile reads and writes SQL files without losing their encoding
// or line endings.
package sqlfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"dbnyawit/internal/domain"
)

// MaxSize is the largest file the editor opens.
const MaxSize = 20 << 20

type File struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Text     string `json:"text"` // line breaks are always \n
	Encoding string `json:"encoding"`
	EOL      string `json:"eol"`      // lf or crlf
	MixedEOL bool   `json:"mixedEol"` // saving makes them uniform
	Version  string `json:"version"`  // content hash, detects outside changes
}

var encodings = map[string]encoding.Encoding{
	"utf-16le":     unicode.UTF16(unicode.LittleEndian, unicode.UseBOM),
	"utf-16be":     unicode.UTF16(unicode.BigEndian, unicode.UseBOM),
	"windows-1252": charmap.Windows1252,
	"iso-8859-1":   charmap.ISO8859_1,
}

func version(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func fileErr(err error, doing string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return domain.WrapError(domain.CodeConflict, err, "Filenya sudah tidak ada")
	case errors.Is(err, fs.ErrPermission):
		return domain.WrapError(domain.CodePermission, err, "Kamu tidak punya izin buat %s file ini", doing)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return domain.WrapError(domain.CodeInternal, err, "Gagal %s file: %v", doing, pe.Err)
	}
	return domain.WrapError(domain.CodeInternal, err, "Gagal %s file: %v", doing, err)
}

// Open detects UTF-8, UTF-8 with BOM and UTF-16 with BOM. Anything else needs
// enc, chosen by the user: guessing could corrupt the file on save.
func Open(path, enc string) (*File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fileErr(err, "membuka")
	}
	if !st.Mode().IsRegular() {
		return nil, domain.NewError(domain.CodeValidation, "Ini bukan file biasa")
	}
	if st.Size() > MaxSize {
		return nil, domain.NewError(domain.CodeFileTooLarge, "Ukuran file ini %s MiB. Editor cuma bisa membuka file sampai %d MiB.", strings.Replace(fmt.Sprintf("%.1f", float64(st.Size())/(1<<20)), ".", ",", 1), MaxSize>>20)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fileErr(err, "membuka")
	}
	f := &File{Path: path, Name: filepath.Base(path), Encoding: enc, Version: version(raw)}
	body := raw
	if enc == "" {
		switch {
		case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
			f.Encoding = "utf-8-bom"
		case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
			f.Encoding = "utf-16le"
		case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
			f.Encoding = "utf-16be"
		default:
			f.Encoding = "utf-8"
		}
	}
	var text string
	switch f.Encoding {
	case "utf-8", "utf-8-bom":
		body = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
			e := domain.NewError(domain.CodeUnsupported, "File ini bukan UTF-8 yang valid. Pilih encodingnya buat membuka.")
			e.Hint = "choose-encoding"
			return nil, e
		}
		text = string(body)
	default:
		e := encodings[f.Encoding]
		if e == nil {
			return nil, domain.NewError(domain.CodeValidation, "Encoding %q tidak dikenal", f.Encoding)
		}
		out, err := e.NewDecoder().Bytes(raw)
		if err != nil || (strings.HasPrefix(f.Encoding, "utf-16") && (len(raw)%2 != 0 || bytes.ContainsRune(out, utf8.RuneError))) {
			return nil, domain.NewError(domain.CodeUnsupported, "File ini bukan %s yang valid", f.Encoding)
		}
		text = string(out)
	}
	crlf, lf := strings.Count(text, "\r\n"), strings.Count(text, "\n")
	cr := strings.Count(text, "\r") - crlf
	f.EOL = "lf"
	if crlf > lf-crlf {
		f.EOL = "crlf"
	}
	f.MixedEOL = (crlf > 0 && crlf < lf) || cr > 0
	f.Text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return f, nil
}

// Reader streams a text file as UTF-8 and counts the raw bytes read. Invalid
// text is an error, never replaced.
type Reader struct {
	io.Reader
	f    *os.File
	n    atomic.Int64
	Size int64
	Mod  time.Time
	Enc  string
}

func (r *Reader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && err != io.EOF {
		e := domain.NewError(domain.CodeUnsupported, "File ini bukan %s yang valid", r.Enc)
		e.Hint = "Pilih encoding lain."
		return n, e
	}
	return n, err
}
func (r *Reader) Consumed() int64 { return r.n.Load() }
func (r *Reader) Close() error    { return r.f.Close() }

type counter struct {
	f io.Reader
	n *atomic.Int64
}

func (c counter) Read(p []byte) (int, error) {
	n, err := c.f.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// Stream opens a file of any size. enc is detected when empty.
func Stream(path, enc string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fileErr(err, "membuka")
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, domain.NewError(domain.CodeValidation, "Ini bukan file biasa")
	}
	r := &Reader{f: f, Size: st.Size(), Mod: st.ModTime(), Enc: enc}
	head := make([]byte, 3)
	n, _ := io.ReadFull(f, head)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, fileErr(err, "membaca")
	}
	head = head[:n]
	if enc == "" {
		switch {
		case bytes.HasPrefix(head, []byte{0xFF, 0xFE}):
			r.Enc = "utf-16le"
		case bytes.HasPrefix(head, []byte{0xFE, 0xFF}):
			r.Enc = "utf-16be"
		default:
			r.Enc = "utf-8"
		}
	}
	in := counter{f, &r.n}
	switch e := encodings[r.Enc]; {
	case r.Enc == "utf-8" || r.Enc == "utf-8-bom":
		if bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}) {
			_, _ = io.ReadFull(in, head)
		}
		r.Reader = transform.NewReader(in, encoding.UTF8Validator)
	case e != nil:
		r.Reader = e.NewDecoder().Reader(in)
	default:
		_ = f.Close()
		return nil, domain.NewError(domain.CodeValidation, "Encoding %q tidak dikenal", enc)
	}
	return r, nil
}

// Changed reports whether the file differs from version.
func Changed(path, ver string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return true, fileErr(err, "membaca")
	}
	return version(raw) != ver, nil
}

func encode(f File) ([]byte, error) {
	text := f.Text
	if f.EOL == "crlf" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	switch f.Encoding {
	case "", "utf-8":
		return []byte(text), nil
	case "utf-8-bom":
		return append([]byte{0xEF, 0xBB, 0xBF}, text...), nil
	}
	e := encodings[f.Encoding]
	if e == nil {
		return nil, domain.NewError(domain.CodeValidation, "Encoding %q tidak dikenal", f.Encoding)
	}
	b, err := e.NewEncoder().Bytes([]byte(text))
	if err != nil {
		return nil, domain.NewError(domain.CodeValidation, "Teksnya berisi karakter yang tidak ada di %s. Simpan sebagai UTF-8 saja.", f.Encoding)
	}
	return b, nil
}

// Save writes atomically. When f.Version is set and the file changed on disk
// since, it fails with CodeConflict unless overwrite is true.
func Save(f File, overwrite bool) (*File, error) {
	b, err := encode(f)
	if err != nil {
		return nil, err
	}
	if f.Version != "" && !overwrite {
		changed, err := Changed(f.Path, f.Version)
		if err != nil && domain.AsError(err).Code != domain.CodeConflict {
			return nil, err
		}
		if changed && err == nil {
			return nil, domain.NewError(domain.CodeConflict, "File ini diubah program lain sejak kamu buka")
		}
	}
	if err := WriteAtomic(f.Path, func(w *os.File) error { _, err := w.Write(b); return err }); err != nil {
		return nil, err
	}
	f.Name, f.Version, f.MixedEOL = filepath.Base(f.Path), version(b), false
	return &f, nil
}

// WriteAtomic writes a temporary file next to path and renames it, so a crash
// or a full disk never leaves a damaged file. Symbolic links are followed.
func WriteAtomic(path string, write func(*os.File) error) (err error) {
	if real, e := filepath.EvalSymlinks(path); e == nil {
		path = real
	}
	mode := fs.FileMode(0o644)
	if st, e := os.Stat(path); e == nil {
		mode = st.Mode().Perm()
	}
	t, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fileErr(err, "menulis")
	}
	defer func() {
		if err != nil {
			_ = t.Close()
			_ = os.Remove(t.Name())
		}
	}()
	if err = write(t); err != nil {
		var de *domain.Error
		if errors.As(err, &de) {
			return err
		}
		return fileErr(err, "menulis")
	}
	if err = t.Sync(); err != nil {
		return fileErr(err, "menulis")
	}
	if err = t.Close(); err != nil {
		return fileErr(err, "menulis")
	}
	if err = os.Chmod(t.Name(), mode); err != nil {
		return fileErr(err, "menulis")
	}
	if err = os.Rename(t.Name(), path); err != nil {
		return fileErr(err, "menulis")
	}
	return nil
}
