package transfer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"

	"dbnyawit/internal/domain"
	"dbnyawit/internal/sqlfile"
)

// Source describes how to read a data file.
type Source struct {
	Format    string `json:"format"` // csv, json, xlsx; from the file name when empty
	Delimiter string `json:"delimiter"`
	Encoding  string `json:"encoding"`
	Header    bool   `json:"header"`
	Null      string `json:"null"`    // unquoted text that means NULL
	Unguard   bool   `json:"unguard"` // remove the ' that protects formula-like text
	Sheet     string `json:"sheet"`
}

func (s Source) format(path string) string {
	if s.Format != "" {
		return s.Format
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json", ".ndjson", ".jsonl":
		return "json"
	case ".xlsx":
		return "xlsx"
	}
	return "csv"
}

// rowError concerns one row; reading can go on after it.
type rowError struct{ text string }

func (e rowError) Error() string { return e.text }

// records yields rows with the same number of cells as columns, their
// position in the file, and io.EOF at the end.
type records interface {
	Columns() []string
	Next() ([]domain.Cell, int, error)
	Consumed() int64
	Size() int64
	Close()
}

func openSource(path string, s Source) (records, []string, error) {
	switch s.format(path) {
	case "csv":
		r, err := openCSV(path, s)
		return r, nil, err
	case "json":
		r, err := openJSON(path, s)
		return r, nil, err
	case "xlsx":
		b, err := openWorkbook(path)
		if err != nil {
			return nil, nil, err
		}
		if s.Sheet == "" {
			s.Sheet = b.Sheets[0]
		}
		sh, err := b.sheet(s.Sheet)
		if err != nil {
			_ = b.z.Close()
			return nil, nil, err
		}
		x := &xlsxRecords{sheetReader: sh, null: s.Null}
		if err := x.head(s.Header); err != nil {
			x.Close()
			return nil, nil, err
		}
		return x, b.Sheets, nil
	}
	return nil, nil, domain.NewError(domain.CodeValidation, "Format %q tidak dikenal", s.Format)
}

func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "Kolom " + itoa(i+1)
	}
	return out
}

func texts(cells []domain.Cell) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		if out[i] = strings.TrimSpace(c.Text); out[i] == "" {
			out[i] = "Kolom " + itoa(i+1)
		}
	}
	return unique(out)
}

// ---- CSV ----

const maxField = 64 << 20

type csvRecords struct {
	f       *sqlfile.Reader
	r       *bufio.Reader
	s       Source
	sep     byte
	line    int
	cols    []string
	pending []domain.Cell
	pline   int
}

func openCSV(path string, s Source) (*csvRecords, error) {
	f, err := sqlfile.Stream(path, s.Encoding)
	if err != nil {
		return nil, err
	}
	c := &csvRecords{f: f, r: bufio.NewReaderSize(f, 256<<10), s: s, line: 1, sep: ','}
	switch s.Delimiter {
	case "", ",":
	case "tab", "\t":
		c.sep = '\t'
	case ";", "|":
		c.sep = s.Delimiter[0]
	default:
		f.Close()
		return nil, domain.NewError(domain.CodeValidation, "Pemisah ini tidak didukung")
	}
	first, line, err := c.record()
	if err == io.EOF {
		err = domain.NewError(domain.CodeValidation, "Filenya kosong")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	if s.Header {
		c.cols = texts(first)
	} else {
		c.cols, c.pending, c.pline = numbered(len(first)), first, line
	}
	return c, nil
}

func (c *csvRecords) Columns() []string { return c.cols }
func (c *csvRecords) Consumed() int64   { return c.f.Consumed() }
func (c *csvRecords) Size() int64       { return c.f.Size }
func (c *csvRecords) Close()            { _ = c.f.Close() }

// record reads one record. Unlike encoding/csv it tells "" from an empty
// field, because one is an empty string and the other can be NULL.
func (c *csvRecords) record() ([]domain.Cell, int, error) {
	var out []domain.Cell
	var b []byte
	quoted, inside, start, any := false, false, c.line, false
	end := func() {
		v := domain.Cell{Text: string(b)}
		if !quoted && v.Text == c.s.Null {
			v = domain.Cell{Null: true}
		} else if c.s.Unguard && len(v.Text) > 1 && v.Text[0] == '\'' && strings.IndexByte("=+-@\t\r", v.Text[1]) >= 0 {
			v.Text = v.Text[1:]
		}
		out, b, quoted = append(out, v), b[:0], false
	}
	for {
		x, err := c.r.ReadByte()
		if err == io.EOF {
			if inside {
				return nil, start, domain.NewError(domain.CodeValidation, "Nilai dalam tanda kutip yang mulai di baris %d tidak pernah ditutup", start)
			}
			if !any {
				return nil, start, io.EOF
			}
			end()
			return out, start, nil
		}
		if err != nil {
			return nil, start, err
		}
		if x == '\n' {
			c.line++
		}
		switch {
		case inside && x == '"':
			if p, _ := c.r.Peek(1); len(p) == 1 && p[0] == '"' {
				_, _ = c.r.ReadByte()
				b = append(b, '"')
			} else {
				inside = false
			}
		case inside:
			b = append(b, x)
		case x == '"' && len(b) == 0 && !quoted:
			inside, quoted = true, true
		case x == c.sep:
			end()
		case x == '\r':
			if p, _ := c.r.Peek(1); len(p) == 1 && p[0] == '\n' {
				continue
			}
			fallthrough
		case x == '\n':
			if x == '\r' {
				c.line++
			}
			if !any { // an empty line is not a record
				start = c.line
				continue
			}
			end()
			return out, start, nil
		default:
			b = append(b, x)
		}
		any = true
		if len(b) > maxField {
			return nil, start, domain.NewError(domain.CodeUnsupported, "Nilai di baris %d lebih besar dari %d MiB. Cek pemisah dan tanda kutipnya.", start, maxField>>20)
		}
	}
}

func (c *csvRecords) Next() ([]domain.Cell, int, error) {
	r, line := c.pending, c.pline
	if c.pending = nil; r == nil {
		var err error
		if r, line, err = c.record(); err != nil {
			return nil, line, err
		}
	}
	if len(r) != len(c.cols) {
		return nil, line, rowError{itoa(len(r)) + " nilai, harusnya " + itoa(len(c.cols))}
	}
	return r, line, nil
}

// ---- JSON ----

// jsonRecords reads an array of objects, or objects one after another.
type jsonRecords struct {
	f     *sqlfile.Reader
	d     *json.Decoder
	array bool
	cols  []string
	index map[string]int
	n     int
}

type field struct {
	key string
	raw json.RawMessage
}

func startJSON(path, enc string) (*jsonRecords, error) {
	f, err := sqlfile.Stream(path, enc)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(f, 256<<10)
	j := &jsonRecords{f: f, d: json.NewDecoder(br)}
	for {
		p, err := br.Peek(1)
		if err != nil {
			f.Close()
			if err == io.EOF {
				err = domain.NewError(domain.CodeValidation, "Filenya kosong")
			}
			return nil, err
		}
		if p[0] > ' ' {
			if j.array = p[0] == '['; j.array {
				_, _ = j.d.Token()
			}
			return j, nil
		}
		_, _ = br.ReadByte()
	}
}

func (j *jsonRecords) bad(err error) error {
	if e := domain.AsError(err); e.Code == domain.CodeUnsupported {
		return e
	}
	return domain.WrapError(domain.CodeValidation, err, "JSON tidak valid setelah objek %d: isinya harus daftar objek", j.n)
}

// object keeps the order of the keys.
func (j *jsonRecords) object() ([]field, error) {
	if !j.d.More() {
		if j.array {
			if _, err := j.d.Token(); err != nil {
				return nil, j.bad(err)
			}
		}
		if _, err := j.d.Token(); err != io.EOF {
			return nil, j.bad(err)
		}
		return nil, io.EOF
	}
	t, err := j.d.Token()
	if err != nil || t != json.Delim('{') {
		return nil, j.bad(err)
	}
	out := []field{}
	for j.d.More() {
		k, err := j.d.Token()
		if err != nil {
			return nil, j.bad(err)
		}
		v := field{key: k.(string)}
		if err := j.d.Decode(&v.raw); err != nil {
			return nil, j.bad(err)
		}
		out = append(out, v)
	}
	if _, err := j.d.Token(); err != nil {
		return nil, j.bad(err)
	}
	j.n++
	return out, nil
}

func openJSON(path string, s Source) (*jsonRecords, error) {
	// Objects can differ, so all keys are collected first.
	scan, err := startJSON(path, s.Encoding)
	if err != nil {
		return nil, err
	}
	defer scan.Close()
	index := map[string]int{}
	var cols []string
	for {
		o, err := scan.object()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, f := range o {
			if _, ok := index[f.key]; !ok {
				if len(cols) == 4096 {
					return nil, domain.NewError(domain.CodeUnsupported, "Objeknya punya lebih dari 4096 nama kunci yang berbeda")
				}
				index[f.key] = len(cols)
				cols = append(cols, f.key)
			}
		}
	}
	j, err := startJSON(path, s.Encoding)
	if err != nil {
		return nil, err
	}
	j.cols, j.index = cols, index
	return j, nil
}

func (j *jsonRecords) Columns() []string { return j.cols }
func (j *jsonRecords) Consumed() int64   { return j.f.Consumed() }
func (j *jsonRecords) Size() int64       { return j.f.Size }
func (j *jsonRecords) Close()            { _ = j.f.Close() }

func (j *jsonRecords) Next() ([]domain.Cell, int, error) {
	o, err := j.object()
	if err != nil {
		return nil, j.n, err
	}
	out := make([]domain.Cell, len(j.cols))
	for i := range out {
		out[i].Null = true
	}
	for _, f := range o {
		i, ok := j.index[f.key]
		if !ok {
			return nil, j.n, domain.NewError(domain.CodeConflict, "File berubah waktu lagi dibaca")
		}
		c := domain.Cell{}
		switch f.raw[0] {
		case 'n':
			c.Null = true
		case 't':
			c.Text = "1"
		case 'f':
			c.Text = "0"
		case '"':
			_ = json.Unmarshal(f.raw, &c.Text)
		case '{', '[':
			var b bytes.Buffer
			_ = json.Compact(&b, f.raw)
			c.Text = b.String()
		default:
			c.Text = string(f.raw)
		}
		out[i] = c
	}
	return out, j.n, nil
}

// ---- Excel ----

type xlsxRecords struct {
	*sheetReader
	cols    []string
	null    string
	pending []domain.Cell
	pline   int
}

func (x *xlsxRecords) row() ([]domain.Cell, int, error) {
	for {
		r, line, err := x.next()
		if err != nil {
			return nil, line, err
		}
		for i := range r {
			if x.null != "" && r[i].Text == x.null {
				r[i] = domain.Cell{Null: true}
			}
		}
		for _, c := range r {
			if !c.Null { // rows that only carry formatting are skipped
				return r, line, nil
			}
		}
	}
}

func (x *xlsxRecords) head(header bool) error {
	r, line, err := x.row()
	if err == io.EOF {
		return domain.NewError(domain.CodeValidation, "Sheetnya kosong")
	}
	if err != nil {
		return err
	}
	if header {
		x.cols = texts(r)
	} else {
		x.cols, x.pending, x.pline = numbered(len(r)), r, line
	}
	return nil
}

func (x *xlsxRecords) Columns() []string { return x.cols }
func (x *xlsxRecords) Consumed() int64   { return 0 }
func (x *xlsxRecords) Size() int64       { return 0 }
func (x *xlsxRecords) Close()            { _ = x.r.Close(); _ = x.b.z.Close() }

func (x *xlsxRecords) Next() ([]domain.Cell, int, error) {
	r, line := x.pending, x.pline
	if x.pending = nil; r == nil {
		var err error
		if r, line, err = x.row(); err != nil {
			return nil, line, err
		}
	}
	for i := len(x.cols); i < len(r); i++ {
		if !r[i].Null {
			return nil, line, rowError{"ada nilai di kolom " + column(i) + ", yang tidak punya judul"}
		}
	}
	for len(r) < len(x.cols) {
		r = append(r, domain.Cell{Null: true})
	}
	return r[:len(x.cols)], line, nil
}
