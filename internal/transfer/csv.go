package transfer

import (
	"bufio"
	"io"
	"strings"

	"dbnyawit/internal/domain"
)

type csvWriter struct {
	w     *bufio.Writer
	o     Options
	kinds []domain.Kind
	st    *Status
	rows  int
}

func newCSV(w io.Writer, cols []domain.ResultColumn, o Options, st *Status) (*csvWriter, error) {
	if o.Delimiter == "tab" {
		o.Delimiter = "\t"
	}
	if o.Delimiter == "" {
		o.Delimiter = ","
	}
	if !strings.Contains(",;\t|", o.Delimiter) || len(o.Delimiter) != 1 {
		return nil, domain.NewError(domain.CodeValidation, "Pemisah ini tidak didukung")
	}
	c := &csvWriter{w: bufio.NewWriterSize(w, 256<<10), o: o, st: st}
	for _, x := range cols {
		c.kinds = append(c.kinds, x.Kind)
	}
	if o.BOM {
		c.put("\uFEFF")
	}
	if o.Header {
		for i, x := range cols {
			c.sep(i)
			c.text(x.Name)
		}
		c.put("\r\n")
	}
	return c, nil
}

func (c *csvWriter) put(s string) { _, _ = c.w.WriteString(s) }

func (c *csvWriter) Close() error { return c.w.Flush() }

func (c *csvWriter) sep(i int) {
	if i > 0 {
		c.put(c.o.Delimiter)
	}
}

func (c *csvWriter) quoted(s string) {
	c.put(`"`)
	c.put(strings.ReplaceAll(s, `"`, `""`))
	c.put(`"`)
}

// text writes a string field. The empty string is written as "" so that it
// stays different from NULL.
func (c *csvWriter) text(s string) {
	if !c.o.Raw && s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		c.st.Guarded++
		s = "'" + s
	}
	if s == "" || s == c.o.Null || strings.ContainsAny(s, "\"\r\n"+c.o.Delimiter) || s[0] == ' ' || s[len(s)-1] == ' ' {
		c.quoted(s)
		return
	}
	c.put(s)
}

func (c *csvWriter) Row(cells []domain.Cell) error {
	for i, x := range cells {
		c.sep(i)
		switch k := c.kinds[i]; {
		case x.Null:
			c.put(c.o.Null)
		case k.Numeric() || k == domain.KindBool || k == domain.KindDate || k == domain.KindDateTime:
			c.put(x.Text) // server-formatted, cannot be a formula
		default:
			c.text(x.Text)
		}
	}
	c.put("\r\n")
	c.rows++
	// bufio remembers the first error; Flush reports it.
	if c.rows%1000 == 0 {
		return c.w.Flush()
	}
	return nil
}
