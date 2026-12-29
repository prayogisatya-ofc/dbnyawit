package transfer

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"dbnyawit/internal/domain"
)

const (
	xlsxRows  = 1048576
	xlsxCols  = 16384
	xlsxChars = 32767
	xmlHead   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	nsMain    = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRel     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

// xlsxWriter streams a workbook. Text cells are inline strings, which a
// spreadsheet never runs as a formula. More rows than one sheet holds go to
// further sheets.
type xlsxWriter struct {
	z      *zip.Writer
	w      *bufio.Writer
	o      Options
	st     *Status
	names  []string
	kinds  []domain.Kind
	sheets int
	row    int
	limit  int
	err    error
}

func newXLSX(w io.Writer, cols []domain.ResultColumn, o Options, st *Status) *xlsxWriter {
	x := &xlsxWriter{z: zip.NewWriter(w), o: o, st: st, limit: xlsxRows}
	for _, c := range cols {
		x.names, x.kinds = append(x.names, c.Name), append(x.kinds, c.Kind)
	}
	if len(cols) > xlsxCols {
		x.err = domain.NewError(domain.CodeUnsupported, "Sheet Excel maksimal %d kolom", xlsxCols)
		return x
	}
	x.sheet()
	return x
}

func (x *xlsxWriter) put(s string) { _, _ = x.w.WriteString(s) }

func (x *xlsxWriter) endSheet() {
	if x.w != nil {
		x.put("</sheetData></worksheet>")
		if err := x.w.Flush(); x.err == nil {
			x.err = err
		}
	}
}

func (x *xlsxWriter) sheet() {
	x.endSheet()
	x.sheets++
	f, err := x.z.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", x.sheets))
	if err != nil {
		x.err = err
		return
	}
	x.w, x.row = bufio.NewWriterSize(f, 64<<10), 0
	x.put(xmlHead + `<worksheet xmlns="` + nsMain + `"><sheetData>`)
	if x.o.Header {
		x.row++
		x.put("<row>")
		for _, n := range x.names {
			x.text(n)
		}
		x.put("</row>")
	}
}

var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#13;")

var looksEscaped = regexp.MustCompile(`_x[0-9A-Fa-f]{4}_`)

func (x *xlsxWriter) text(s string) {
	if utf8.RuneCountInString(s) > xlsxChars/2 { // Excel counts UTF-16 units
		n := 0
		for i, r := range s {
			if n++; r > 0xFFFF {
				n++
			}
			if n > xlsxChars {
				s = s[:i]
				x.st.Shortened++
				break
			}
		}
	}
	s = looksEscaped.ReplaceAllStringFunc(s, func(m string) string { return "_x005F" + m })
	s = markControls(s)
	x.put(`<c t="inlineStr"><is><t xml:space="preserve">` + xmlText.Replace(s) + `</t></is></c>`)
}

func noXML(r rune) bool {
	return (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0xFFFE || r == 0xFFFF
}

// markControls writes characters XML cannot hold the way Excel does: _x0001_.
func markControls(s string) string {
	if strings.IndexFunc(s, noXML) < 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if noXML(r) {
			fmt.Fprintf(&b, "_x%04X_", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func column(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func (x *xlsxWriter) Row(cells []domain.Cell) error {
	if x.err == nil && x.row >= x.limit {
		x.sheet()
	}
	if x.err != nil {
		return x.err
	}
	x.row++
	x.put("<row>")
	for i, c := range cells {
		k := x.kinds[i]
		_, numErr := strconv.ParseFloat(c.Text, 64)
		switch {
		case c.Null && x.o.Null == "":
			x.put("<c/>")
		case c.Null:
			x.text(x.o.Null)
		case (k == domain.KindInteger || k == domain.KindDecimal) && digits(c.Text) <= 15, k == domain.KindFloat && numErr == nil:
			x.put("<c><v>" + c.Text + "</v></c>")
		case k == domain.KindBool && (c.Text == "0" || c.Text == "1"):
			x.put(`<c t="b"><v>` + c.Text + "</v></c>")
		default:
			x.text(c.Text)
		}
	}
	x.put("</row>")
	return x.err
}

func (x *xlsxWriter) Close() error {
	x.endSheet()
	if x.err != nil {
		return x.err
	}
	var types, sheets, rels strings.Builder
	for i := 1; i <= x.sheets; i++ {
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
		fmt.Fprintf(&sheets, `<sheet name="Data %d" sheetId="%d" r:id="rId%d"/>`, i, i, i)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, i, nsRel, i)
	}
	const pkg = "http://schemas.openxmlformats.org/package/2006/"
	for _, f := range [][2]string{
		{"[Content_Types].xml", `<Types xmlns="` + pkg + `content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + types.String() + `</Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + pkg + `relationships"><Relationship Id="rId1" Type="` + nsRel + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="` + nsMain + `" xmlns:r="` + nsRel + `"><sheets>` + sheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + pkg + `relationships">` + rels.String() + `</Relationships>`},
	} {
		w, err := x.z.Create(f[0])
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, xmlHead+f[1]); err != nil {
			return err
		}
	}
	return x.z.Close()
}

// ---- reading ----

type workbook struct {
	z      *zip.ReadCloser
	files  map[string]*zip.File
	Sheets []string
	paths  []string
	shared []string
	dates  map[int]int // cell style to 1 date, 2 date and time, 3 time
	d1904  bool
}

const maxShared = 256 << 20 // memory for the shared text of a workbook

func badXLSX(err error) error {
	return domain.WrapError(domain.CodeUnsupported, err, "File Excel (.xlsx) ini tidak bisa dibaca")
}

func (b *workbook) parse(name string, each func(d *xml.Decoder, e xml.StartElement) error) error {
	f := b.files[name]
	if f == nil {
		return nil
	}
	r, err := f.Open()
	if err != nil {
		return badXLSX(err)
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return badXLSX(err)
		}
		if e, ok := t.(xml.StartElement); ok {
			if err := each(d, e); err != nil {
				return err
			}
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

type richText struct {
	T []string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (r richText) String() string {
	s := strings.Join(r.T, "")
	for _, x := range r.R {
		s += x.T
	}
	return looksEscaped.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[2:6], 16, 16)
		return string(rune(n))
	})
}

var dateFormat = regexp.MustCompile(`"[^"]*"|\\.|\[[^\]]*\]`)

func openWorkbook(file string) (*workbook, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, badXLSX(err)
	}
	b := &workbook{z: z, files: map[string]*zip.File{}, dates: map[int]int{}}
	for _, f := range z.File {
		b.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	rels := map[string]string{}
	var ids []string
	err = b.parse("xl/_rels/workbook.xml.rels", func(_ *xml.Decoder, e xml.StartElement) error {
		if e.Name.Local == "Relationship" {
			t := attr(e, "Target")
			if strings.HasPrefix(t, "/") {
				t = t[1:]
			} else {
				t = path.Join("xl", t)
			}
			rels[attr(e, "Id")] = t
		}
		return nil
	})
	if err == nil {
		err = b.parse("xl/workbook.xml", func(_ *xml.Decoder, e xml.StartElement) error {
			switch e.Name.Local {
			case "workbookPr":
				b.d1904 = attr(e, "date1904") == "1" || attr(e, "date1904") == "true"
			case "sheet":
				for _, a := range e.Attr {
					if a.Name.Local == "id" {
						ids = append(ids, a.Value)
					}
				}
				b.Sheets = append(b.Sheets, attr(e, "name"))
			}
			return nil
		})
	}
	if err == nil {
		size := 0
		err = b.parse("xl/sharedStrings.xml", func(d *xml.Decoder, e xml.StartElement) error {
			if e.Name.Local != "si" {
				return nil
			}
			var t richText
			if err := d.DecodeElement(&t, &e); err != nil {
				return badXLSX(err)
			}
			s := t.String()
			if size += len(s) + 16; size > maxShared {
				return domain.NewError(domain.CodeUnsupported, "Teks di file Excel ini kebanyakan. Simpan sebagai CSV, lalu import CSV-nya.")
			}
			b.shared = append(b.shared, s)
			return nil
		})
	}
	if err == nil {
		err = b.styles()
	}
	if err == nil && (len(ids) == 0 || len(ids) != len(b.Sheets)) {
		err = badXLSX(nil)
	}
	if err != nil {
		_ = z.Close()
		return nil, err
	}
	for _, id := range ids {
		b.paths = append(b.paths, rels[id])
	}
	return b, nil
}

func (b *workbook) styles() error {
	custom := map[int]int{}
	inXfs, n := false, 0
	return b.parse("xl/styles.xml", func(_ *xml.Decoder, e xml.StartElement) error {
		switch e.Name.Local {
		case "numFmt":
			id, _ := strconv.Atoi(attr(e, "numFmtId"))
			c := strings.ToLower(dateFormat.ReplaceAllString(attr(e, "formatCode"), ""))
			d, t := strings.ContainsAny(c, "yd"), strings.ContainsAny(c, "hs")
			switch {
			case d && t:
				custom[id] = 2
			case d:
				custom[id] = 1
			case t:
				custom[id] = 3
			}
		case "cellXfs":
			inXfs = true
		case "cellStyles", "dxfs":
			inXfs = false
		case "xf":
			if !inXfs {
				return nil
			}
			id, _ := strconv.Atoi(attr(e, "numFmtId"))
			k := custom[id]
			switch {
			case id >= 14 && id <= 17:
				k = 1
			case id == 22:
				k = 2
			case id >= 18 && id <= 21, id >= 45 && id <= 47:
				k = 3
			}
			if k > 0 {
				b.dates[n] = k
			}
			n++
		}
		return nil
	})
}

// date turns a serial number into ISO text.
func (b *workbook) date(v string, kind int) string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 2958466 {
		return v
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if b.d1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if f < 60 {
		base = base.AddDate(0, 0, 1) // Excel counts a 29 February 1900
	}
	day := math.Floor(f)
	t := base.AddDate(0, 0, int(day)).Add(time.Duration(math.Round((f-day)*86400000)) * time.Millisecond)
	switch {
	case kind == 3 && f < 1:
		return t.Format("15:04:05.999")
	case kind == 1 && f == day:
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04:05.999")
}

type sheetReader struct {
	b    *workbook
	r    io.ReadCloser
	d    *xml.Decoder
	line int
}

func (b *workbook) sheet(name string) (*sheetReader, error) {
	for i, s := range b.Sheets {
		if s != name && name != "" {
			continue
		}
		f := b.files[b.paths[i]]
		if f == nil {
			return nil, badXLSX(nil)
		}
		r, err := f.Open()
		if err != nil {
			return nil, badXLSX(err)
		}
		return &sheetReader{b: b, r: r, d: xml.NewDecoder(r)}, nil
	}
	return nil, domain.NewError(domain.CodeValidation, "File Excel ini tidak punya sheet %q", name)
}

func (s *sheetReader) next() ([]domain.Cell, int, error) {
	for {
		t, err := s.d.Token()
		if err == io.EOF {
			return nil, 0, io.EOF
		}
		if err != nil {
			return nil, 0, badXLSX(err)
		}
		e, ok := t.(xml.StartElement)
		if !ok || e.Name.Local != "row" {
			continue
		}
		var row struct {
			R int `xml:"r,attr"`
			C []struct {
				R  string   `xml:"r,attr"`
				T  string   `xml:"t,attr"`
				S  int      `xml:"s,attr"`
				V  *string  `xml:"v"`
				Is richText `xml:"is"`
			} `xml:"c"`
		}
		if err := s.d.DecodeElement(&row, &e); err != nil {
			return nil, 0, badXLSX(err)
		}
		if s.line++; row.R > 0 {
			s.line = row.R
		}
		var out []domain.Cell
		for _, c := range row.C {
			at := len(out)
			if c.R != "" {
				at = 0
				for _, r := range c.R {
					if r < 'A' || r > 'Z' {
						break
					}
					at = at*26 + int(r-'A') + 1
				}
				at--
			}
			if at < 0 || at >= xlsxCols {
				return nil, 0, badXLSX(nil)
			}
			for len(out) <= at {
				out = append(out, domain.Cell{Null: true})
			}
			v := domain.Cell{Null: c.V == nil}
			if c.V != nil {
				v.Text = *c.V
			}
			switch {
			case c.T == "inlineStr":
				v = domain.Cell{Text: c.Is.String()}
			case c.T == "s" && c.V != nil:
				i, err := strconv.Atoi(strings.TrimSpace(*c.V))
				if err != nil || i < 0 || i >= len(s.b.shared) {
					return nil, 0, badXLSX(err)
				}
				v.Text = s.b.shared[i]
			case (c.T == "" || c.T == "n") && c.V != nil:
				if k := s.b.dates[c.S]; k > 0 {
					v.Text = s.b.date(*c.V, k)
				} else if strings.ContainsAny(*c.V, "eE") {
					if f, err := strconv.ParseFloat(*c.V, 64); err == nil && math.Abs(f) < 1e15 {
						v.Text = strconv.FormatFloat(f, 'f', -1, 64)
					}
				}
			}
			out[at] = v
		}
		return out, s.line, nil
	}
}
