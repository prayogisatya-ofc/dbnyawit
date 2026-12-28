package transfer

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dbnyawit/internal/domain"
)

// The fixture was written by openpyxl: shared strings, real date cells, gaps.
func TestReadsForeignWorkbook(t *testing.T) {
	r, sheets, err := openSource("../../tests/fixtures/openpyxl.xlsx", Source{Header: true, Sheet: "Données"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if !reflect.DeepEqual(sheets, []string{"First", "Données"}) {
		t.Error(sheets)
	}
	got := []string{strings.Join(r.Columns(), "|")}
	for {
		row, _, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		line := []string{}
		for _, c := range row {
			if c.Null {
				line = append(line, "NULL")
			} else {
				line = append(line, c.Text)
			}
		}
		got = append(got, strings.Join(line, "|"))
	}
	want := []string{
		"id|name|when|day|time|ok|num|gap|far",
		"1|é & <b> 🌾|2026-12-28 23:59:59|1900-01-15|13:05:07|1|0.1|NULL|end",
		"2|  two\nlines |1900-03-01 00:00:00|9999-12-31|00:00:00|0|-12345678.25|NULL|NULL",
		"3|NULL|2023-03-15 12:00:00|NULL|NULL|NULL|12|NULL|NULL",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Another program must read what the writer produces.
func TestWorkbookReadsElsewhere(t *testing.T) {
	if err := exec.Command("python3", "-c", "import openpyxl").Run(); err != nil {
		t.Skip("python3 with openpyxl is not installed")
	}
	cols := []domain.ResultColumn{{Name: "id", Kind: domain.KindInteger}, {Name: "big", Kind: domain.KindInteger}, {Name: "price", Kind: domain.KindDecimal}, {Name: "text", Kind: domain.KindText}}
	var b bytes.Buffer
	x := newXLSX(&b, cols, Options{Header: true}, &Status{})
	rows := [][]string{{"1", "9007199254740993", "12.50", "=1+1"}, {"-2", "7", "0.1", " é <&> 🌾\r\nx "}}
	for _, r := range rows {
		cells := []domain.Cell{}
		for _, v := range r {
			cells = append(cells, domain.Cell{Text: v})
		}
		if err := x.Row(cells); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.Row([]domain.Cell{{Text: "3"}, {Null: true}, {Null: true}, {Text: "", Null: false}}); err != nil {
		t.Fatal(err)
	}
	if err := x.Close(); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "a.xlsx")
	if err := os.WriteFile(f, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("python3", "-c", `import sys, json, openpyxl
w = openpyxl.load_workbook(sys.argv[1]).active
print(json.dumps([[c.value for c in r] + [r[3].data_type] for r in w.iter_rows()]))`, f).CombinedOutput()
	if err != nil {
		t.Fatalf("%s", out)
	}
	var got, want any
	_ = json.Unmarshal(out, &got)
	_ = json.Unmarshal([]byte(`[["id","big","price","text","s"],[1,"9007199254740993",12.5,"=1+1","s"],[-2,7,0.1," é <&> 🌾\r\nx ","s"],[3,null,null,"","s"]]`), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %s", out)
	}
}
