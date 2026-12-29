package sqlscript

import (
	"bytes"
	"io"
	"unicode/utf8"

	"dbnyawit/internal/domain"
)

// MaxUnit is the largest statement or batch read from a file.
const MaxUnit = 16 << 20

// Stream splits a script of any size with the same rules as Split while
// keeping only the current part in memory.
type Stream struct {
	r     io.Reader
	d     domain.Dialect
	buf   []byte
	at    position
	base  int
	eof   bool
	queue []Unit
	Max   int
}

func NewStream(r io.Reader, d domain.Dialect) *Stream {
	return &Stream{r: r, d: d, at: position{line: 1, clean: true, delim: ";"}, Max: MaxUnit}
}

// Next returns the next unit, or io.EOF. Offsets are positions in the text.
func (s *Stream) Next() (Unit, error) {
	for len(s.queue) == 0 {
		if s.eof && len(s.buf) == 0 {
			return Unit{}, io.EOF
		}
		if !s.eof {
			if err := s.fill(); err != nil {
				return Unit{}, err
			}
		}
		// Whole lines only, so that no token or directive is cut in two.
		n := len(s.buf)
		if !s.eof {
			if n = bytes.LastIndexByte(s.buf, '\n') + 1; n == 0 {
				if len(s.buf) > s.Max {
					return Unit{}, s.tooLarge()
				}
				continue
			}
		}
		b, err := split(string(s.buf[:n]), s.d, s.at, s.eof)
		if err != nil {
			return Unit{}, err
		}
		for _, u := range b.units {
			if len(u.Text) > s.Max {
				return Unit{}, scriptErr(u.Line, "", "Perintah di baris %d lebih besar dari %d MiB", u.Line, s.Max>>20)
			}
			u.Start, u.End = u.Start+s.base, u.End+s.base
			s.queue = append(s.queue, u)
		}
		if s.eof {
			s.buf = nil
			continue
		}
		s.buf = append(s.buf[:0], s.buf[b.consumed:]...)
		s.base += b.consumed
		s.at = b.at
		if len(b.units) == 0 && len(s.buf) > s.Max {
			return Unit{}, s.tooLarge()
		}
	}
	u := s.queue[0]
	s.queue = s.queue[1:]
	return u, nil
}

func (s *Stream) tooLarge() error {
	return scriptErr(s.at.line, "Tanda kutip atau komentar yang tidak ditutup juga bisa kelihatan seperti ini.",
		"Perintah yang mulai di sekitar baris %d lebih besar dari %d MiB", s.at.line, s.Max>>20)
}

// fill at least doubles the buffer, so that a long unit is not scanned too often.
func (s *Stream) fill() error {
	want := max(256<<10, len(s.buf))
	start := len(s.buf)
	s.buf = append(s.buf, make([]byte, want)...)
	n, err := io.ReadFull(s.r, s.buf[start:])
	s.buf = s.buf[:start+n]
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		s.eof = true
		return nil
	}
	return err
}

// Head returns up to n bytes for a preview, cut at a character boundary.
func Head(r io.Reader, n int) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(n)))
	for len(b) > 0 && !utf8.Valid(b[max(0, len(b)-4):]) && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b), err
}
