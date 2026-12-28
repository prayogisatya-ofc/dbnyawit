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
