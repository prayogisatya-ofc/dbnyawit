package integration

import (
	"context"
	"strings"
	"testing"

	"dbnyawit/internal/domain"
	"dbnyawit/internal/rowedit"
)

func s(v string) *string { return &v }

func TestRowEdits(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ctx := context.Background()
		r.run("t", "DROP TABLE IF EXISTS edit_t")
		r.run("t", "DROP TABLE IF EXISTS edit_nokey")
		r.ok("t", r.pick(
			"CREATE TABLE edit_t (a INT NOT NULL, b NVARCHAR(20) NOT NULL, big BIGINT NULL, d DECIMAL(38,10) NULL, txt NVARCHAR(MAX) NULL, old NTEXT NULL, bin VARBINARY(20) NULL, at DATETIME2(6) NULL, f FLOAT NULL, dflt INT NOT NULL DEFAULT 7, twice AS a * 2, ver ROWVERSION, PRIMARY KEY (a, b))",
			"CREATE TABLE edit_t (a INT NOT NULL, b VARCHAR(20) NOT NULL, big BIGINT NULL, d DECIMAL(38,10) NULL, txt LONGTEXT NULL, old TEXT NULL, bin VARBINARY(20) NULL, at DATETIME(6) NULL, f DOUBLE NULL, dflt INT NOT NULL DEFAULT 7, twice INT AS (a * 2) STORED, js JSON NULL, PRIMARY KEY (a, b))"))
		r.ok("t", "CREATE TABLE edit_nokey (a INT NULL)")
		ref := domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "edit_t", Kind: domain.ObjTable}
		c, _ := r.mgr.Get(r.p.ID)
		apply := func(ref domain.ObjectRef, ch ...rowedit.Change) (int, error) {
			st, err := r.meta.Structure(ctx, r.p.ID, ref, true)
			if err != nil {
				t.Fatal(err)
			}
			q := rowedit.Request{Ref: ref, Changes: ch}
			p, err := rowedit.Review(ctx, c, st, q)
			if err != nil {
				return 0, err
			}
			if len(p.SQL) != len(ch) || p.Token == "" {
				t.Fatalf("%+v", p)
			}
			if _, err := rowedit.Apply(ctx, c, st, q, "wrong"); domain.AsError(err).Code != domain.CodeConfirm {
				t.Fatalf("unreviewed changes were accepted: %v", err)
			}
			return rowedit.Apply(ctx, c, st, q, p.Token)
		}
		must := func(want int, ch ...rowedit.Change) {
			t.Helper()
			if n, err := apply(ref, ch...); err != nil || n != want {
				t.Fatalf("%d, %+v", n, err)
			}
		}
		refuse := func(code domain.Code, ch ...rowedit.Change) {
			t.Helper()
			if _, err := apply(ref, ch...); err == nil || domain.AsError(err).Code != code {
				t.Errorf("want %s, got %v", code, err)
			}
		}
		full := func(a, b string) []rowedit.Value {
			return []rowedit.Value{{Column: "a", Text: s(a)}, {Column: "b", Text: s(b)}, {Column: "big", Text: s("9223372036854775807")}, {Column: "d", Text: s("1234567890123456789012345678.0123456789")}, {Column: "txt", Text: s("O'Brien \\ 漢字 🌾\n;--")},
				{Column: "old", Text: s("ntext é")}, {Column: "bin", Text: s("0x00FF10")}, {Column: "at", Text: s("2026-12-28 23:59:59.123456")}, {Column: "f", Text: s("0.1")}}
		}
		must(3, rowedit.Change{Kind: rowedit.Insert, Set: full("1", "x")}, rowedit.Change{Kind: rowedit.Insert, Set: full("1", "y")}, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{{Column: "a", Text: s("2")}, {Column: "b", Text: s("")}, {Column: "txt", Text: nil}}})
		if got := r.val("t", "SELECT CONCAT(big, '|', d, '|', dflt, '|', twice) FROM edit_t WHERE b = 'x'"); got != "9223372036854775807|1234567890123456789012345678.0123456789|7|2" {
			t.Errorf("stored %s", got)
		}
		// Every type compares equal to what was just read back: update and delete with all originals.
		sel := r.ok("t", "SELECT a, b, big, d, txt, old, bin, at, f, dflt FROM edit_t WHERE b = 'x'")
		j, _ := r.exec.Job(sel.ID)
		var seen []rowedit.Value
		for i, n := range []string{"a", "b", "big", "d", "txt", "old", "bin", "at", "f", "dflt"} {
			v, err := j.Cell(0, 0, i)
			if err != nil {
				t.Fatal(err)
			}
			seen = append(seen, rowedit.Value{Column: n, Text: s(v.Text)})
		}
		var all []rowedit.Value
		for _, v := range seen[2:] {
			all = append(all, rowedit.Value{Column: v.Column, Text: v.Text})
		}
		all[2].Text, all[6].Text = s("new 'text'"), nil // txt, f
		must(1, rowedit.Change{Kind: rowedit.Update, Original: seen, Set: all})
		if r.val("t", "SELECT COUNT(*) FROM edit_t WHERE txt = 'new ''text''' AND f IS NULL") != "1" || r.val("t", "SELECT COUNT(*) FROM edit_t WHERE b = 'y' AND f IS NOT NULL") != "1" {
			t.Error("the update changed the wrong rows")
		}
		// The same originals are stale now: refused, and the good change with it is rolled back.
		good := rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{{Column: "a", Text: s("50")}, {Column: "b", Text: s("z")}}}
		refuse(domain.CodeConflict, good, rowedit.Change{Kind: rowedit.Update, Original: seen, Set: []rowedit.Value{{Column: "txt", Text: s("lost update")}}})
		refuse(domain.CodeConflict, good, rowedit.Change{Kind: rowedit.Delete, Original: seen})
		refuse(domain.CodeSQL, good, good)
		if r.val("t", "SELECT COUNT(*) FROM edit_t") != "3" {
			t.Error("a failed batch left changes behind")
		}
		// Only the letter case differs: still a change by someone else.
		r.ok("t", "UPDATE edit_t SET txt = 'abc' WHERE b = 'y'")
		k := []rowedit.Value{{Column: "a", Text: s("1")}, {Column: "b", Text: s("y")}, {Column: "txt", Text: s("ABC")}}
		refuse(domain.CodeConflict, rowedit.Change{Kind: rowedit.Update, Original: k, Set: []rowedit.Value{{Column: "txt", Text: s("q")}}})
		// Bad input never reaches the server or is not silently cut.
		refuse(domain.CodeValidation, rowedit.Change{Kind: rowedit.Update, Original: k[:1], Set: []rowedit.Value{{Column: "txt", Text: s("q")}}})
		refuse(domain.CodeValidation, rowedit.Change{Kind: rowedit.Update, Original: k[:2], Set: []rowedit.Value{{Column: "big", Text: s("1; DROP TABLE edit_t")}}})
		refuse(domain.CodeValidation, rowedit.Change{Kind: rowedit.Update, Original: k[:2], Set: []rowedit.Value{{Column: "twice", Text: s("1")}}})
		refuse(domain.CodeValidation, rowedit.Change{Kind: rowedit.Update, Original: k[:2], Set: []rowedit.Value{{Column: "dflt", Text: nil}}})
		refuse(domain.CodeSQL, rowedit.Change{Kind: rowedit.Update, Original: k[:2], Set: []rowedit.Value{{Column: "b", Text: s("this is far longer than twenty characters")}}})
		must(1, rowedit.Change{Kind: rowedit.Update, Original: k[:2], Set: []rowedit.Value{{Column: "b", Text: s("moved")}}})
		must(1, rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{{Column: "a", Text: s("1")}, {Column: "b", Text: s("moved")}, {Column: "txt", Text: s("abc")}, {Column: "big", Text: s("9223372036854775807")}, {Column: "d", Text: s("1234567890123456789012345678.0123456789")}, {Column: "at", Text: s("2026-12-28 23:59:59.123456")}, {Column: "bin", Text: s("0x00FF10")}, {Column: "old", Text: s("ntext é")}}})
		if !r.ms {
			must(1, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{{Column: "a", Text: s("9")}, {Column: "b", Text: s("js")}, {Column: "js", Text: s(`{"k": [1, null]}`)}}})
			r.run("t", "DROP TABLE IF EXISTS edit_isam")
			r.ok("t", "CREATE TABLE edit_isam (a INT PRIMARY KEY) ENGINE=MyISAM")
			ir := ref
			ir.Name = "edit_isam"
			one := rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{{Column: "a", Text: s("1")}}}
			_, err := apply(ir, one, one)
			if e := domain.AsError(err); err == nil || r.val("t", "SELECT COUNT(*) FROM edit_isam") != "1" || e.Hint == "" || !strings.Contains(e.Hint, "MyISAM") {
				t.Errorf("a partial result must be reported: %v", err)
			}
		}
		ref.Name = "edit_nokey"
		refuse(domain.CodeUnsupported, rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{{Column: "a", Text: s("1")}}})
		must(1, rowedit.Change{Kind: rowedit.Insert})
	})
}

func TestRowEditsRespectReadOnly(t *testing.T) {
	each(t, func(p *domain.Profile) { p.ReadOnly = true }, func(t *testing.T, r *rig) {
		c, _ := r.mgr.Get(r.p.ID)
		st := &domain.Structure{Ref: domain.ObjectRef{Database: "dbn_test", Name: "x", Kind: domain.ObjTable}, Columns: []domain.Column{{Name: "a", Kind: domain.KindInteger, Type: "int"}}}
		q := rowedit.Request{Ref: st.Ref, Changes: []rowedit.Change{{Kind: rowedit.Insert, Set: []rowedit.Value{{Column: "a", Text: s("1")}}}}}
		if _, err := rowedit.Review(context.Background(), c, st, q); domain.AsError(err).Code != domain.CodeReadOnly {
			t.Errorf("%v", err)
		}
		if _, err := rowedit.Apply(context.Background(), c, st, q, "x"); domain.AsError(err).Code != domain.CodeReadOnly {
			t.Errorf("%v", err)
		}
	})
}
