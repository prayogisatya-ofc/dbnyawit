// Package designer writes engine-native DDL for table changes. It only
// produces text: the statements are reviewed and run in a SQL tab, where the
// read-only guard, confirmations and error reporting apply.
package designer

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
)

type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default"` // SQL expression, empty for none
	Auto     bool   `json:"auto"`    // auto_increment or identity
	Key      bool   `json:"key"`     // part of the primary key, for new tables
}

type Op struct {
	// Kind: create-table, rename-table, drop-table, truncate-table, add-column,
	// change-column, rename-column, drop-column, add-index, drop-index,
	// add-primary-key, add-foreign-key, drop-foreign-key, add-check, create-database,
	// drop-database, create-schema, drop-schema
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	NewName    string   `json:"newName"`
	Columns    []Column `json:"columns"`
	Keys       []string `json:"keys"`
	Unique     bool     `json:"unique"`
	RefSchema  string   `json:"refSchema"`
	RefTable   string   `json:"refTable"`
	RefColumns []string `json:"refColumns"`
	OnDelete   string   `json:"onDelete"`
	OnUpdate   string   `json:"onUpdate"`
	Expression string   `json:"expression"`
}

var (
	typeShape = regexp.MustCompile(`(?i)^[a-z][a-z0-9_]*( [a-z]+)*( ?\(([^()';]|'([^']|'')*')*\))?( (unsigned|zerofill|with time zone))*$`)
	actions   = map[string]bool{"": true, "NO ACTION": true, "RESTRICT": true, "CASCADE": true, "SET NULL": true, "SET DEFAULT": true}
	// Options of an existing MySQL column that a rewritten definition would lose.
	extras = regexp.MustCompile(`(?i)\b(CHARACTER SET|COLLATE|ON UPDATE|GENERATED|INVISIBLE|SRID|CHECK|COLUMN_FORMAT|STORAGE)\b`)
)

func bad(f string, a ...any) error { return domain.NewError(domain.CodeValidation, f, a...) }

type gen struct {
	ctx context.Context
	c   *connection.Conn
	ref domain.ObjectRef
	ms  bool
	t   string // quoted table
}

func (g gen) q(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", bad("Enter a name")
	}
	return g.c.Adapter.QuoteIdentifier(name)
}

func (g gen) list(names []string) (string, error) {
	if len(names) == 0 {
		return "", bad("Choose at least one column")
	}
	out := make([]string, len(names))
	for i, n := range names {
		q, err := g.q(n)
		if err != nil {
			return "", err
		}
		out[i] = q
	}
	return strings.Join(out, ", "), nil
}

func text(s string) string { return "N'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (g gen) column(c Column, collation string) (string, error) {
	n, err := g.q(c.Name)
	if err != nil {
		return "", err
	}
	typ := strings.TrimSpace(c.Type)
	if !typeShape.MatchString(typ) {
		return "", bad("%s: %q is not a column type", c.Name, c.Type)
	}
	s := n + " " + typ
	if collation != "" {
		s += " COLLATE " + collation
	}
	if g.ms && c.Auto {
		s += " IDENTITY(1,1)"
	}
	if c.Nullable && !c.Key {
		s += " NULL"
	} else {
		s += " NOT NULL"
	}
	if d := strings.TrimSpace(c.Default); d != "" {
		if c.Auto {
			return "", bad("%s: an automatic number cannot have a default", c.Name)
		}
		s += " DEFAULT " + d
	}
	if !g.ms && c.Auto {
		s += " AUTO_INCREMENT"
	}
	return s, nil
}

// Generate returns the statements for one operation, in order.
func Generate(ctx context.Context, c *connection.Conn, ref domain.ObjectRef, op Op) ([]string, error) {
	g := gen{ctx: ctx, c: c, ref: ref, ms: c.Profile.Engine.Dialect() == domain.DialectTSQL}
	var out []string
	var err error
	switch op.Kind {
	case "create-database", "drop-database", "create-schema", "drop-schema":
		out, err = g.container(op)
	default:
		if g.t, err = c.Adapter.QuoteRef(ref); err != nil {
			return nil, err
		}
		if g.ms {
			out, err = g.tsql(op)
		} else {
			out, err = g.mysql(op)
		}
	}
	if err != nil {
		var d *domain.Error
		if errors.As(err, &d) {
			return nil, err
		}
		return nil, c.Adapter.MapError(err)
	}
	return out, nil
}

func (g gen) container(op Op) ([]string, error) {
	n, err := g.q(op.Name)
	if err != nil {
		return nil, err
	}
	switch op.Kind {
	case "create-database":
		if g.ms {
			return []string{"CREATE DATABASE " + n}, nil
		}
		return []string{"CREATE DATABASE " + n + " CHARACTER SET utf8mb4"}, nil
	case "drop-database":
		return []string{"DROP DATABASE " + n}, nil
	}
	if !g.ms {
		return nil, domain.NewError(domain.CodeUnsupported, "MySQL and MariaDB have no schemas inside a database")
	}
	db, err := g.q(g.ref.Database)
	if err != nil {
		return nil, err
	}
	verb := map[string]string{"create-schema": "CREATE SCHEMA ", "drop-schema": "DROP SCHEMA "}[op.Kind]
	return []string{"EXEC " + db + ".sys.sp_executesql " + text(verb+n)}, nil
}

// common covers the statements both dialects share.
func (g gen) common(op Op) ([]string, bool, error) {
	one := func(s string, err error) ([]string, bool, error) {
		if err != nil {
			return nil, true, err
		}
		return []string{s}, true, nil
	}
	switch op.Kind {
	case "create-table":
		if len(op.Columns) == 0 {
			return one("", bad("Add at least one column"))
		}
		var defs, keys []string
		seen := map[string]bool{}
		autos := 0
		for _, c := range op.Columns {
			d, err := g.column(c, "")
			if err != nil {
				return one("", err)
			}
			if k := strings.ToLower(c.Name); seen[k] {
				return one("", bad("The column name %s is used twice", c.Name))
			} else {
				seen[k] = true
			}
			if c.Auto {
				autos++
				if !g.ms && !c.Key {
					return one("", bad("%s: an AUTO_INCREMENT column must be part of the primary key", c.Name))
				}
			}
			defs = append(defs, "    "+d)
			if c.Key {
				keys = append(keys, c.Name)
			}
		}
		if autos > 1 {
			return one("", bad("Only one column can be an automatic number"))
		}
		if len(keys) > 0 {
			k, err := g.list(keys)
			if err != nil {
				return one("", err)
			}
			defs = append(defs, "    PRIMARY KEY ("+k+")")
		}
		return one("CREATE TABLE "+g.t+" (\n"+strings.Join(defs, ",\n")+"\n)", nil)
	case "drop-table":
		return one("DROP TABLE "+g.t, nil)
	case "truncate-table":
		return one("TRUNCATE TABLE "+g.t, nil)
	case "add-column":
		if len(op.Columns) != 1 {
			return one("", bad("Describe one column"))
		}
		d, err := g.column(op.Columns[0], "")
		if g.ms {
			return one("ALTER TABLE "+g.t+" ADD "+d, err)
		}
		return one("ALTER TABLE "+g.t+" ADD COLUMN "+d, err)
	case "add-index":
		n, err := g.q(op.Name)
		if err != nil {
			return one("", err)
		}
		cols, err := g.list(op.Keys)
		u := ""
		if op.Unique {
			u = "UNIQUE "
		}
		return one("CREATE "+u+"INDEX "+n+" ON "+g.t+" ("+cols+")", err)
	case "add-primary-key":
		n, err := g.q(op.Name)
		if err != nil {
			return one("", err)
		}
		cols, err := g.list(op.Keys)
		return one("ALTER TABLE "+g.t+" ADD CONSTRAINT "+n+" PRIMARY KEY ("+cols+")", err)
	case "add-check":
		n, err := g.q(op.Name)
		if err == nil && strings.TrimSpace(op.Expression) == "" {
			err = bad("Enter a condition")
		}
		return one("ALTER TABLE "+g.t+" ADD CONSTRAINT "+n+" CHECK ("+op.Expression+")", err)
	case "add-foreign-key":
		n, err := g.q(op.Name)
		if err != nil {
			return one("", err)
		}
		cols, err := g.list(op.Keys)
		if err != nil {
			return one("", err)
		}
		refs, err := g.list(op.RefColumns)
		if err != nil {
			return one("", err)
		}
		if len(op.Keys) != len(op.RefColumns) {
			return one("", bad("Both sides of a foreign key need the same number of columns"))
		}
		target, err := g.c.Adapter.QuoteRef(domain.ObjectRef{Database: g.ref.Database, Schema: op.RefSchema, Name: op.RefTable})
		if err != nil {
			return one("", err)
		}
		if g.ms { // a foreign key cannot name another database
			s, e1 := g.q(op.RefSchema)
			t, e2 := g.q(op.RefTable)
			if e1 != nil || e2 != nil {
				return one("", bad("Choose the referenced table"))
			}
			target = s + "." + t
		}
		s := "ALTER TABLE " + g.t + " ADD CONSTRAINT " + n + " FOREIGN KEY (" + cols + ") REFERENCES " + target + " (" + refs + ")"
		if !actions[op.OnDelete] || !actions[op.OnUpdate] || (g.ms && (op.OnDelete == "RESTRICT" || op.OnUpdate == "RESTRICT")) {
			return one("", bad("Unknown referential action"))
		}
		if op.OnDelete != "" {
			s += " ON DELETE " + op.OnDelete
		}
		if op.OnUpdate != "" {
			s += " ON UPDATE " + op.OnUpdate
		}
		return one(s, nil)
	}
	return nil, false, nil
}

// definition returns the text after the column name in SHOW CREATE TABLE.
func (g gen) definition(name string) (string, error) {
	ddl, _, err := g.c.Adapter.Definition(g.ctx, g.c.DB, g.ref)
	if err != nil {
		return "", err
	}
	q, err := g.q(name)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(ddl, "\n") {
		if d, ok := strings.CutPrefix(strings.TrimSpace(l), q+" "); ok {
			return strings.TrimSuffix(d, ","), nil
		}
	}
	return "", bad("Column %s does not exist any more; refresh the table", name)
}

func (g gen) mysql(op Op) ([]string, error) {
	if s, ok, err := g.common(op); ok {
		return s, err
	}
	alter := "ALTER TABLE " + g.t + " "
	switch op.Kind {
	case "rename-table":
		to := g.ref
		if to.Name = op.NewName; strings.TrimSpace(op.NewName) == "" {
			return nil, bad("Enter a name")
		}
		n, err := g.c.Adapter.QuoteRef(to)
		return []string{"RENAME TABLE " + g.t + " TO " + n}, err
	case "rename-column":
		// CHANGE with the definition as the server prints it keeps every option
		// and also works before MySQL 8.0 and MariaDB 10.5.
		d, err := g.definition(op.Name)
		if err != nil {
			return nil, err
		}
		a, _ := g.q(op.Name)
		b, err := g.q(op.NewName)
		return []string{alter + "CHANGE COLUMN " + a + " " + b + " " + d}, err
	case "change-column":
		if len(op.Columns) != 1 {
			return nil, bad("Describe one column")
		}
		c := op.Columns[0]
		d, err := g.definition(c.Name)
		if err != nil {
			return nil, err
		}
		comment := ""
		if i := strings.Index(d, " COMMENT '"); i >= 0 {
			d, comment = d[:i], d[i:]
		}
		if x := extras.FindString(d); x != "" {
			return nil, domain.NewError(domain.CodeUnsupported, "%s uses the option %s, which this form would lose. Change it with SQL: open the DDL tab for its definition.", c.Name, strings.ToUpper(x))
		}
		c.Auto = strings.Contains(strings.ToUpper(d), "AUTO_INCREMENT")
		n, err := g.column(c, "")
		return []string{alter + "MODIFY COLUMN " + n + comment}, err
	case "drop-column":
		n, err := g.q(op.Name)
		return []string{alter + "DROP COLUMN " + n}, err
	case "drop-index":
		if strings.EqualFold(op.Name, "PRIMARY") {
			return []string{alter + "DROP PRIMARY KEY"}, nil
		}
		n, err := g.q(op.Name)
		return []string{alter + "DROP INDEX " + n}, err
	case "drop-foreign-key":
		n, err := g.q(op.Name)
		return []string{alter + "DROP FOREIGN KEY " + n}, err
	}
	return nil, bad("Unknown operation %q", op.Kind)
}

func (g gen) tsql(op Op) ([]string, error) {
	if s, ok, err := g.common(op); ok {
		return s, err
	}
	alter := "ALTER TABLE " + g.t + " "
	db, err := g.q(g.ref.Database)
	if err != nil {
		return nil, err
	}
	schema, err := g.q(g.ref.Schema)
	if err != nil {
		return nil, err
	}
	table, err := g.q(g.ref.Name)
	if err != nil {
		return nil, err
	}
	object := schema + "." + table
	// What the catalog says about one column.
	column := func(name string) (constraint, definition, collation sql.NullString, err error) {
		err = g.c.DB.QueryRowContext(g.ctx, `SELECT d.name, d.definition, c.collation_name FROM `+db+`.sys.columns c
			LEFT JOIN `+db+`.sys.default_constraints d ON d.object_id = c.default_object_id
			WHERE c.object_id = OBJECT_ID(@p1) AND c.name = @p2`, g.t, name).Scan(&constraint, &definition, &collation)
		if errors.Is(err, sql.ErrNoRows) {
			err = bad("Column %s does not exist any more; refresh the table", name)
		}
		return
	}
	dropDefault := func(c sql.NullString) []string {
		if !c.Valid {
			return nil
		}
		n, _ := g.q(c.String)
		return []string{alter + "DROP CONSTRAINT " + n}
	}
	rename := func(old, typ string) ([]string, error) {
		if strings.TrimSpace(op.NewName) == "" {
			return nil, bad("Enter a name")
		}
		s := "EXEC " + db + ".sys.sp_rename " + text(old) + ", " + text(op.NewName)
		if typ != "" {
			s += ", " + text(typ)
		}
		return []string{s}, nil
	}
	switch op.Kind {
	case "rename-table":
		return rename(object, "")
	case "rename-column":
		n, err := g.q(op.Name)
		if err != nil {
			return nil, err
		}
		return rename(object+"."+n, "COLUMN")
	case "change-column":
		if len(op.Columns) != 1 {
			return nil, bad("Describe one column")
		}
		c := op.Columns[0]
		cons, def, coll, err := column(c.Name)
		if err != nil {
			return nil, err
		}
		want := strings.TrimSpace(c.Default)
		c.Default, c.Auto = "", false
		if !regexp.MustCompile(`(?i)^(n?(var)?char|n?text)\b`).MatchString(strings.TrimSpace(c.Type)) {
			coll.String = ""
		}
		d, err := g.column(c, coll.String)
		if err != nil {
			return nil, err
		}
		change := alter + "ALTER COLUMN " + d
		if want == def.String {
			if cons.Valid { // the type of a column with a default cannot change
				n, _ := g.q(c.Name)
				k, _ := g.q(cons.String)
				return append(dropDefault(cons), change, alter+"ADD CONSTRAINT "+k+" DEFAULT "+want+" FOR "+n), nil
			}
			return []string{change}, nil
		}
		out := append(dropDefault(cons), change)
		if want != "" {
			n, _ := g.q(c.Name)
			out = append(out, alter+"ADD DEFAULT "+want+" FOR "+n)
		}
		return out, nil
	case "drop-column":
		cons, _, _, err := column(op.Name)
		if err != nil {
			return nil, err
		}
		n, err := g.q(op.Name)
		return append(dropDefault(cons), alter+"DROP COLUMN "+n), err
	case "drop-index":
		var constraint bool
		err := g.c.DB.QueryRowContext(g.ctx, `SELECT CASE WHEN is_primary_key = 1 OR is_unique_constraint = 1 THEN 1 ELSE 0 END FROM `+db+`.sys.indexes WHERE object_id = OBJECT_ID(@p1) AND name = @p2`, g.t, op.Name).Scan(&constraint)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, bad("Index %s does not exist any more; refresh the table", op.Name)
		}
		if err != nil {
			return nil, err
		}
		n, err := g.q(op.Name)
		if constraint {
			return []string{alter + "DROP CONSTRAINT " + n}, err
		}
		return []string{"DROP INDEX " + n + " ON " + g.t}, err
	case "drop-foreign-key":
		n, err := g.q(op.Name)
		return []string{alter + "DROP CONSTRAINT " + n}, err
	}
	return nil, bad("Unknown operation %q", op.Kind)
}
