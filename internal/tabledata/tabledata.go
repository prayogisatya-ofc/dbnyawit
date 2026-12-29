// Package tabledata builds parameterized statements to browse tables. Every
// identifier comes from verified metadata.
package tabledata

import (
	"fmt"
	"strings"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
)

type Op string

const (
	Eq       Op = "eq"
	Ne       Op = "ne"
	Lt       Op = "lt"
	Le       Op = "le"
	Gt       Op = "gt"
	Ge       Op = "ge"
	Contains Op = "contains"
	Between  Op = "between"
	IsNull   Op = "null"
	NotNull  Op = "notnull"
)

type Filter struct {
	Column string `json:"column"`
	Op     Op     `json:"op"`
	Value  string `json:"value"`
	Value2 string `json:"value2"`
}

type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

type Request struct {
	Ref     domain.ObjectRef `json:"ref"`
	Filters []Filter         `json:"filters"`
	Sorts   []Sort           `json:"sorts"`
	Page    int              `json:"page"` // 0-based
	Size    int              `json:"size"`
}

type Statement struct {
	SQL  string
	Args []any
	// Unstable warns that rows may repeat or go missing between pages.
	Unstable bool
	// Database is opened first when the text is not fully qualified.
	Database string
}

var ops = map[Op]string{Eq: "=", Ne: "<>", Lt: "<", Le: "<=", Gt: ">", Ge: ">="}

func where(a adapter.Dialect, st *domain.Structure, fs []Filter) (string, []any, error) {
	var parts []string
	var args []any
	for _, f := range fs {
		col, ok := st.Column(f.Column)
		if !ok {
			return "", nil, domain.NewError(domain.CodeValidation, "Kolom %q tidak ada", f.Column)
		}
		q, err := a.QuoteIdentifier(col.Name)
		if err != nil {
			return "", nil, err
		}
		switch f.Op {
		case IsNull:
			parts = append(parts, q+" IS NULL")
			continue
		case NotNull:
			parts = append(parts, q+" IS NOT NULL")
			continue
		}
		cmp := a.Comparable(col, q)
		if cmp == "" || (f.Op == Contains && col.Kind == domain.KindBinary) {
			return "", nil, domain.NewError(domain.CodeUnsupported, "Nilai bertipe %s tidak bisa dibandingkan, cuma bisa dicek NULL atau bukan", col.Type)
		}
		if f.Op == Contains {
			p, arg := a.Contains(q, f.Value, len(args)+1)
			parts, args = append(parts, p), append(args, arg)
			continue
		}
		p, arg, err := a.Param(col, f.Value, len(args)+1)
		if err != nil {
			return "", nil, err
		}
		args = append(args, arg)
		if f.Op == Between {
			p2, arg2, err := a.Param(col, f.Value2, len(args)+1)
			if err != nil {
				return "", nil, err
			}
			parts, args = append(parts, cmp+" BETWEEN "+p+" AND "+p2), append(args, arg2)
			continue
		}
		op := ops[f.Op]
		if op == "" {
			return "", nil, domain.NewError(domain.CodeValidation, "Operator saringan %q tidak dikenal", f.Op)
		}
		parts = append(parts, cmp+" "+op+" "+p)
	}
	if len(parts) == 0 {
		return "", nil, nil
	}
	return " WHERE " + strings.Join(parts, " AND "), args, nil
}

// orderBy appends the row identity, so that paging is deterministic.
func orderBy(a adapter.Dialect, st *domain.Structure, sorts []Sort) (string, bool, error) {
	var parts []string
	used := map[string]bool{}
	for _, s := range sorts {
		col, ok := st.Column(s.Column)
		if !ok {
			return "", false, domain.NewError(domain.CodeValidation, "Kolom %q tidak ada", s.Column)
		}
		if used[col.Name] {
			continue
		}
		q, err := a.QuoteIdentifier(col.Name)
		if err != nil {
			return "", false, err
		}
		if q = a.Comparable(col, q); q == "" {
			return "", false, domain.NewError(domain.CodeUnsupported, "Nilai bertipe %s tidak bisa diurutkan", col.Type)
		}
		if s.Desc {
			q += " DESC"
		}
		used[col.Name] = true
		parts = append(parts, q)
	}
	id := st.RowIdentity()
	for _, n := range id {
		if !used[n] {
			q, err := a.QuoteIdentifier(n)
			if err != nil {
				return "", false, err
			}
			parts = append(parts, q)
		}
	}
	return strings.Join(parts, ", "), len(id) > 0, nil
}

func from(a adapter.Dialect, st *domain.Structure) (string, error) {
	cols := make([]string, len(st.Columns))
	for i, c := range st.Columns {
		q, err := a.QuoteIdentifier(c.Name)
		if err != nil {
			return "", err
		}
		cols[i] = q
	}
	t, err := a.QuoteRef(st.Ref)
	return "SELECT " + strings.Join(cols, ", ") + " FROM " + t, err
}

// Browse asks for one row more than the page, to know if another page exists.
func Browse(a adapter.Dialect, st *domain.Structure, r Request) (Statement, error) {
	size := min(max(r.Size, 1), 5000)
	page := max(r.Page, 0)
	if page > 1<<31/size {
		return Statement{}, domain.NewError(domain.CodeValidation, "Nomor halamannya kebesaran")
	}
	sel, err := from(a, st)
	if err != nil {
		return Statement{}, err
	}
	w, args, err := where(a, st, r.Filters)
	if err != nil {
		return Statement{}, err
	}
	o, stable, err := orderBy(a, st, r.Sorts)
	if err != nil {
		return Statement{}, err
	}
	return Statement{SQL: a.Page(sel+w, o, size+1, page*size), Args: args, Unstable: !stable}, nil
}

// All selects every matching row, for export.
func All(a adapter.Dialect, st *domain.Structure, r Request) (Statement, error) {
	sel, err := from(a, st)
	if err != nil {
		return Statement{}, err
	}
	w, args, err := where(a, st, r.Filters)
	if err != nil {
		return Statement{}, err
	}
	// Without an explicit sort the server may stream in storage order.
	if len(r.Sorts) > 0 {
		o, _, err := orderBy(a, st, r.Sorts)
		if err != nil {
			return Statement{}, err
		}
		w += " ORDER BY " + o
	}
	return Statement{SQL: sel + w, Args: args}, nil
}

func Count(a adapter.Dialect, st *domain.Structure, r Request) (Statement, error) {
	t, err := a.QuoteRef(st.Ref)
	if err != nil {
		return Statement{}, err
	}
	w, args, err := where(a, st, r.Filters)
	n := "COUNT(*)"
	if _, isTSQL := a.(interface{ CountBig() }); isTSQL {
		n = "COUNT_BIG(*)"
	}
	return Statement{SQL: "SELECT " + n + " AS total FROM " + t + w, Args: args}, err
}

// SelectTemplate is the statement offered by "Generate SELECT".
func SelectTemplate(a adapter.Dialect, st *domain.Structure, limit int) (string, error) {
	sel, err := from(a, st)
	if err != nil {
		return "", err
	}
	o, _, err := orderBy(a, st, nil)
	if err != nil {
		return "", err
	}
	sel = strings.Replace(strings.Replace(sel, "SELECT ", "SELECT\n    ", 1), ", ", ",\n    ", -1)
	sel = strings.Replace(sel, " FROM ", "\nFROM ", 1)
	return strings.Replace(a.Page(sel, o, limit, 0), " ORDER BY ", "\nORDER BY ", 1) + ";\n", nil
}

// ChangeTemplate drafts an INSERT, UPDATE or DELETE. As drafted, UPDATE and
// DELETE match no row, so running them unfinished changes nothing.
func ChangeTemplate(a adapter.Dialect, st *domain.Structure, verb string) (string, error) {
	t, err := a.QuoteRef(st.Ref)
	if err != nil {
		return "", err
	}
	var names, values, sets []string
	hint := func(c domain.Column) string {
		x := c.Type
		if c.Default != nil {
			x += ", punya default"
		} else if !c.Nullable {
			x += ", wajib"
		}
		return "NULL /* " + strings.ReplaceAll(x, "*/", "* /") + " */"
	}
	quoted := map[string]string{}
	for _, c := range st.Columns {
		q, err := a.QuoteIdentifier(c.Name)
		if err != nil {
			return "", err
		}
		quoted[c.Name] = q
		if c.Lock() != "" {
			continue
		}
		names, values, sets = append(names, q), append(values, hint(c)), append(sets, q+" = "+hint(c))
	}
	cond := []string{}
	for _, k := range st.Key {
		cond = append(cond, quoted[k]+" = NULL")
	}
	if len(cond) == 0 {
		cond = []string{"1 = 0 /* tulis kondisinya */"}
	}
	where := "\nWHERE " + strings.Join(cond, "\n  AND ") + ";\n"
	const sep = ",\n    "
	switch verb {
	case "insert":
		return "INSERT INTO " + t + " (\n    " + strings.Join(names, sep) + "\n) VALUES (\n    " + strings.Join(values, sep) + "\n);\n", nil
	case "update":
		return "UPDATE " + t + "\nSET\n    " + strings.Join(sets, sep) + where, nil
	case "delete":
		return "DELETE FROM " + t + where, nil
	}
	return "", domain.NewError(domain.CodeValidation, "Perintah %q tidak dikenal", verb)
}

func (r Request) Describe() string { return fmt.Sprintf("%s halaman %d", r.Ref, r.Page+1) }
