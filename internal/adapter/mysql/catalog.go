package mysql

import (
	"context"
	"database/sql"
	"strings"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

func (a *Adapter) Databases(ctx context.Context, db *sql.DB) ([]string, error) {
	return adapter.Strings(ctx, db, "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA ORDER BY SCHEMA_NAME")
}

// Schemas is empty: in MySQL a schema is the database itself.
func (a *Adapter) Schemas(context.Context, *sql.DB, string) ([]string, error) { return []string{}, nil }

func (a *Adapter) Objects(ctx context.Context, db *sql.DB, database, _ string, kind domain.ObjectKind) ([]domain.Object, error) {
	var q string
	args := []any{database}
	switch kind {
	case domain.ObjTable:
		q = "SELECT TABLE_NAME, IFNULL(TABLE_COMMENT,'') FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_TYPE NOT IN ('VIEW','SYSTEM VIEW') ORDER BY TABLE_NAME"
	case domain.ObjView:
		q = "SELECT TABLE_NAME, '' FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_TYPE IN ('VIEW','SYSTEM VIEW') ORDER BY TABLE_NAME"
	case domain.ObjProcedure, domain.ObjFunction:
		q = "SELECT ROUTINE_NAME, IFNULL(ROUTINE_COMMENT,'') FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = ? ORDER BY ROUTINE_NAME"
		args = append(args, strings.ToUpper(string(kind)))
	default:
		return nil, adapter.Unsupported(string(kind))
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Object{}
	for rows.Next() {
		o := domain.Object{Kind: kind}
		if err := rows.Scan(&o.Name, &o.Comment); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (a *Adapter) Structure(ctx context.Context, db *sql.DB, ref domain.ObjectRef) (*domain.Structure, error) {
	st := &domain.Structure{Ref: ref, Columns: []domain.Column{}, Indexes: []domain.Index{}, ForeignKeys: []domain.ForeignKey{}, Checks: []domain.Rule{}, Triggers: []domain.Rule{}}
	var version string
	if err := db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
		return nil, err
	}
	// MariaDB lists defaults as SQL, MySQL as bare text.
	quoted := strings.Contains(strings.ToLower(version), "mariadb")
	rows, err := db.QueryContext(ctx, `SELECT COLUMN_NAME, ORDINAL_POSITION, COLUMN_TYPE, DATA_TYPE,
		IFNULL(CHARACTER_MAXIMUM_LENGTH,0), IFNULL(NUMERIC_PRECISION,0), IFNULL(NUMERIC_SCALE,0), IS_NULLABLE = 'YES',
		COLUMN_DEFAULT, EXTRA, IFNULL(COLUMN_COMMENT,''), IFNULL(COLLATION_NAME,'')
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, ref.Database, ref.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c domain.Column
		var def sql.NullString
		var length uint64
		var extra string
		if err := rows.Scan(&c.Name, &c.Ordinal, &c.Type, &c.BaseType, &length, &c.Prec, &c.Scale, &c.Nullable, &def, &extra, &c.Comment, &c.Collation); err != nil {
			return nil, err
		}
		c.BaseType, extra = strings.ToLower(c.BaseType), strings.ToLower(extra)
		c.Length = int64(length)
		c.Kind = kindOf(c.BaseType)
		c.Identity = strings.Contains(extra, "auto_increment")
		c.Computed = strings.Contains(extra, "virtual") || strings.Contains(extra, "stored") || strings.Contains(extra, "persistent")
		if def.Valid {
			d := def.String
			if !quoted {
				d = defaultExpression(c, d, extra)
			}
			if !strings.EqualFold(d, "NULL") {
				c.Default = &d
			}
		}
		st.Columns = append(st.Columns, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(st.Columns) == 0 {
		return nil, domain.NewError(domain.CodeConflict, "%s tidak ada, atau kamu tidak punya izin melihatnya", ref)
	}
	if err := a.indexes(ctx, db, st); err != nil {
		return nil, err
	}
	if err := a.foreignKeys(ctx, db, st); err != nil {
		return nil, err
	}
	return st, a.rules(ctx, db, st, quoted)
}

func (a *Adapter) rules(ctx context.Context, db *sql.DB, st *domain.Structure, mariadb bool) error {
	var checks int // MySQL before 8.0.16 parses check constraints but does not keep them
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'information_schema' AND TABLE_NAME = 'CHECK_CONSTRAINTS'").Scan(&checks); err != nil {
		return err
	}
	// MariaDB names are unique per table only, so its own TABLE_NAME is needed.
	q := `SELECT c.CONSTRAINT_NAME, c.CHECK_CLAUSE, t.ENFORCED = 'NO' FROM information_schema.CHECK_CONSTRAINTS c JOIN information_schema.TABLE_CONSTRAINTS t
		ON t.CONSTRAINT_SCHEMA = c.CONSTRAINT_SCHEMA AND t.CONSTRAINT_NAME = c.CONSTRAINT_NAME AND t.CONSTRAINT_TYPE = 'CHECK'
		WHERE t.TABLE_SCHEMA = ? AND t.TABLE_NAME = ? ORDER BY 1`
	if mariadb {
		q = "SELECT CONSTRAINT_NAME, CHECK_CLAUSE, FALSE FROM information_schema.CHECK_CONSTRAINTS WHERE CONSTRAINT_SCHEMA = ? AND TABLE_NAME = ? ORDER BY 1"
	}
	var err error
	if checks > 0 {
		if st.Checks, err = adapter.Rules(ctx, db, q, st.Ref.Database, st.Ref.Name); err != nil {
			return err
		}
	}
	st.Triggers, err = adapter.Rules(ctx, db, `SELECT TRIGGER_NAME, CONCAT(ACTION_TIMING, ' ', EVENT_MANIPULATION), FALSE FROM information_schema.TRIGGERS
		WHERE EVENT_OBJECT_SCHEMA = ? AND EVENT_OBJECT_TABLE = ? ORDER BY 1`, st.Ref.Database, st.Ref.Name)
	return err
}

// defaultExpression turns the bare default MySQL reports into SQL.
func defaultExpression(c domain.Column, d, extra string) string {
	up := strings.ToUpper(d)
	switch {
	case strings.HasPrefix(up, "CURRENT_TIMESTAMP"):
		return d
	case strings.Contains(extra, "default_generated"):
		return "(" + d + ")"
	case c.Kind == domain.KindInteger, c.Kind == domain.KindDecimal, c.Kind == domain.KindFloat, c.Kind == domain.KindBool,
		c.BaseType == "bit", strings.HasPrefix(d, "0x") && c.Kind == domain.KindBinary:
		return d
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(d, `\`, `\\`), "'", "''") + "'"
}

func (a *Adapter) indexes(ctx context.Context, db *sql.DB, st *domain.Structure) error {
	// COLUMN_NAME is NULL for expression parts (MySQL 8).
	rows, err := db.QueryContext(ctx, `SELECT INDEX_NAME, NON_UNIQUE = 0, IFNULL(INDEX_TYPE,''), COLUMN_NAME, SUB_PART IS NOT NULL
		FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY INDEX_NAME, SEQ_IN_INDEX`, st.Ref.Database, st.Ref.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ix domain.Index
		var col sql.NullString
		var prefix bool
		if err := rows.Scan(&ix.Name, &ix.Unique, &ix.Type, &col, &prefix); err != nil {
			return err
		}
		n := len(st.Indexes)
		if n == 0 || st.Indexes[n-1].Name != ix.Name {
			ix.Primary, ix.Included = ix.Name == "PRIMARY", []string{}
			st.Indexes = append(st.Indexes, ix)
			n++
		}
		cur := &st.Indexes[n-1]
		if prefix || !col.Valid {
			cur.Partial = true
		}
		if !col.Valid {
			col.String = "(expression)"
		}
		cur.Columns = append(cur.Columns, col.String)
	}
	return rows.Err()
}

func (a *Adapter) foreignKeys(ctx context.Context, db *sql.DB, st *domain.Structure) error {
	rows, err := db.QueryContext(ctx, `SELECT k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_SCHEMA, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.UPDATE_RULE, r.DELETE_RULE
		FROM information_schema.KEY_COLUMN_USAGE k JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
		WHERE k.TABLE_SCHEMA = ? AND k.TABLE_NAME = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL ORDER BY k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, st.Ref.Database, st.Ref.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var f domain.ForeignKey
		var col, rcol string
		if err := rows.Scan(&f.Name, &col, &f.RefSchema, &f.RefTable, &rcol, &f.OnUpdate, &f.OnDelete); err != nil {
			return err
		}
		n := len(st.ForeignKeys)
		if n == 0 || st.ForeignKeys[n-1].Name != f.Name {
			st.ForeignKeys = append(st.ForeignKeys, f)
			n++
		}
		cur := &st.ForeignKeys[n-1]
		cur.Columns, cur.RefColumns = append(cur.Columns, col), append(cur.RefColumns, rcol)
	}
	return rows.Err()
}

func (a *Adapter) Relations(ctx context.Context, db *sql.DB, database string) ([]domain.Relation, error) {
	return adapter.Relations(ctx, db, `SELECT k.CONSTRAINT_NAME, k.TABLE_SCHEMA, '', k.TABLE_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_SCHEMA, '', k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.DELETE_RULE
		FROM information_schema.KEY_COLUMN_USAGE k JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
		WHERE k.REFERENCED_TABLE_NAME IS NOT NULL AND (k.TABLE_SCHEMA = ? OR k.REFERENCED_TABLE_SCHEMA = ?)
		ORDER BY k.TABLE_SCHEMA, k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, database, database)
}

func (a *Adapter) Definition(ctx context.Context, db *sql.DB, ref domain.ObjectRef) (string, string, error) {
	q, err := a.QuoteRef(ref)
	if err != nil {
		return "", "", err
	}
	kw := map[domain.ObjectKind]string{domain.ObjTable: "TABLE", domain.ObjView: "VIEW", domain.ObjProcedure: "PROCEDURE", domain.ObjFunction: "FUNCTION"}[ref.Kind]
	if kw == "" {
		return "", "", adapter.Unsupported("Definisi " + string(ref.Kind))
	}
	rows, err := db.QueryContext(ctx, "SHOW CREATE "+kw+" "+q)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", "", err
	}
	if !rows.Next() {
		return "", "", domain.NewError(domain.CodePermission, "Definisi %s tidak tersedia", ref)
	}
	vals, ptrs := make([]sql.NullString, len(cols)), make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", "", err
	}
	for i, c := range cols {
		if strings.HasPrefix(strings.ToLower(c), "create ") {
			if !vals[i].Valid {
				return "", "", domain.NewError(domain.CodePermission, "Kamu tidak punya izin melihat definisi %s", ref)
			}
			return vals[i].String, "", rows.Err()
		}
	}
	return "", "", adapter.Unsupported("Definisi " + string(ref.Kind))
}
