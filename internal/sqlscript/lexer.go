// Package sqlscript tokenizes SQL per dialect, splits scripts into statements
// or batches, locates the statement under the cursor and classifies risk.
//
// It never rewrites SQL: every unit is an exact slice of the input.
package sqlscript

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"dbnyawit/internal/domain"
)

type tokenKind uint8

const (
	tWord        tokenKind = iota // bare word or number
	tString                       // 'x', and "x" for MySQL
	tIdent                        // `x`, [x], and "x" for T-SQL
	tComment                      //
	tExecComment                  // /*! … */ — MySQL executes the content
	tPunct                        // one symbol
	tBad                          // unterminated string, identifier or comment
)

type token struct {
	kind       tokenKind
	start, end int // byte offsets
	line       int // 1-based line of start
	firstOnLn  bool
	what       string // for tBad
}

type lexer struct {
	src       string
	d         domain.Dialect
	pos, line int
	lineClean bool // only whitespace so far on this line
}

func newLexer(src string, d domain.Dialect) *lexer {
	return &lexer{src: src, d: d, line: 1, lineClean: true}
}

func isWordRune(r rune) bool {
	return r == '_' || r == '$' || r == '@' || r == '#' || r >= 0x80 || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (l *lexer) advance(to int) {
	l.line += strings.Count(l.src[l.pos:to], "\n")
	l.pos = to
}

// next returns the next token; ok is false at the end of input.
func (l *lexer) next() (token, bool) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		if c == '\n' {
			l.line++
			l.lineClean = true
			l.pos++
		} else if c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v' {
			l.pos++
		} else if strings.HasPrefix(l.src[l.pos:], "\uFEFF") {
			l.pos += 3
		} else if strings.HasPrefix(l.src[l.pos:], "\u00a0") {
			l.pos += 2
		} else {
			break
		}
	}
	if l.pos >= len(l.src) {
		return token{}, false
	}
	t := token{start: l.pos, line: l.line, firstOnLn: l.lineClean}
	rest := l.src[l.pos:]
	my := l.d == domain.DialectMySQL
	c := rest[0]
	n := 0
	switch {
	case strings.HasPrefix(rest, "--") && (!my || len(rest) == 2 || rest[2] <= ' '), my && c == '#':
		t.kind = tComment
		if n = strings.IndexByte(rest, '\n'); n < 0 {
			n = len(rest)
		}
	case strings.HasPrefix(rest, "/*"):
		t.kind = tComment
		if my && (strings.HasPrefix(rest, "/*!") || strings.HasPrefix(rest, "/*M!")) {
			t.kind = tExecComment
		}
		n = commentEnd(rest, !my)
		if n < 0 {
			t.kind, t.what, n = tBad, "komentar", len(rest)
		}
	case c == '\'' || c == '"' || (my && c == '`') || (!my && c == '['):
		t.kind = tIdent
		if c == '\'' || (my && c == '"') {
			t.kind = tString
		}
		closer := c
		if c == '[' {
			closer = ']'
		}
		n = quoteEnd(rest, closer, my && c != '`')
		if n < 0 {
			t.what = "teks dalam tanda kutip"
			t.kind, n = tBad, len(rest)
		}
	default:
		r, sz := utf8.DecodeRuneInString(rest)
		n = sz
		if isWordRune(r) {
			for n < len(rest) {
				r, sz = utf8.DecodeRuneInString(rest[n:])
				if !isWordRune(r) || (my && r == '#') {
					break
				}
				n += sz
			}
		} else {
			t.kind = tPunct
		}
	}
	t.end = l.pos + n
	l.advance(t.end)
	l.lineClean = false
	return t, true
}

// commentEnd returns the length of the block comment at s[0]; T-SQL nests them.
func commentEnd(s string, nested bool) int {
	depth := 1
	for i := 2; i+1 < len(s); i++ {
		if s[i] == '*' && s[i+1] == '/' {
			if depth--; depth == 0 {
				return i + 2
			}
			i++
		} else if nested && s[i] == '/' && s[i+1] == '*' {
			depth++
			i++
		}
	}
	return -1
}

func quoteEnd(s string, closer byte, backslash bool) int {
	for i := 1; i < len(s); i++ {
		if backslash && s[i] == '\\' {
			i++
		} else if s[i] == closer {
			if i+1 < len(s) && s[i+1] == closer {
				i++
				continue
			}
			return i + 1
		}
	}
	return -1
}

func (t token) word(src string) string {
	if t.kind != tWord {
		return ""
	}
	return strings.ToUpper(src[t.start:t.end])
}

func (t token) is(src string, c byte) bool { return t.kind == tPunct && src[t.start] == c }

// significant returns all tokens except comments.
func significant(src string, d domain.Dialect) []token {
	l := newLexer(src, d)
	var out []token
	for {
		t, ok := l.next()
		if !ok {
			return out
		}
		if t.kind != tComment {
			out = append(out, t)
		}
	}
}
