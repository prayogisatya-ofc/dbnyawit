package integration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"dbnyawit/internal/domain"
	"dbnyawit/internal/rowedit"
)

// Taking a save back must give exactly the table from before it.
func TestUndoSave(t *testing.T) {
	every(t, func(t *testing.T, r *rig) {
		ctx := context.Background()
		for _, n := range []string{"undo_child", "undo_t", "undo_log", "undo_nokey", "undo_auto"} {
			r.run("t", "DROP TABLE IF EXISTS "+n)
		}
		r.ok("t", r.pick(
			"CREATE TABLE undo_t (id INT IDENTITY PRIMARY KEY, code NVARCHAR(20) NOT NULL UNIQUE, big BIGINT NULL, d DECIMAL(38,10) NULL, txt NVARCHAR(MAX) NULL, old NTEXT NULL, bin VARBINARY(MAX) NULL, at DATETIME2(6) NULL, day DATE NULL, tm TIME(3) NULL, f FLOAT NULL, r REAL NULL, m MONEY NULL, yes BIT NULL, g UNIQUEIDENTIFIER NULL, off_at DATETIMEOFFSET(3) NULL, twice AS big * 2, ver ROWVERSION)",
			"CREATE TABLE undo_t (id INT AUTO_INCREMENT PRIMARY KEY, code VARCHAR(20) NOT NULL UNIQUE, big BIGINT UNSIGNED NULL, d DECIMAL(38,10) NULL, txt LONGTEXT NULL, old TEXT NULL, bin LONGBLOB NULL, at DATETIME(6) NULL, day DATE NULL, tm TIME(3) NULL, f DOUBLE NULL, r FLOAT NULL, m ENUM('a','b') NULL, yes TINYINT(1) NULL, g JSON NULL, off_at TIMESTAMP(3) NULL, twice DECIMAL(30) AS (big * 2) STORED)"))
		r.ok("t", r.pick(
			"INSERT INTO undo_t (code, big, d, txt, old, bin, at, day, tm, f, r, m, yes, g, off_at) VALUES (N'satu', 9007199254740993, 1234567890123456789012345678.0123456789, N'O''Brien \\ 漢字 🌾', N'lama é', 0x00FF10, '2026-12-28T23:59:59.123456', '2026-12-28', '23:59:59.123', 0.1, 0.1, 12.3456, 1, '6F9619FF-8B86-D011-B42D-00C04FC964FF', '2026-12-28T10:00:00.123+07:00')",
			"INSERT INTO undo_t (code, big, d, txt, old, bin, at, day, tm, f, r, m, yes, g, off_at) VALUES ('satu', 18000000000000000001 / 3, 1234567890123456789012345678.0123456789, 'O''Brien \\\\ 漢字 🌾', 'lama é', 0x00FF10, '2026-12-28 23:59:59.123456', '2026-12-28', '-123:59:59.123', 0.1, 0.1, 'b', 1, '{\"a\": 9007199254740993, \"b\": [1.50, null]}', '2026-12-28 10:00:00.123')"))
		r.ok("t", "INSERT INTO undo_t (code) VALUES ('kosong'), ('tiga'), ('')")
		r.ok("t", r.pick("CREATE TABLE undo_child (id INT PRIMARY KEY, undo_id INT NOT NULL CONSTRAINT fk_undo REFERENCES undo_t (id) ON DELETE CASCADE)",
			"CREATE TABLE undo_child (id INT PRIMARY KEY, undo_id INT NOT NULL, CONSTRAINT fk_undo FOREIGN KEY (undo_id) REFERENCES undo_t (id) ON DELETE CASCADE)"))
		c, _ := r.mgr.Get(r.p.ID)
		ref := func(n string) domain.ObjectRef {
			return domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: n, Kind: domain.ObjTable}
		}
		dump := func(table string) string {
			t.Helper()
			sel := r.ok("t", "SELECT * FROM "+table)
			j, _ := r.exec.Job(sel.ID)
			p, err := j.ReadPage(0, 0, 500)
			if err != nil {
				t.Fatal(err)
			}
			var rows []string
			for _, row := range p.Rows {
				if table == "undo_t" && r.pick("ms", "") != "" {
					row = row[:len(row)-1] // the row version always moves on
				}
				b, _ := json.Marshal(row)
				rows = append(rows, string(b))
			}
			if table != "undo_t" { // no order without a key
				for i := range rows {
					for k := i; k > 0 && rows[k] < rows[k-1]; k-- {
						rows[k], rows[k-1] = rows[k-1], rows[k]
					}
				}
			}
			return strings.Join(rows, "\n")
		}
		save := func(table string, key []string, ch ...rowedit.Change) rowedit.Applied {
			t.Helper()
			st, err := r.meta.Structure(ctx, r.p.ID, ref(table), true)
			if err != nil {
				t.Fatal(err)
			}
			q := rowedit.Request{Ref: ref(table), Changes: ch, Key: key}
			p, err := rowedit.Review(ctx, c, st, q)
			if err != nil {
				t.Fatal(err)
			}
			a, err := rowedit.Apply(ctx, c, st, q, p.Token)
			if err != nil {
				t.Fatalf("%+v", err)
			}
			return a
		}
		back := func(a rowedit.Applied) error {
			t.Helper()
			if a.Undo == nil {
				t.Fatalf("no way back: %s", a.Why)
			}
			st, _ := r.meta.Structure(ctx, r.p.ID, a.Undo.Request.Ref, true)
			p, err := rowedit.Review(ctx, c, st, a.Undo.Request)
			if err != nil {
				return err
			}
			x, err := rowedit.Apply(ctx, c, st, a.Undo.Request, p.Token)
			if err == nil && x.Undo != nil {
				t.Error("taking back was itself recorded")
			}
			return err
		}
		v := func(col, val string) rowedit.Value { return rowedit.Value{Column: col, Text: s(val)} }
		null := func(col string) rowedit.Value { return rowedit.Value{Column: col} }

		// One save with every kind of change, among them a swapped unique value.
		first := dump("undo_t")
		a := save("undo_t", nil,
			rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{v("id", "1")}},
			rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{v("id", "4"), v("code", "")}},
			rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{v("id", "3"), v("code", "tiga")}, Set: []rowedit.Value{v("code", "satu"), v("d", "007.5"), v("f", "1e-7"), v("txt", "baru"), v("day", "2026-01-02")}},
			rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{v("id", "2"), v("code", "kosong")}, Set: []rowedit.Value{v("code", "tiga")}},
			rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("code", "lima"), v("f", "0.3"), null("txt")}},
			rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("code", "enam")}})
		if a.Count != 6 || dump("undo_t") == first {
			t.Fatalf("%+v", a)
		}
		if !a.Undo.Deletes() {
			t.Error("deleted rows are not mentioned")
		}
		second := dump("undo_t")
		// A second save, then both are taken back in turn.
		b := save("undo_t", nil, rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{v("id", "3"), v("code", "satu"), v("txt", "baru")}, Set: []rowedit.Value{null("txt"), v("at", "2026-02-03 04:05:06.5")}})
		if err := back(b); err != nil {
			t.Fatalf("%+v", err)
		}
		if got := dump("undo_t"); got != second {
			t.Errorf("after the second undo:\n%s\nwant\n%s", got, second)
		}
		if err := back(a); err != nil {
			t.Fatalf("%+v", err)
		}
		if got := dump("undo_t"); got != first {
			t.Errorf("after the undo:\n%s\nwant\n%s", got, first)
		}
		if err := back(a); err == nil {
			t.Error("the same save was taken back twice")
		}
		if got := dump("undo_t"); got != first {
			t.Error("a refused undo changed the table")
		}

		// Somebody changed the row since: refused, and nothing of it is stored.
		a = save("undo_t", nil,
			rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{v("id", "2"), null("big")}, Set: []rowedit.Value{v("big", "5")}},
			rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{v("id", "3"), null("big")}, Set: []rowedit.Value{v("big", "5")}})
		r.ok("t", "UPDATE undo_t SET big = 6 WHERE id = 2")
		third := dump("undo_t")
		if err := back(a); err == nil || domain.AsError(err).Code != domain.CodeConflict {
			t.Errorf("%v", err)
		}
		if dump("undo_t") != third {
			t.Error("a refused undo changed the table")
		}
		// A column that the save did not touch may have changed.
		r.ok("t", "UPDATE undo_t SET big = 5, f = 2 WHERE id = 2")
		if err := back(a); err != nil {
			t.Errorf("%v", err)
		}
		if got := r.val("t", "SELECT COUNT(big) FROM undo_t WHERE id IN (2, 3)") + r.val("t", "SELECT COUNT(*) FROM undo_t WHERE id = 2 AND f = 2"); got != "01" {
			t.Errorf("a later change by others: %s", got)
		}
		// A new row that somebody filled in further stays.
		a = save("undo_t", nil, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("code", "baru")}})
		r.ok("t", "UPDATE undo_t SET big = 1 WHERE code = 'baru'")
		if err := back(a); err == nil || domain.AsError(err).Code != domain.CodeConflict {
			t.Errorf("%v", err)
		}

		// A key chosen by the user, a new key value and a NULL in the key.
		r.ok("t", "CREATE TABLE undo_nokey (a INT NULL, b VARCHAR(20) NULL, f "+r.pick("FLOAT", "DOUBLE")+" NULL)")
		if a = save("undo_nokey", nil, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("a", "1")}}); a.Undo != nil || a.Why == "" {
			t.Errorf("a row without key can be found again: %+v", a)
		}
		r.ok("t", "INSERT INTO undo_nokey (a, b, f) VALUES (NULL, 'x', 0.1), (2, 'y', NULL)")
		first = dump("undo_nokey")
		a = save("undo_nokey", []string{"a"},
			rowedit.Change{Kind: rowedit.Update, Original: []rowedit.Value{null("a"), v("b", "x")}, Set: []rowedit.Value{v("a", "7"), v("b", "X")}},
			rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{v("a", "2"), v("b", "y")}},
			rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("a", "8")}})
		if err := back(a); err != nil {
			t.Fatalf("%+v", err)
		}
		if got := dump("undo_nokey"); got != first {
			t.Errorf("after the undo:\n%s\nwant\n%s", got, first)
		}

		// A key filled in by the server without a number cannot be read back.
		r.ok("t", "CREATE TABLE undo_auto (id "+r.pick("UNIQUEIDENTIFIER NOT NULL DEFAULT NEWID()", "INT NOT NULL DEFAULT 5")+" PRIMARY KEY, a INT NULL)")
		if a = save("undo_auto", nil, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("a", "1")}}); a.Undo != nil || a.Why == "" {
			t.Errorf("%+v", a)
		}

		// A trigger that writes numbered rows elsewhere must not confuse the number.
		r.ok("t", "CREATE TABLE undo_log (id INT "+r.pick("IDENTITY(1000, 1)", "AUTO_INCREMENT")+" PRIMARY KEY, what VARCHAR(20))"+r.pick("", " AUTO_INCREMENT = 1000"))
		r.run("t", "DROP TRIGGER IF EXISTS undo_tr")
		r.ok("t", r.pick("CREATE TRIGGER undo_tr ON undo_t AFTER INSERT AS BEGIN SET NOCOUNT ON; INSERT INTO undo_log (what) SELECT code FROM inserted; SELECT 4711 AS noise; END",
			"CREATE TRIGGER undo_tr AFTER INSERT ON undo_t FOR EACH ROW INSERT INTO undo_log (what) VALUES (NEW.code)"))
		first = dump("undo_t")
		a = save("undo_t", nil, rowedit.Change{Kind: rowedit.Insert, Set: []rowedit.Value{v("code", "pakai trigger")}})
		if err := back(a); err != nil || dump("undo_t") != first {
			t.Errorf("%v", err)
		}
		r.ok("t", "DROP TRIGGER undo_tr")

		// A value too large to keep: the save works, taking back is not offered.
		r.ok("t", "UPDATE undo_t SET txt = "+r.pick("REPLICATE(CONVERT(nvarchar(max), N'x'), 7000000)", "REPEAT('x', 4000000), bin = REPEAT('y', 4000000)")+" WHERE id IN (2, 3, 4)")
		var gone []rowedit.Change
		for _, id := range []string{"2", "3", "4"} {
			gone = append(gone, rowedit.Change{Kind: rowedit.Delete, Original: []rowedit.Value{v("id", id)}})
		}
		if a = save("undo_t", nil, gone...); a.Undo != nil || !strings.Contains(a.Why, "terlalu besar") {
			t.Errorf("%v", a.Why)
		}

		rel, err := r.meta.Relations(ctx, r.p.ID, "dbn_test", true)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, x := range rel.Items {
			if x.From == ref("undo_child") {
				found = x.To == ref("undo_t") && x.OnDelete == "CASCADE" && strings.Join(x.Columns, ",") == "undo_id" && strings.Join(x.RefColumns, ",") == "id"
			}
		}
		if !found {
			t.Errorf("%+v", rel)
		}
	})
}
