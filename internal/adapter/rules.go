package adapter

import (
	"context"
	"database/sql"

	"dbnyawit/internal/domain"
)

// Rules reads rows of name, detail and disabled. Detail is NULL when the user
// may see the object but not its definition.
func Rules(ctx context.Context, db *sql.DB, query string, args ...any) ([]domain.Rule, error) {
	out := []domain.Rule{}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r domain.Rule
		var detail sql.NullString
		if err := rows.Scan(&r.Name, &detail, &r.Disabled); err != nil {
			return nil, err
		}
		r.Detail = detail.String
		out = append(out, r)
	}
	return out, rows.Err()
}

// Relations reads one row per column: name, database, schema, table and column
// of both sides, then the delete rule. Rows of one key follow each other.
func Relations(ctx context.Context, db *sql.DB, query string, args ...any) ([]domain.Relation, error) {
	out := []domain.Relation{}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r domain.Relation
		var col, ref string
		if err := rows.Scan(&r.Name, &r.From.Database, &r.From.Schema, &r.From.Name, &col, &r.To.Database, &r.To.Schema, &r.To.Name, &ref, &r.OnDelete); err != nil {
			return nil, err
		}
		r.From.Kind, r.To.Kind = domain.ObjTable, domain.ObjTable
		if n := len(out); n == 0 || out[n-1].Name != r.Name || out[n-1].From != r.From {
			out = append(out, r)
		}
		cur := &out[len(out)-1]
		cur.Columns, cur.RefColumns = append(cur.Columns, col), append(cur.RefColumns, ref)
	}
	return out, rows.Err()
}
