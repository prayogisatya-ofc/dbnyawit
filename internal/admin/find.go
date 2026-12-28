package admin

import (
	"context"
	"strings"
	"time"

	"dbnyawit/internal/connection"
	"dbnyawit/internal/domain"
)

// MaxFound bounds one search.
const MaxFound = 100

// Find looks for tables, views and routines whose name contains text. MySQL
// searches every database the login can see, SQL Server the given one.
func Find(ctx context.Context, c *connection.Conn, database, text string) ([]domain.ObjectRef, error) {
	out := []domain.ObjectRef{}
	if len([]rune(strings.TrimSpace(text))) < 2 {
		return out, nil
	}
	like := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_", "[", "![").Replace(strings.TrimSpace(text)) + "%"
	queries := []string{
		"SELECT TABLE_SCHEMA, '', TABLE_NAME, IF(TABLE_TYPE LIKE '%VIEW', 'view', 'table') FROM information_schema.TABLES WHERE TABLE_NAME LIKE ? ESCAPE '!' ORDER BY CHAR_LENGTH(TABLE_NAME), TABLE_NAME LIMIT 100",
		"SELECT ROUTINE_SCHEMA, '', ROUTINE_NAME, LOWER(ROUTINE_TYPE) FROM information_schema.ROUTINES WHERE ROUTINE_NAME LIKE ? ESCAPE '!' ORDER BY CHAR_LENGTH(ROUTINE_NAME), ROUTINE_NAME LIMIT 100",
	}
	if c.Profile.Engine.Dialect() == domain.DialectTSQL {
		if database == "" {
			return out, nil
		}
		db, err := c.Adapter.QuoteIdentifier(database)
		if err != nil {
			return nil, err
		}
		queries = []string{"SELECT TOP (100) '', s.name, o.name, CASE WHEN o.type = 'U' THEN 'table' WHEN o.type = 'V' THEN 'view' WHEN o.type = 'P' THEN 'procedure' ELSE 'function' END FROM " + db + ".sys.objects o JOIN " + db +
			".sys.schemas s ON s.schema_id = o.schema_id WHERE o.is_ms_shipped = 0 AND o.type IN ('U', 'V', 'P', 'FN', 'IF', 'TF') AND o.name LIKE @p1 ESCAPE '!' ORDER BY LEN(o.name), o.name"}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, q := range queries {
		rows, err := c.DB.QueryContext(ctx, q, like)
		if err != nil {
			return nil, c.Adapter.MapError(err)
		}
		for rows.Next() && len(out) < MaxFound {
			var r domain.ObjectRef
			if err := rows.Scan(&r.Database, &r.Schema, &r.Name, &r.Kind); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if r.Database == "" {
				r.Database = database
			}
			out = append(out, r)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, c.Adapter.MapError(err)
		}
	}
	return out, nil
}
