package integration

import (
	"context"
	"strconv"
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
			res, err := rowedit.Apply(ctx, c, st, q, p.Token)
			return res.Count, err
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

// A table without a key: the user names the columns that tell rows apart.
func TestRowEditsWithChosenKey(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ctx := context.Background()
		r.run("t", "DROP TABLE IF EXISTS edit_chosen")
		r.ok("t", r.pick(
			"CREATE TABLE edit_chosen (id BIGINT NULL, code NVARCHAR(20) NULL, note NVARCHAR(MAX) NULL, amount DECIMAL(20,4) NULL, at DATETIME NULL, f FLOAT NULL)",
			"CREATE TABLE edit_chosen (id BIGINT NULL, code VARCHAR(20) NULL, note LONGTEXT NULL, amount DECIMAL(20,4) NULL, at DATETIME NULL, f DOUBLE NULL)"))
		r.ok("t", "INSERT INTO edit_chosen (id, code, note, amount, at, f) VALUES (1, 'a', 'one', 10, '2026-12-01 10:00:00', 0.1), (2, 'A', 'two', 20, NULL, 0.1), (3, 'b', 'same', 30, NULL, NULL), (4, 'b', 'same', 40, NULL, NULL), (NULL, 'n', 'null id', 50, NULL, NULL), (9, 'twin', 'x', 1, NULL, NULL), (9, 'twin', 'x', 1, NULL, NULL)")
		ref := domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "edit_chosen", Kind: domain.ObjTable}
		c, _ := r.mgr.Get(r.p.ID)
		st, err := r.meta.Structure(ctx, r.p.ID, ref, true)
		if err != nil || len(st.Key) != 0 {
			t.Fatalf("%v %v", st, err)
		}
		row := func(id, code, note, amount, at *string) []rowedit.Value {
			return []rowedit.Value{{Column: "id", Text: id}, {Column: "code", Text: code}, {Column: "note", Text: note}, {Column: "amount", Text: amount}, {Column: "at", Text: at}}
		}
		one := row(s("1"), s("a"), s("one"), s("10.0000"), s("2026-12-01 10:00:00"))
		note := func(v string) []rowedit.Value { return []rowedit.Value{{Column: "note", Text: s(v)}} }
		do := func(key []string, ch ...rowedit.Change) (rowedit.Preview, error) {
			q := rowedit.Request{Ref: ref, Changes: ch, Key: key}
			p, err := rowedit.Review(ctx, c, st, q)
			if err != nil {
				return p, err
			}
			other := q
			other.Key = []string{"amount", "at"}
			if _, err := rowedit.Apply(ctx, c, st, other, p.Token); domain.AsError(err).Code != domain.CodeConfirm {
				t.Errorf("another key than the reviewed one was accepted: %v", err)
			}
			_, err = rowedit.Apply(ctx, c, st, q, p.Token)
			return p, err
		}
		refuse := func(code domain.Code, key []string, ch ...rowedit.Change) {
			t.Helper()
			before := r.val("t", "SELECT COUNT(*) FROM edit_chosen WHERE note IN ('one', 'two', 'same', 'x', 'null id')")
			if _, err := do(key, ch...); err == nil || domain.AsError(err).Code != code {
				t.Errorf("want %s, got %v", code, err)
			}
			if after := r.val("t", "SELECT COUNT(*) FROM edit_chosen WHERE note IN ('one', 'two', 'same', 'x', 'null id')"); after != before {
				t.Errorf("a refused change was stored: %s, then %s", before, after)
			}
		}
		up := func(orig, set []rowedit.Value) rowedit.Change {
			return rowedit.Change{Kind: rowedit.Update, Original: orig, Set: set}
		}

		// No key, columns that cannot be one, and columns that do not exist.
		refuse(domain.CodeUnsupported, nil, up(one, note("q")))
		refuse(domain.CodeValidation, []string{"f"}, up(one, note("q")))
		refuse(domain.CodeValidation, []string{"id", "id"}, up(one, note("q")))
		refuse(domain.CodeValidation, []string{"gone; DROP TABLE edit_chosen"}, up(one, note("q")))
		refuse(domain.CodeValidation, []string{"code", "id"}, up(one[1:], note("q")))
		// Several rows share the key: nothing changes, not even the good change before it.
		three := row(s("3"), s("b"), s("same"), s("30.0000"), nil)
		refuse(domain.CodeKeyNotUnique, []string{"code"}, up(row(nil, s("n"), s("null id"), s("50.0000"), nil), note("q")), up(three, note("q")))
		refuse(domain.CodeKeyNotUnique, []string{"code", "note"}, rowedit.Change{Kind: rowedit.Delete, Original: three})
		twin := row(s("9"), s("twin"), s("x"), s("1.0000"), nil)
		refuse(domain.CodeKeyNotUnique, []string{"id", "code", "note", "amount", "at"}, up(twin, note("q")))
		// The key fits one row, but another column of it changed meanwhile.
		stale := row(s("1"), s("a"), s("one"), s("11.0000"), s("2026-12-01 10:00:00"))
		refuse(domain.CodeConflict, []string{"id"}, up(stale, note("q")))
		refuse(domain.CodeConflict, []string{"id"}, up(row(s("77"), s("a"), s("one"), s("10.0000"), nil), note("q")))

		p, err := do([]string{"id"}, up(one, note("first")))
		if err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "id") {
			t.Errorf("%+v %v", p, err)
		}
		// 'a' and 'A' are different keys, whatever the collation says.
		if _, err := do([]string{"code"}, up(row(s("2"), s("A"), s("two"), s("20.0000"), nil), note("second"))); err != nil {
			t.Error(err)
		}
		// NULL in the key, a key of two columns, and a change of the key itself.
		if _, err := do([]string{"id"}, up(row(nil, s("n"), s("null id"), s("50.0000"), nil), []rowedit.Value{{Column: "id", Text: s("5")}})); err != nil {
			t.Error(err)
		}
		if _, err := do([]string{"code", "amount"}, rowedit.Change{Kind: rowedit.Delete, Original: three}); err != nil {
			t.Error(err)
		}
		rows := r.ok("t", "SELECT COALESCE(id, -1), note FROM edit_chosen ORDER BY 1, 2")
		j, _ := r.exec.Job(rows.ID)
		got := ""
		for i := range rows.Results[0].RowCount {
			a, _ := j.Cell(0, i, 0)
			b, _ := j.Cell(0, i, 1)
			got += a.Text + "=" + b.Text + ";"
		}
		if got != "1=first;2=second;4=same;5=null id;9=x;9=x;" {
			t.Errorf("stored %s", got)
		}
		if st, _ := r.meta.Structure(ctx, r.p.ID, ref, true); len(st.Indexes) != 0 || len(st.Key) != 0 {
			t.Errorf("the table itself changed: %+v", st.Indexes)
		}
		// A key of the table itself always wins over a chosen one.
		r.run("t", "DROP TABLE IF EXISTS edit_own")
		r.ok("t", "CREATE TABLE edit_own (a INT NOT NULL PRIMARY KEY, b INT NULL)")
		r.ok("t", "INSERT INTO edit_own VALUES (1, 5), (2, 5)")
		ref.Name = "edit_own"
		if st, err = r.meta.Structure(ctx, r.p.ID, ref, true); err != nil {
			t.Fatal(err)
		}
		if p, err := do([]string{"b"}, up([]rowedit.Value{{Column: "a", Text: s("1")}, {Column: "b", Text: s("5")}}, []rowedit.Value{{Column: "b", Text: s("6")}})); err != nil || len(p.Warnings) != 0 {
			t.Errorf("%+v %v", p, err)
		}
	})
}

// Without a key of its own the whole row is compared, so every type must equal
// what the grid showed for it, and the types offered as a key must find the row.
func TestChosenKeyMatchesEveryType(t *testing.T) {
	each(t, nil, func(t *testing.T, r *rig) {
		ctx := context.Background()
		r.run("t", "DROP TABLE IF EXISTS edit_types")
		r.ok("t", r.pick(
			`CREATE TABLE edit_types (mark INT NULL, i BIGINT, ti TINYINT, b BIT, de DECIMAL(38,10), m MONEY, sm SMALLMONEY, r REAL, f FLOAT, d DATE, t TIME(7), dt DATETIME, sd SMALLDATETIME, d2 DATETIME2(7), o DATETIMEOFFSET(7), u UNIQUEIDENTIFIER, c CHAR(5), nc NCHAR(5), v VARCHAR(20), n NVARCHAR(20), vm VARCHAR(MAX), tx TEXT, nt NTEXT, bi BINARY(4), vb VARBINARY(20), im IMAGE, x XML, rv ROWVERSION)`,
			"CREATE TABLE edit_types (mark INT NULL, i BIGINT UNSIGNED, ti TINYINT(1), b BIT(10), de DECIMAL(38,10), r FLOAT, f DOUBLE, d DATE, t TIME(3), dt DATETIME, d2 DATETIME(6), ts TIMESTAMP(3) NULL, y YEAR, c CHAR(5), v VARCHAR(20), l1 VARCHAR(20) CHARACTER SET latin1, bincol VARCHAR(20) COLLATE utf8mb4_bin, tx TEXT, bi BINARY(4), vb VARBINARY(20), bl BLOB, e ENUM('p','q'), st SET('p','q'), js JSON)"))
		r.ok("t", r.pick(
			`INSERT INTO edit_types (mark, i, ti, b, de, m, sm, r, f, d, t, dt, sd, d2, o, u, c, nc, v, n, vm, tx, nt, bi, vb, im, x) VALUES (1, -9223372036854775808, 255, 1, 1234567890123456789012345678.0123456789, -922337203685477.5808, 1.2345, 0.1, 0.1, '0001-01-01', '23:59:59.1234567', '2026-12-01 10:00:00.003', '2026-12-01 10:01', '2026-12-01 10:00:00.1234567', '2026-12-01 10:00:00.1234567 +07:00', '6F9619FF-8B86-D011-B42D-00C04FC964FF', 'ab', N'é', 'x ', N'漢字 🌾', 'long', 'text', N'ntext é', 0x01, 0x00FF, 0xFFD8, '<a/>')`,
			`INSERT INTO edit_types VALUES (1, 18446744073709551615, 1, b'1000000001', 1234567890123456789012345678.0123456789, 0.1, 0.1, '1000-01-01', '-838:59:58.123', '2026-12-01 10:00:00', '2026-12-01 10:00:00.123456', '2026-12-01 10:00:00.123', 2026, 'ab', '漢字 🌾', 'é', 'Bin', 'text', 0x01, 0x00FF, 0xFFD8, 'q', 'p,q', '{"a": 1}')`))
		r.ok("t", "INSERT INTO edit_types (mark) VALUES (2)")
		ref := domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "edit_types", Kind: domain.ObjTable}
		c, _ := r.mgr.Get(r.p.ID)
		st, err := r.meta.Structure(ctx, r.p.ID, ref, true)
		if err != nil {
			t.Fatal(err)
		}
		shown := func(where string) []rowedit.Value {
			sel := r.ok("t", "SELECT * FROM edit_types WHERE "+where)
			j, _ := r.exec.Job(sel.ID)
			var out []rowedit.Value
			for i, col := range st.Columns {
				v, err := j.Cell(0, 0, i)
				if err != nil {
					t.Fatal(err)
				}
				x := rowedit.Value{Column: col.Name}
				if !v.Null {
					x.Text = s(v.Text)
				}
				out = append(out, x)
			}
			return out
		}
		no := []string{}
		for _, col := range st.Columns {
			if !col.Matchable {
				no = append(no, col.Name)
			}
		}
		if got := strings.Join(no, ","); got != r.pick("r,f,x", "r,f,js") {
			t.Errorf("not offered as key: %s", got)
		}
		mark := 10
		for _, col := range st.Columns {
			if !col.Matchable || col.Name == "mark" {
				continue
			}
			mark++
			m := strconv.Itoa(mark)
			for _, where := range []string{"i IS NOT NULL", "i IS NULL"} { // a full row, and one with NULL in the key
				if where == "i IS NULL" && col.Name == "rv" {
					continue
				}
				q := rowedit.Request{Ref: ref, Key: []string{col.Name}, Changes: []rowedit.Change{{Kind: rowedit.Update, Original: shown(where), Set: []rowedit.Value{{Column: "mark", Text: s(m)}}}}}
				p, err := rowedit.Review(ctx, c, st, q)
				if err == nil {
					_, err = rowedit.Apply(ctx, c, st, q, p.Token)
				}
				if err != nil || r.val("t", "SELECT mark FROM edit_types WHERE "+where) != m {
					t.Errorf("%s (%s) where %s: %v", col.Name, col.Type, where, err)
				}
			}
		}
	})
}
