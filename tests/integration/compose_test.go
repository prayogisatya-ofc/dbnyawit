package integration

import (
	"context"
	"slices"
	"strings"
	"testing"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/compose"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/tabledata"
)

// What the query builder writes must run as it is and return the right rows.
func TestComposedQueries(t *testing.T) {
	every(t, func(t *testing.T, r *rig) {
		ctx := context.Background()
		for _, n := range []string{"rakit_items", "rakit_orders", "rakit_people", "`rakit group`", "[rakit group]"} {
			r.run("t", "DROP TABLE IF EXISTS "+n)
		}
		r.ok("t", "CREATE TABLE rakit_people (id INT PRIMARY KEY, name "+r.pick("NVARCHAR", "VARCHAR")+"(50) NULL, boss_id INT NULL, born "+r.pick("DATETIME2", "DATETIME")+" NULL, note "+r.pick("NTEXT", "TEXT")+" NULL, "+r.pick("active BIT", "active TINYINT(1)")+" NULL, raw VARBINARY(10) NULL, CONSTRAINT fk_rakit_boss FOREIGN KEY (boss_id) REFERENCES rakit_people (id))")
		r.ok("t", "CREATE TABLE rakit_orders (id INT PRIMARY KEY, person_id INT NULL, total DECIMAL(12,2) NOT NULL, qty INT NOT NULL, CONSTRAINT fk_rakit_person FOREIGN KEY (person_id) REFERENCES rakit_people (id))")
		r.ok("t", "CREATE TABLE rakit_items (order_id INT NOT NULL, line INT NOT NULL, item VARCHAR(20) NOT NULL, PRIMARY KEY (order_id, line), CONSTRAINT fk_rakit_order FOREIGN KEY (order_id) REFERENCES rakit_orders (id))")
		r.ok("t", r.pick("CREATE TABLE [rakit group] ([order] INT PRIMARY KEY, [a]]b] INT NULL)", "CREATE TABLE `rakit group` (`order` INT PRIMARY KEY, `a``b` INT NULL)"))
		r.ok("t", "INSERT INTO rakit_people (id, name, boss_id, born, note, active, raw) VALUES (1, "+r.pick("N", "")+"'Ani 50%', NULL, '2026-01-01 00:00:00', 'x', 1, 0x01FF), (2, "+r.pick("N'O''Brien \\ 漢'", "'O''Brien \\\\ 漢'")+", 1, '2026-01-02 10:00:00', 'y', 0, NULL), (3, 'Cici', 1, NULL, NULL, NULL, NULL)")
		r.ok("t", "INSERT INTO rakit_orders VALUES (10, 1, 100, 1), (11, 1, 50.5, 2), (12, 2, 7, 4), (13, NULL, 1, 1)")
		r.ok("t", "INSERT INTO rakit_items VALUES (10, 1, 'a'), (10, 2, 'b'), (11, 1, 'a')")
		c, _ := r.mgr.Get(r.p.ID)
		ref := func(n string) domain.ObjectRef {
			return domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: n, Kind: domain.ObjTable}
		}
		build := func(s compose.Spec) (compose.Result, error) {
			s.Database = "dbn_test"
			var st []*domain.Structure
			for _, x := range s.Tables {
				v, err := r.meta.Structure(ctx, r.p.ID, x.Ref, false)
				if err != nil {
					t.Fatal(err)
				}
				st = append(st, v)
			}
			return compose.Build(c.Adapter, s, st)
		}
		check := func(s compose.Spec, want string, notes int) string {
			t.Helper()
			res, err := build(s)
			if err != nil {
				t.Errorf("%v", err)
				return ""
			}
			if len(res.Notes) != notes {
				t.Errorf("%s\nnotes: %q", res.SQL, res.Notes)
			}
			sel := r.ok("t", res.SQL)
			j, _ := r.exec.Job(sel.ID)
			p, err := j.ReadPage(0, 0, 100)
			if err != nil {
				t.Errorf("%v\n%s", err, res.SQL)
				return ""
			}
			var rows []string
			for _, row := range p.Rows {
				var x []string
				for _, v := range row {
					if v.Null {
						x = append(x, "NULL")
					} else {
						x = append(x, strings.TrimSuffix(strings.TrimRight(v.Text, "0"), "."))
					}
				}
				rows = append(rows, strings.Join(x, ","))
			}
			if got := strings.Join(rows, " "); want != "*" && got != want {
				t.Errorf("%s\ngot  %s\nwant %s", res.SQL, got, want)
			}
			return res.SQL
		}
		people, orders, items := compose.Table{Ref: ref("rakit_people")}, compose.Table{Ref: ref("rakit_orders")}, compose.Table{Ref: ref("rakit_items")}
		join := func(x compose.Table, left int, keep bool, l, rr string) compose.Table {
			x.Left, x.Keep, x.On = left, keep, []compose.Pair{{Left: l, Right: rr}}
			return x
		}
		filter := func(i int, col string, op tabledata.Op, v ...string) compose.Filter {
			v = append(v, "", "")
			return compose.Filter{Table: i, Filter: tabledata.Filter{Column: col, Op: op, Value: v[0], Value2: v[1]}}
		}
		id := []compose.Pick{{Table: 0, Column: "id"}}

		// Kept and dropped rows; the parent of an order is one row, so nothing doubles.
		op := []compose.Table{orders, join(people, 0, true, "person_id", "id")}
		cols := []compose.Pick{{Table: 0, Column: "id"}, {Table: 1, Column: "id"}}
		check(compose.Spec{Tables: op, Picks: cols, Sort: 0, Limit: 100}, "1,1 11,1 12,2 13,NULL", 0)
		op[1].Keep = false
		check(compose.Spec{Tables: op, Picks: cols, Sort: 0, Desc: true}, "12,2 11,1 1,1", 0)
		check(compose.Spec{Tables: op, Picks: cols, Sort: 0, Desc: true, Limit: 1}, "12,2", 0)
		// No columns ticked, and the same table twice.
		check(compose.Spec{Tables: []compose.Table{people, join(people, 0, true, "boss_id", "id")}, Sort: -1}, "*", 0)
		check(compose.Spec{Tables: []compose.Table{people, join(people, 0, true, "boss_id", "id")}, Picks: []compose.Pick{{Table: 0, Column: "id"}, {Table: 1, Column: "id"}}, Sort: 0}, "1,NULL 2,1 3,1", 0)
		// Three levels; the inner join after a left join and the filter on it are pointed out.
		all := []compose.Table{people, join(orders, 0, true, "id", "person_id"), join(items, 1, false, "id", "order_id")}
		check(compose.Spec{Tables: all, Picks: []compose.Pick{{Table: 0, Column: "id"}, {Table: 2, Column: "item"}}, Filters: []compose.Filter{filter(2, "item", tabledata.Eq, "a"), filter(1, "id", tabledata.Lt, "11")}, Sort: 0}, "1,a", 3)
		// Totals. With the items joined, order 10 counts twice, and that is said.
		sum := []compose.Pick{{Table: 0, Column: "id"}, {Table: 1, Column: "total", Agg: "sum"}, {Table: 1, Column: "id", Agg: "count"}, {Table: 1, Column: "qty", Agg: "avg"}, {Table: 1, Column: "qty", Agg: "max"}, {Table: 0, Column: "note", Agg: "min"}}
		check(compose.Spec{Tables: all[:2], Picks: sum, Sort: 1, Desc: true}, "1,150.5,2,1.5,2,x 2,7,1,4,4,y 3,NULL,,NULL,NULL,NULL", 0)
		doubled := []compose.Table{people, join(orders, 0, true, "id", "person_id"), join(items, 1, true, "id", "order_id")}
		check(compose.Spec{Tables: doubled, Picks: sum[:2], Sort: 0}, "1,250.5 2,7 3,NULL", 1)
		check(compose.Spec{Tables: doubled, Picks: []compose.Pick{{Table: 0, Column: "id"}, {Table: 2, Column: "line", Agg: "count"}}, Sort: 0}, "1,3 2, 3,", 0)
		// A long text column in a grouped query.
		check(compose.Spec{Tables: all[:2], Picks: []compose.Pick{{Table: 0, Column: "note"}, {Table: 1, Column: "id", Agg: "count"}}, Sort: 0, Desc: true}, "y,1 x,2 NULL,", 0)

		// Every filter with the values people type.
		for _, x := range []struct {
			f    compose.Filter
			want string
		}{
			{filter(0, "name", tabledata.Eq, `O'Brien \ 漢`), "2"}, {filter(0, "name", tabledata.Contains, "50%"), "1"}, {filter(0, "name", tabledata.Contains, "0_"), ""},
			{filter(0, "name", tabledata.Contains, `\ 漢`), "2"}, {filter(0, "name", tabledata.Contains, "[a-z]"), ""}, {filter(0, "name", tabledata.Ne, "Cici'; DROP TABLE rakit_items; --"), "1 2 3"},
			{filter(0, "born", tabledata.Between, "2026-01-01", "2026-01-02 09:59:59"), "1"}, {filter(0, "born", tabledata.Gt, " 2026-01-01 "), "2"}, {filter(0, "born", tabledata.Contains, "2026"), "1 2"},
			{filter(0, "born", tabledata.IsNull), "3"}, {filter(0, "note", tabledata.NotNull), "1 2"}, {filter(0, "note", tabledata.Eq, "y"), "2"},
			{filter(0, "active", tabledata.Eq, r.pick("true", "1")), "1"}, {filter(0, "raw", tabledata.Eq, "0x01ff"), "1"}, {filter(0, "id", tabledata.Ge, " 2 "), "2 3"}, {filter(0, "id", tabledata.Le, "-1"), ""},
		} {
			check(compose.Spec{Tables: []compose.Table{people}, Picks: id, Filters: []compose.Filter{x.f}, Sort: 0}, x.want, 0)
		}
		for _, f := range []compose.Filter{filter(0, "id", tabledata.Eq, "1 OR 1=1"), filter(0, "id", tabledata.Eq, ""), filter(0, "raw", tabledata.Eq, "zz"), filter(0, "nope", tabledata.Eq, "1"), filter(4, "id", tabledata.Eq, "1"), filter(0, "born", tabledata.Eq, ""), filter(0, "id", "odd", "1")} {
			if res, err := build(compose.Spec{Tables: []compose.Table{people}, Picks: id, Filters: []compose.Filter{f}}); err == nil {
				t.Errorf("%+v was accepted: %s", f, res.SQL)
			}
		}
		if _, err := build(compose.Spec{Tables: []compose.Table{people}, Picks: []compose.Pick{{Table: 0, Column: "name", Agg: "sum"}}}); err == nil {
			t.Error("names were added up")
		}
		// Names that need quotes.
		if q := check(compose.Spec{Tables: []compose.Table{{Ref: ref("rakit group")}}, Picks: []compose.Pick{{Table: 0, Column: "order"}, {Table: 0, Column: r.pick("a]b", "a`b"), Agg: "sum"}}, Sort: 1}, "", 0); !strings.Contains(q, r.pick("dbo.[rakit group] AS rg", "FROM `rakit group` AS rg")) {
			t.Error(q)
		}

		// Completion after JOIN, from both sides of a foreign key and to itself.
		rel, err := r.meta.Relations(ctx, r.p.ID, "dbn_test", true)
		if err != nil {
			t.Fatal(err)
		}
		opts, err := compose.Joins(c.Adapter, "dbn_test", rel.Items, []compose.Used{{Name: "RAKIT_orders", Alias: "ro"}, {Name: "rakit_people"}})
		var texts []string
		for _, o := range opts {
			texts = append(texts, o.Text)
		}
		for _, want := range []string{"rakit_people rp ON rp.id = ro.person_id", "rakit_items ri ON ri.order_id = ro.id", "rakit_people rp ON rp.boss_id = rakit_people.id", "rakit_orders ro2 ON ro2.person_id = rakit_people.id"} {
			if err != nil || !slices.Contains(texts, want) {
				t.Errorf("no %q in %q %v", want, texts, err)
			}
		}
		if len(texts) != 5 {
			t.Errorf("%q", texts)
		}
		r.ok("t", "SELECT COUNT(*) FROM rakit_orders ro JOIN "+texts[0])
	})
}

// Tables of two databases on one server, whose text columns do not compare as they are.
func TestComposeAcrossDatabases(t *testing.T) {
	every(t, func(t *testing.T, r *rig) {
		ctx := context.Background()
		other := "dbn kebun"
		r.run("t", r.pick("DROP DATABASE IF EXISTS [dbn kebun]", "DROP DATABASE IF EXISTS `dbn kebun`"))
		r.ok("t", r.pick("CREATE DATABASE [dbn kebun] COLLATE Latin1_General_BIN2", "CREATE DATABASE `dbn kebun` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"))
		defer r.run("t", r.pick("DROP DATABASE IF EXISTS [dbn kebun]", "DROP DATABASE IF EXISTS `dbn kebun`"))
		in := func(n string) string { return r.pick("[dbn kebun].dbo."+n, "`dbn kebun`."+n) }
		r.run("t", r.pick("DROP TABLE IF EXISTS lintas", "DROP TABLE IF EXISTS `dbn kebun`.lintas_harga, lintas"))
		r.ok("t", "CREATE TABLE lintas (id INT PRIMARY KEY, kode VARCHAR(20)"+r.pick(" COLLATE Latin1_General_CI_AS", " CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci")+", latin VARCHAR(20)"+r.pick("", " CHARACTER SET latin1")+")")
		r.ok("t", "CREATE TABLE "+in("lintas")+" (id INT PRIMARY KEY, kode VARCHAR(20) NULL)")
		r.ok("t", "INSERT INTO lintas VALUES (1, 'a', 'a'), (2, 'b', 'b'), (3, 'c', 'c')")
		r.ok("t", "INSERT INTO "+in("lintas")+" VALUES (10, 'a'), (20, 'b')")
		c, _ := r.mgr.Get(r.p.ID)
		build := func(col string, home string) compose.Result {
			t.Helper()
			ref := func(db string) domain.ObjectRef {
				return domain.ObjectRef{Database: db, Schema: r.pick("dbo", ""), Name: "lintas", Kind: domain.ObjTable}
			}
			s := compose.Spec{Database: home, Tables: []compose.Table{{Ref: ref("dbn_test")}, {Ref: ref(other), On: []compose.Pair{{Left: col, Right: "kode"}}, Keep: true}},
				Picks: []compose.Pick{{Table: 0, Column: "id"}, {Table: 1, Column: "id"}, {Table: 1, Column: "kode"}}, Sort: 0}
			var st []*domain.Structure
			for _, x := range s.Tables {
				v, err := r.meta.Structure(ctx, r.p.ID, x.Ref, true)
				if err != nil {
					t.Fatal(err)
				}
				st = append(st, v)
			}
			res, err := compose.Build(c.Adapter, s, st)
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		for _, col := range []string{"kode", "latin"} {
			res := build(col, "dbn_test")
			if !strings.Contains(res.SQL, "FROM "+r.pick("dbo.", "")+"lintas AS l\n") || !strings.Contains(res.SQL, "JOIN "+in("lintas")+" AS l2") || !strings.Contains(res.SQL, "l2.id AS lintas_id_2") {
				t.Error(res.SQL)
			}
			if col == "kode" && (len(res.Notes) != 1 || !strings.Contains(res.SQL, "COLLATE")) {
				t.Errorf("%s %q", res.SQL, res.Notes)
			}
			s := r.ok("t", res.SQL)
			j, _ := r.exec.Job(s.ID)
			p, err := j.ReadPage(0, 0, 10)
			if err != nil || len(p.Rows) != 3 || p.Rows[0][1].Text != "10" || p.Rows[1][2].Text != "b" || !p.Rows[2][1].Null {
				t.Errorf("%s\n%v %v", res.SQL, p.Rows, err)
			}
		}
		// Seen from the other database, the names turn around.
		if res := build("kode", other); !strings.Contains(res.SQL, "FROM "+r.pick("dbn_test.dbo.lintas", "dbn_test.lintas")+" AS l\n") || strings.Contains(res.SQL, "kebun") {
			t.Error(res.SQL)
		}
		if r.p.Engine != domain.SQLServer { // MySQL has foreign keys between databases
			r.ok("t", "CREATE TABLE "+in("lintas_harga")+" (id INT PRIMARY KEY, lintas_id INT, FOREIGN KEY (lintas_id) REFERENCES dbn_test.lintas (id))")
			defer r.run("t", "DROP TABLE IF EXISTS lintas")
			for _, db := range []string{other, "dbn_test"} {
				l, err := r.meta.Relations(ctx, r.p.ID, db, true)
				if err != nil || !slices.ContainsFunc(l.Items, func(x domain.Relation) bool {
					return x.From.Database == other && x.To.Database == "dbn_test" && x.To.Name == "lintas"
				}) {
					t.Errorf("%s: %v %v", db, l.Items, err)
				}
			}
			r.run("t", "DROP TABLE "+in("lintas_harga"))
		}
	})
}

// A name left without quotes must work as table, alias and column name.
func TestNamesNeedNoQuotes(t *testing.T) {
	every(t, func(t *testing.T, r *rig) {
		c, _ := r.mgr.Get(r.p.ID)
		words := map[string]bool{"offset": true, "rownum": true, "external": true, "status": true, "user_name": true, "label": true, "nomor": true, "value": true, "count": true, "date": true, "system_time": true}
		if r.p.Engine != domain.SQLServer {
			rows, err := c.DB.Query("SELECT WORD FROM information_schema.KEYWORDS")
			for err == nil && rows.Next() {
				var w string
				if err := rows.Scan(&w); err != nil {
					t.Fatal(err)
				}
				words[strings.ToLower(w)] = true
			}
		} else { // SQL Server has no list, so try the words of its system objects
			rows, err := c.DB.Query("SELECT DISTINCT TOP (3000) LOWER(name) FROM sys.all_columns UNION SELECT LOWER(name) FROM sys.types")
			for err == nil && rows.Next() {
				var w string
				if err := rows.Scan(&w); err != nil {
					t.Fatal(err)
				}
				words[w] = true
			}
		}
		n := 0
		for w := range words {
			q, err := adapter.Name(c.Adapter, w)
			if err != nil || q != w {
				continue
			}
			n++
			if rows, err := c.DB.Query("SELECT " + w + "." + w + ", 2 AS " + w + " FROM (SELECT 1 AS " + w + ") AS " + w + " WHERE " + w + "." + w + " = 1"); err != nil {
				t.Errorf("%s: %v", w, err)
			} else {
				_ = rows.Close()
			}
		}
		t.Logf("%d names tried", n)
	})
}

// Every explained number must exist, and common mistakes must get their explanation.
func TestExplainedErrors(t *testing.T) {
	every(t, func(t *testing.T, r *rig) {
		c, _ := r.mgr.Get(r.p.ID)
		q := r.pick("SELECT message_id FROM sys.messages WHERE language_id = 1033", "SELECT ERROR_NUMBER FROM performance_schema.events_errors_summary_global_by_error WHERE ERROR_NUMBER IS NOT NULL")
		if rows, err := c.DB.Query(q); err == nil && r.p.Engine != domain.MariaDB {
			known := map[int]bool{1969: true, 4025: true} // MariaDB
			for rows.Next() {
				var n int
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				known[n] = true
			}
			for _, n := range adapter.ExplainedCodes(r.p.Engine.Dialect()) {
				if !known[n] && !(r.p.ID == "mssql2017" && n == 2628) {
					t.Errorf("%d is not an error of this server", n)
				}
			}
		} else if r.p.Engine == domain.SQLServer {
			t.Error(err)
		}
		r.run("t", "DROP TABLE IF EXISTS jelas_child")
		r.run("t", "DROP TABLE IF EXISTS jelas")
		r.ok("t", "CREATE TABLE jelas (id INT PRIMARY KEY, n VARCHAR(3) NOT NULL, d DATE NULL)")
		r.ok("t", "CREATE TABLE jelas_child (id INT PRIMARY KEY, j INT NOT NULL, CONSTRAINT fk_jelas FOREIGN KEY (j) REFERENCES jelas (id))")
		r.ok("t", "INSERT INTO jelas VALUES (1, 'a', NULL)")
		r.ok("t", "INSERT INTO jelas_child VALUES (1, 1)")
		for sql, want := range map[string]string{
			"SELEC 1": "salah", "SELECT nama FROM jelas": "nama kolom", "SELECT * FROM jelass": "tidak ketemu", "SELECT id FROM jelas a JOIN jelas_child b ON a.id = b.j": "lebih dari satu tabel",
			"INSERT INTO jelas VALUES (1, 'b', NULL)": "sudah dipakai baris lain", "INSERT INTO jelas VALUES (2, NULL, NULL)": "wajib diisi", "INSERT INTO jelas VALUES (2, 'abcd', NULL)": "lebih panjang",
			"INSERT INTO jelas VALUES (2, 'b', '2026-99-99')": "2026-12-31", "INSERT INTO jelas VALUES (2, 'b')": "jumlah kolom", "DELETE FROM jelas WHERE id = 1": "masih",
			"INSERT INTO jelas_child VALUES (2, 77)": "belum ada", "SELECT n, COUNT(*) FROM jelas": "GROUP BY", "SELECT id FROM jelas WHERE COUNT(*) > 1": "HAVING", "SELECT 1 UNION SELECT 1, 2": "UNION",
			"SELECT (SELECT 1 UNION SELECT 2)": "lebih dari satu baris", "CREATE TABLE jelas (id INT)": "sudah dipakai", "DROP TABLE jelas_tidak_ada": "tidak ketemu",
		} {
			s := r.run("t", sql)
			if s.Error == nil {
				if strings.HasPrefix(sql, "SELECT n, COUNT") && r.p.Engine == domain.MariaDB {
					continue // allowed there
				}
				t.Errorf("%s worked", sql)
			} else if !strings.Contains(s.Error.Help, want) {
				t.Errorf("%s: %d %s\n%q", sql, s.Error.EngineCode, s.Error.Message, s.Error.Help)
			}
		}
	})
}
