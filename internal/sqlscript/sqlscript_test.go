package sqlscript

import (
	"strings"
	"testing"

	"dbnyawit/internal/domain"
)

const (
	my = domain.DialectMySQL
	ms = domain.DialectTSQL
)

func texts(t *testing.T, src string, d domain.Dialect) []string {
	t.Helper()
	u, err := Split(src, d)
	if err != nil {
		t.Fatalf("Split(%q): %v", src, err)
	}
	var out []string
	for _, x := range u {
		if src[x.Start:x.End] != x.Text {
			t.Fatalf("unit is not a slice of the source: %q", x.Text)
		}
		if want := strings.Count(src[:x.Start], "\n") + 1; x.Line != want {
			t.Fatalf("%q: line %d, want %d", x.Text, x.Line, want)
		}
		out = append(out, x.Text)
	}
	return out
}

func TestSplitGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		d    domain.Dialect
		src  string
		want []string
	}{
		{"semicolon in string and comments", my, "SELECT 'a;b', \"c;d\", `e;f`; -- x;y\n# z;\nSELECT /* ; */ 2;",
			[]string{"SELECT 'a;b', \"c;d\", `e;f`", "SELECT /* ; */ 2"}},
		{"escapes", my, `SELECT 'it\'s;', 'it''s;', '\\'; SELECT 2`, []string{`SELECT 'it\'s;', 'it''s;', '\\'`, "SELECT 2"}},
		{"backslash is literal in backticks", my, "SELECT `a\\`; SELECT 2", []string{"SELECT `a\\`", "SELECT 2"}},
		{"double dash needs a space", my, "SELECT 5--1; SELECT 2", []string{"SELECT 5--1", "SELECT 2"}},
		{"delimiter", my, "DELIMITER $$\nCREATE PROCEDURE p()\nBEGIN\n  SELECT 1; SELECT '$$';\nEND$$\nDELIMITER ;\nCALL p();",
			[]string{"CREATE PROCEDURE p()\nBEGIN\n  SELECT 1; SELECT '$$';\nEND", "CALL p()"}},
		{"delimiter //", my, "delimiter //\nselect 1;select 2//\nselect 3 //\n", []string{"select 1;select 2", "select 3"}},
		{"delimiter in a comment", my, "DELIMITER $$\nSELECT 1 /* $$ */ $$\nDELIMITER ;\nSELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"delimiter as column", my, "SELECT\ndelimiter FROM t;", []string{"SELECT\ndelimiter FROM t"}},
		{"executable comment is kept", my, "/*!40101 SET NAMES utf8 */;SELECT 1", []string{"/*!40101 SET NAMES utf8 */", "SELECT 1"}},
		{"crlf", my, "SELECT 1;\r\nSELECT 2;\r\n", []string{"SELECT 1", "SELECT 2"}},
		{"empty", my, " ;; -- nothing\n", nil},
		{"unicode", my, "SELECT 'héé 🌴;'; SELECT 'ス'", []string{"SELECT 'héé 🌴;'", "SELECT 'ス'"}},
		{"single statement routine", my, "CREATE TRIGGER x BEFORE INSERT ON t FOR EACH ROW SET NEW.a = 1; SELECT 1",
			[]string{"CREATE TRIGGER x BEFORE INSERT ON t FOR EACH ROW SET NEW.a = 1", "SELECT 1"}},

		{"go", ms, "SELECT 1; SELECT 2\nGO\nSELECT 3\ngo\n", []string{"SELECT 1; SELECT 2", "SELECT 3"}},
		{"go in string, comment, bracket", ms, "SELECT '\nGO\n' AS [a\nGO\n]\n/*\nGO\n/* nested\nGO */\n*/\nGO -- end\nSELECT 2",
			[]string{"SELECT '\nGO\n' AS [a\nGO\n]", "SELECT 2"}},
		{"go inside a line", ms, "SELECT 1 AS go\nGO\nSELECT 2", []string{"SELECT 1 AS go", "SELECT 2"}},
		{"go prefix word", ms, "SELECT 1\nGOTO x\n", []string{"SELECT 1\nGOTO x"}},
		{"bracket escape", ms, "SELECT [a]]b'] \nGO\nSELECT 2", []string{"SELECT [a]]b']", "SELECT 2"}},
		{"backslash is literal", ms, "SELECT 'c:\\'\nGO\nSELECT 2", []string{"SELECT 'c:\\'", "SELECT 2"}},
		{"bom", ms, "\uFEFFSELECT 1\r\nGO\r\nSELECT 2", []string{"SELECT 1", "SELECT 2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := texts(t, c.src, c.d)
			if strings.Join(got, "¦") != strings.Join(c.want, "¦") {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestSplitRejectsAmbiguity(t *testing.T) {
	for _, c := range []struct {
		d    domain.Dialect
		src  string
		line int
	}{
		{my, "SELECT 1;\nSELECT 'oops;\nDELETE FROM t;", 2},
		{my, "SELECT 1; /* open", 1},
		{my, "\nCREATE PROCEDURE p() BEGIN DELETE FROM a; DELETE FROM b; END;", 2},
		{ms, "SELECT 1\nGO\nSELECT 'open\nGO\n", 3},
		{ms, "SELECT 1\nGO 5000", 2},
		{ms, "SELECT 1\nGO now", 2},
		{ms, "SELECT 1\nGO 0", 2},
	} {
		u, err := Split(c.src, c.d)
		if err == nil {
			t.Errorf("%q: expected an error, got %q", c.src, u)
			continue
		}
		if e := domain.AsError(err); e.Line != c.line || e.Code != domain.CodeValidation {
			t.Errorf("%q: %+v, want line %d", c.src, e, c.line)
		}
	}
}

func TestGoCount(t *testing.T) {
	u, err := Split("INSERT t DEFAULT VALUES\nGO 3\nSELECT 1", ms)
	if err != nil || len(u) != 2 || u[0].Repeat != 3 || u[1].Repeat != 1 {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestLocate(t *testing.T) {
	// ¦ marks the cursor.
	for _, c := range []struct {
		d         domain.Dialect
		src, want string // empty want = must refuse
	}{
		{my, "SELECT 1; SEL¦ECT 2; SELECT 3", "SELECT 2"},
		{my, "SELECT 1;¦\nSELECT 2", "SELECT 1"},
		{my, "SELECT 1;\n¦SELECT 2", "SELECT 2"},
		{my, "SELECT 1;\n\n¦", "SELECT 1"},
		{my, "SELECT ';¦'; SELECT 2", "SELECT ';'"},
		{ms, "SELECT 1; SEL¦ECT 2;", "SELECT 2"},
		{ms, "SELECT 1\nGO\nSEL¦ECT 2", "SELECT 2"},
		{ms, "INSERT INTO a SELECT * FROM b; ¦UPDATE a SET x = 1", "UPDATE a SET x = 1"},
		{ms, "WITH c AS (SELECT 1 x) SELECT * FROM c¦; SELECT 2", "WITH c AS (SELECT 1 x) SELECT * FROM c"},
		{ms, "SELECT 1 UNION ALL SELECT 2¦; SELECT 3", "SELECT 1 UNION ALL SELECT 2"},
		{ms, "SELECT CASE WHEN 1=1 THEN 2 END¦; SELECT 3", "SELECT CASE WHEN 1=1 THEN 2 END"},
		{ms, "CREATE PROC p AS SELECT 1; DEL¦ETE FROM t", "CREATE PROC p AS SELECT 1; DELETE FROM t"},
		{ms, "SELECT a FROM t\nORDER BY a OFFSET 0 ROWS FETCH¦ NEXT 5 ROWS ONLY;\n", "SELECT a FROM t\nORDER BY a OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY;"},
		{ms, "OPEN c\nFETCH ¦NEXT FROM c", ""},
		{ms, "SELECT 1\nDELETE ¦FROM t", ""},
		{ms, "SELECT 1; SELECT 2\nDELETE ¦FROM t", ""},
		{ms, "IF 1=1 BEGIN SELECT 1; DELETE FROM t¦; END; SELECT 2", ""},
	} {
		cur := strings.Index(c.src, "¦")
		src := strings.Replace(c.src, "¦", "", 1)
		u, err := Locate(src, c.d, cur)
		if c.want == "" {
			if err == nil {
				t.Errorf("%q: expected refusal, got %q", c.src, u.Text)
			}
			continue
		}
		if err != nil || u.Text != c.want || src[u.Start:u.End] != u.Text {
			t.Errorf("%q: got %q %v", c.src, u.Text, err)
		}
	}
}

func TestReadOnlyGuard(t *testing.T) {
	allowed := map[domain.Dialect][]string{
		my: {"SELECT * FROM t", "select replace(a,'x','y'), insert('a',1,1,'b') from t", "(SELECT 1) UNION (SELECT 2)", "SHOW TABLES",
			"WITH c AS (SELECT 1) SELECT * FROM c", "EXPLAIN DELETE FROM t", "DESC t", "USE db", "SET @a = 1", "SET NAMES utf8mb4", "BEGIN", "ROLLBACK",
			"SELECT 'DELETE FROM t; DROP TABLE x'", "SELECT `into` FROM t", "START TRANSACTION READ ONLY", "SELECT 1;"},
		ms: {"SELECT * FROM t", "WITH c AS (SELECT 1 a) SELECT * FROM c", "SELECT [delete], 'DROP' FROM t", "SELECT a FROM t INNER MERGE JOIN b ON 1=1",
			"DECLARE @a int = 1; SELECT @a", "USE db", "SET NOCOUNT ON", "SELECT REPLACE('a','b','c')", "SELECT 1 -- DELETE FROM t", "BEGIN TRAN",
			"SELECT a FROM t ORDER BY a OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY;"},
	}
	denied := map[domain.Dialect][]string{
		my: {"DELETE FROM t", "INSERT INTO t VALUES (1)", "UPDATE t SET a=1", "REPLACE INTO t VALUES (1)", "DROP TABLE t", "CREATE TABLE t(a int)",
			"TRUNCATE t", "CALL p()", "SELECT 1 INTO OUTFILE '/tmp/x'", "SELECT * FROM t FOR UPDATE", "/*!50000 DELETE */ FROM t", "/*M! DELETE FROM t */",
			"SELECT 1 /*!, sleep(1) */", "WITH c AS (SELECT 1) DELETE FROM t", "EXPLAIN ANALYZE DELETE FROM t", "ANALYZE UPDATE t SET a=1", "SELECT 1; DELETE FROM t",
			"SET GLOBAL read_only = 0", "SET SESSION TRANSACTION READ WRITE", "SET @@session.transaction_read_only = 0", "SET tx_read_only=0",
			"START TRANSACTION READ WRITE", "LOAD DATA INFILE 'x' INTO TABLE t", "LOCK TABLES t WRITE", "PREPARE s FROM 'DELETE FROM t'", "EXECUTE s",
			"HANDLER t OPEN", "DO SLEEP(1)", "GRANT ALL ON *.* TO x", "KILL 5", "SET PASSWORD = 'x'", "SET STATEMENT max_statement_time=1 FOR DELETE FROM t", "SELECT 'x"},
		ms: {"DELETE FROM t", "SELECT 1 DELETE FROM t", "SELECT 1\nDROP TABLE t", "SELECT * INTO #x FROM t", "sp_who", "EXEC p", "EXECUTE('DROP TABLE t')",
			"IF 1=1 DELETE FROM t", "WITH c AS (SELECT * FROM t) DELETE FROM c", "SELECT * FROM (UPDATE t SET a=1 OUTPUT inserted.a) x", "SELECT NEXT VALUE FOR s",
			"SELECT * FROM OPENROWSET('a','b','DELETE')", "DBCC FREEPROCCACHE", "MERGE t USING s ON 1=1 WHEN MATCHED THEN DELETE;", "DISABLE TRIGGER x ON t",
			"BACKUP DATABASE x TO DISK='a'", "BEGIN TRAN DELETE FROM t", "RECEIVE * FROM q", "BULK INSERT t FROM 'x'", "SELECT 1; TRUNCATE TABLE t", "DECLARE @s nvarchar(9)='x'; EXEC(@s)"},
	}
	for d, list := range allowed {
		for _, s := range list {
			if i := Classify(s, d); !i.AllowedReadOnly() {
				t.Errorf("%s should allow %q: %+v", d, s, i)
			}
		}
	}
	for d, list := range denied {
		for _, s := range list {
			if i := Classify(s, d); i.AllowedReadOnly() {
				t.Errorf("%s must deny %q: %+v", d, s, i)
			}
		}
	}
}

func TestDestructive(t *testing.T) {
	yes := []string{"DROP TABLE t", "TRUNCATE TABLE t", "DELETE FROM t", "UPDATE t SET a = (SELECT 1 WHERE 1=1)", "ALTER TABLE t DROP COLUMN a"}
	no := []string{"DELETE FROM t WHERE id=1", "UPDATE t SET a=1 WHERE id=2", "SELECT 'DROP TABLE t'", "INSERT INTO t VALUES (1)", "ALTER TABLE t ADD a int"}
	for _, d := range []domain.Dialect{my, ms} {
		for _, s := range yes {
			if Classify(s, d).Destructive == "" {
				t.Errorf("%s: %q should need confirmation", d, s)
			}
		}
		for _, s := range no {
			if r := Classify(s, d).Destructive; r != "" {
				t.Errorf("%s: %q flagged: %s", d, s, r)
			}
		}
	}
	for s, want := range map[string]bool{
		"SELECT 1\nDELETE FROM t\nSELECT 2 WHERE 1=1":                  true,
		"CREATE TABLE a (b int REFERENCES t(b) ON DELETE CASCADE)":     false,
		"MERGE t USING s ON t.a=s.a WHEN MATCHED THEN UPDATE SET b=1;": false,
		"CREATE PROC p AS DELETE FROM t":                               false,
		"DELETE FROM t WHERE a=1; DROP TABLE x":                        true,
	} {
		if got := Classify(s, ms).Destructive != ""; got != want {
			t.Errorf("%q destructive=%v", s, got)
		}
	}
}

func TestSingleRead(t *testing.T) {
	if !Classify("SELECT * FROM t", ms).Single || Classify("SELECT 1; SELECT 2", ms).Single || Classify("SELECT 1 SELECT 2", ms).Single {
		t.Error("Single is wrong for T-SQL")
	}
}

func TestUTF16(t *testing.T) {
	s := "é🌴x"
	if b := UTF16ToByte(s, 3); s[b:] != "x" {
		t.Error(b)
	}
	if ByteToUTF16(s, len("é🌴")) != 3 {
		t.Error("ByteToUTF16")
	}
}

func FuzzSplit(f *testing.F) {
	f.Add("SELECT 'a;b'; DELIMITER $$\nx$$", true)
	f.Add("a\nGO 2\n[b]]", false)
	f.Fuzz(func(t *testing.T, s string, tsql bool) {
		d := my
		if tsql {
			d = ms
		}
		u, err := Split(s, d)
		if err != nil {
			return
		}
		last := 0
		for _, x := range u {
			if x.Start < last || x.End <= x.Start || s[x.Start:x.End] != x.Text {
				t.Fatalf("bad unit %+v in %q", x, s)
			}
			last = x.End
			Classify(x.Text, d)
		}
		_, _ = Locate(s, d, len(s)/2)
	})
}
