package sqlscript

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"dbnyawit/internal/domain"
)

// Unit is what is sent to the server in one round trip: a statement for
// MySQL/MariaDB, a GO-delimited batch for SQL Server.
type Unit struct {
	Text       string
	Start, End int // byte range in the source
	Line       int // 1-based line where Text starts
	Repeat     int // GO count, 1 when absent
}

// MaxRepeat bounds "GO n".
const MaxRepeat = 1000

func scriptErr(line int, hint, f string, a ...any) error {
	e := domain.NewError(domain.CodeValidation, f, a...)
	e.Line, e.Hint = line, hint
	return e
}

// Split splits a script. It fails, instead of guessing, when a boundary is
// ambiguous: nothing from an ambiguous script may be executed.
func Split(src string, d domain.Dialect) ([]Unit, error) {
	b, err := split(src, d, position{line: 1, clean: true, delim: ";"}, true)
	if err != nil {
		return nil, err
	}
	return b.units, nil
}

// position is where splitting resumes in a longer text.
type position struct {
	line  int
	clean bool // only whitespace so far on this line
	delim string
}

// split stops before the first incomplete unit unless final is set.
func split(src string, d domain.Dialect, at position, final bool) (*builder, error) {
	l := newLexer(src, d)
	l.line, l.lineClean = at.line, at.clean
	b := &builder{src: src, final: final, at: at}
	if d == domain.DialectTSQL {
		return b, splitTSQL(l, b)
	}
	return b, splitMySQL(l, b)
}

type builder struct {
	final      bool
	consumed   int // everything before this offset is dealt with
	at         position
	src        string
	units      []Unit
	start, end int
	line       int
	any        bool
}

func (b *builder) add(t token) {
	if !b.any {
		b.any, b.start, b.line = true, t.start, t.line
	}
	b.end = t.end
}

func (b *builder) flush(repeat int) {
	if b.any {
		b.units = append(b.units, Unit{Text: b.src[b.start:b.end], Start: b.start, End: b.end, Line: b.line, Repeat: repeat})
	}
	b.any = false
}

// mark records that the text up to the lexer's position is complete.
func (b *builder) mark(l *lexer, delim string) {
	b.consumed, b.at = l.pos, position{l.line, l.lineClean, delim}
}

// lineEnd returns the offset of the newline (or end of input) at or after pos.
func lineEnd(src string, pos int) int {
	if i := strings.IndexByte(src[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(src)
}

func badToken(t token) error {
	return scriptErr(t.line, "Tutup dulu tanda kutip atau komentarnya, lalu jalankan lagi. Tidak ada yang dijalankan.",
		"Ada %s yang belum ditutup, mulai di baris %d", t.what, t.line)
}

func splitTSQL(l *lexer, b *builder) error {
	src := l.src
	for {
		t, ok := l.next()
		if !ok {
			break
		}
		if t.kind == tBad {
			if !b.final {
				return nil
			}
			return badToken(t)
		}
		if t.kind == tComment {
			continue
		}
		if t.firstOnLn && t.word(src) == "GO" {
			end := lineEnd(src, t.end)
			rest := strings.TrimSpace(src[t.end:end])
			if i := strings.Index(rest, "--"); i >= 0 {
				rest = strings.TrimSpace(rest[:i])
			}
			// sqlcmd does not accept "GO;", and "GO" may be an alias in an expression.
			count := 1
			if rest != "" {
				n, err := strconv.Atoi(rest)
				if err != nil {
					return scriptErr(t.line, "Tulis GO sendirian di barisnya, boleh diikuti angka.",
						"GO di baris %d tidak jelas", t.line)
				}
				if n < 1 || n > MaxRepeat {
					return scriptErr(t.line, "", "Angka GO di baris %d harus antara 1 dan %d", t.line, MaxRepeat)
				}
				count = n
			}
			b.flush(count)
			l.advance(end)
			b.mark(l, "")
			continue
		}
		b.add(t)
	}
	if b.final {
		b.flush(1)
	}
	return nil
}

func splitMySQL(l *lexer, b *builder) error {
	src, delim := l.src, b.at.delim
	var words []string // leading words of the current statement
	inBody := false
	reset := func() { words, inBody = nil, false }
	for {
		// A custom delimiter wins over tokenization, but only outside quotes and comments.
		save := *l
		t, ok := l.next()
		if !ok {
			break
		}
		if t.kind != tComment && t.kind != tExecComment && t.kind != tString && t.kind != tIdent {
			if delim != ";" {
				if i := strings.Index(src[t.start:t.end], delim); i > 0 {
					// "END$$": the delimiter is glued to a word.
					t.end = t.start + i
					t.kind = tWord
					*l = save
					l.advance(t.end)
					l.lineClean = false
				} else if strings.HasPrefix(src[t.start:], delim) {
					b.flush(1)
					reset()
					l.pos = t.start
					l.line = t.line
					l.advance(t.start + len(delim))
					l.lineClean = false
					b.mark(l, delim)
					continue
				}
			} else if t.is(src, ';') {
				if inBody {
					return scriptErr(b.line, "Bungkus rutinnya dengan DELIMITER, misalnya: DELIMITER $$ … END$$ DELIMITER ;",
						"Rutin yang mulai di baris %d berisi ';' di dalamnya, jadi ujungnya tidak jelas", b.line)
				}
				b.flush(1)
				reset()
				b.mark(l, delim)
				continue
			}
		}
		if t.kind == tBad {
			if !b.final {
				return nil
			}
			return badToken(t)
		}
		if t.kind == tComment {
			continue
		}
		if !b.any && t.firstOnLn && t.word(src) == "DELIMITER" {
			end := lineEnd(src, t.end)
			f := strings.Fields(src[t.end:end])
			if len(f) == 0 || strings.ContainsAny(f[0], "\\'\"`") {
				return scriptErr(t.line, "", "DELIMITER di baris %d butuh pemisah, misalnya $$", t.line)
			}
			delim = f[0]
			l.advance(end)
			b.mark(l, delim)
			continue
		}
		b.add(t)
		if w := t.word(src); w != "" {
			if len(words) < 12 {
				words = append(words, w)
			}
			if w == "BEGIN" && isRoutine(words) {
				inBody = true
			}
		}
	}
	if b.final {
		b.flush(1)
	}
	return nil
}

// isRoutine reports CREATE … PROCEDURE/FUNCTION/TRIGGER/EVENT.
func isRoutine(words []string) bool {
	if len(words) == 0 || (words[0] != "CREATE" && words[0] != "ALTER") {
		return false
	}
	for _, w := range words[1:] {
		switch w {
		case "PROC", "PROCEDURE", "FUNCTION", "TRIGGER", "EVENT", "PACKAGE":
			return true
		case "TABLE", "VIEW", "INDEX", "DATABASE", "SCHEMA":
			return false
		}
	}
	return false
}

// Locate returns the statement at a cursor offset. For SQL Server a batch is
// narrowed to one semicolon-terminated statement only when that is unambiguous.
func Locate(src string, d domain.Dialect, cursor int) (Unit, error) {
	units, err := Split(src, d)
	if err != nil {
		return Unit{}, err
	}
	u, ok := pick(src, units, cursor)
	if !ok {
		return Unit{}, domain.NewError(domain.CodeValidation, "Tidak ada perintah di posisi kursor")
	}
	if d == domain.DialectTSQL {
		return locateInBatch(src, u, cursor)
	}
	return u, nil
}

// pick chooses the unit containing the cursor, or the one that ends on the
// cursor's line before it, or the next one.
func pick(src string, units []Unit, cursor int) (Unit, bool) {
	for i, u := range units {
		if cursor < u.Start {
			if i > 0 && !strings.Contains(src[units[i-1].End:cursor], "\n") {
				return units[i-1], true
			}
			return u, true
		}
		if cursor <= u.End {
			return u, true
		}
	}
	if n := len(units); n > 0 {
		return units[n-1], true
	}
	return Unit{}, false
}

var tsqlStarters = set("SELECT", "INSERT", "UPDATE", "DELETE", "MERGE", "EXEC", "EXECUTE", "CREATE", "ALTER", "DROP",
	"TRUNCATE", "DECLARE", "SET", "IF", "WHILE", "PRINT", "USE", "WITH", "BEGIN", "COMMIT", "ROLLBACK", "GRANT", "REVOKE",
	"DENY", "BACKUP", "RESTORE", "DBCC", "RAISERROR", "THROW", "WAITFOR", "OPEN", "CLOSE", "FETCH", "DEALLOCATE", "RETURN", "KILL")

func set(w ...string) map[string]bool {
	m := make(map[string]bool, len(w))
	for _, s := range w {
		m[s] = true
	}
	return m
}

func locateInBatch(src string, batch Unit, cursor int) (Unit, error) {
	toks := significant(batch.Text, domain.DialectTSQL)
	ambiguous := func(line int) error {
		return scriptErr(line, "Pilih teks yang mau dijalankan, atau akhiri tiap perintah dengan titik koma.",
			"Awal dan akhir perintah di kursor tidak jelas")
	}
	first := ""
	if len(toks) > 0 {
		first = toks[0].word(batch.Text)
	}
	b := &builder{src: batch.Text}
	paren, block := 0, 0
	multi := map[int]bool{} // unit index → holds several statements
	var prev []string       // words of the current statement
	hasBlock := false
	for i, t := range toks {
		if t.is(batch.Text, ';') && paren == 0 && block == 0 {
			b.flush(1)
			prev = nil
			continue
		}
		if t.is(batch.Text, '(') {
			paren++
		} else if t.is(batch.Text, ')') && paren > 0 {
			paren--
		}
		w := t.word(batch.Text)
		if paren == 0 && w != "" {
			switch w {
			case "BEGIN":
				next := ""
				if i+1 < len(toks) {
					next = toks[i+1].word(batch.Text)
				}
				if next != "TRAN" && next != "TRANSACTION" && next != "DISTRIBUTED" {
					block++
					hasBlock = true
				}
			case "CASE":
				block++
			case "END":
				if block > 0 {
					block--
				}
			}
			if block == 0 && tsqlStarters[w] && len(prev) > 0 && !continues(prev, w) {
				multi[len(b.units)] = true
			}
			prev = append(prev, w)
		}
		b.add(t)
	}
	b.flush(1)
	// Module bodies and control-flow blocks run as a whole batch.
	if first == "CREATE" || first == "ALTER" {
		for _, t := range toks[1:min(len(toks), 6)] {
			switch t.word(batch.Text) {
			case "PROC", "PROCEDURE", "FUNCTION", "TRIGGER":
				return batch, nil
			}
		}
	}
	if len(b.units) == 1 && !multi[0] {
		return batch, nil
	}
	if hasBlock {
		return Unit{}, ambiguous(batch.Line)
	}
	u, ok := pick(batch.Text, b.units, cursor-batch.Start)
	if !ok {
		return Unit{}, ambiguous(batch.Line)
	}
	for i, x := range b.units {
		if x.Start == u.Start && multi[i] {
			return Unit{}, ambiguous(batch.Line + u.Line - 1)
		}
	}
	u.Start += batch.Start
	u.End += batch.Start
	u.Line += batch.Line - 1
	return u, nil
}

// continues reports whether keyword w can belong to the statement that
// already has the words prev.
func continues(prev []string, w string) bool {
	last, head := prev[len(prev)-1], prev[0]
	switch w {
	case "SELECT":
		return head == "INSERT" || head == "WITH" || last == "UNION" || last == "ALL" || last == "EXCEPT" || last == "INTERSECT" ||
			last == "AS" || last == "FOR"
	case "SET":
		return head == "UPDATE" || head == "MERGE" || head == "ALTER" || (head == "WITH" && contains(prev, "UPDATE"))
	case "INSERT", "UPDATE", "DELETE":
		return (head == "WITH" && !contains(prev, "SELECT")) || last == "THEN" || last == "FOR" || last == "ON" ||
			head == "GRANT" || head == "DENY" || head == "REVOKE"
	case "MERGE":
		return head == "WITH" || last == "INNER" || last == "LEFT" || last == "OPTION"
	case "FETCH":
		return last == "ROWS" || last == "ROW" // OFFSET n ROWS FETCH NEXT m ROWS ONLY
	case "WITH":
		return true // table hints and options
	case "EXEC", "EXECUTE":
		return head == "INSERT" || head == "GRANT"
	case "DROP", "ALTER":
		return head == "ALTER"
	}
	return head == "IF" || head == "WHILE"
}

func contains(s []string, w string) bool {
	for _, x := range s {
		if x == w {
			return true
		}
	}
	return false
}

// UTF16ToByte converts a JavaScript string offset to a byte offset.
func UTF16ToByte(s string, off int) int {
	n := 0
	for i, r := range s {
		if n >= off {
			return i
		}
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return len(s)
}

// ByteToUTF16 converts a byte offset to a JavaScript string offset.
func ByteToUTF16(s string, off int) int {
	n := 0
	for i := 0; i < off && i < len(s); {
		r, sz := utf8.DecodeRuneInString(s[i:])
		i += sz
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

func (u Unit) String() string { return fmt.Sprintf("baris %d: %s", u.Line, u.Text) }
