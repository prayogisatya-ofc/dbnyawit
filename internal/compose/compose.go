// Package compose writes SELECT statements from choices made in the "Rakit
// query" window. The text is for the user to read, run and change, so names are
// quoted only when needed and values are written as literals.
package compose

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"dbnyawit/internal/adapter"
	"dbnyawit/internal/domain"
	"dbnyawit/internal/tabledata"
)

const (
	MaxTables = 12
	MaxLimit  = 1_000_000
)

// Pair is one column comparison of a join.
type Pair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// Table is one table of the query. All but the first are joined to an earlier
// one, whose position is Left.
type Table struct {
	Ref  domain.ObjectRef `json:"ref"`
	Left int              `json:"left"`
	On   []Pair           `json:"on"`
	// Keep keeps rows of the earlier tables that have no match: a LEFT JOIN.
	Keep bool `json:"keep"`
}

// Pick is one column of the result, plain or summed up.
type Pick struct {
	Table  int    `json:"table"`
	Column string `json:"column"`
	Agg    string `json:"agg"` // empty, count, sum, avg, min or max
}

type Filter struct {
	Table int `json:"table"`
	tabledata.Filter
}

type Spec struct {
	Database string   `json:"database"` // of the tab the text will run in
	Tables   []Table  `json:"tables"`
	Picks    []Pick   `json:"picks"`
	Filters  []Filter `json:"filters"`
	Sort     int      `json:"sort"` // position in Picks, or -1
	Desc     bool     `json:"desc"`
	Limit    int      `json:"limit"` // 0 is no limit
}

type Result struct {
	SQL   string   `json:"sql"`
	Notes []string `json:"notes"` // what may surprise in the result
}

var ops = map[tabledata.Op]string{tabledata.Eq: "=", tabledata.Ne: "<>", tabledata.Lt: "<", tabledata.Le: "<=", tabledata.Gt: ">", tabledata.Ge: ">="}

func bad(f string, x ...any) error { return domain.NewError(domain.CodeValidation, f, x...) }

type writer struct {
	a     adapter.Adapter
	ms    bool
	spec  Spec
	st    []*domain.Structure
	alias []string
	mixed []string // column pairs with different collations
}

// Build writes the statement. st holds the structure of each table, in order.
func Build(a adapter.Adapter, s Spec, st []*domain.Structure) (Result, error) {
	out := Result{Notes: []string{}}
	switch {
	case len(s.Tables) == 0 || len(st) != len(s.Tables):
		return out, bad("Pilih dulu tabelnya")
	case len(s.Tables) > MaxTables:
		return out, bad("Maksimal %d tabel", MaxTables)
	case s.Limit < 0 || s.Limit > MaxLimit:
		return out, bad("Batas barisnya harus antara 1 dan %d", MaxLimit)
	}
	w := &writer{a: a, ms: a.Engine().Dialect() == domain.DialectTSQL, spec: s, st: st}
	taken := map[string]bool{}
	for _, t := range s.Tables {
		w.alias = append(w.alias, Alias(t.Ref.Name, taken))
	}
	sel, group, order, err := w.picks()
	if err != nil {
		return out, err
	}
	from, err := w.from()
	if err != nil {
		return out, err
	}
	where, err := w.where()
	if err != nil {
		return out, err
	}
	head := "SELECT"
	if w.ms && s.Limit > 0 {
		head += fmt.Sprintf(" TOP (%d)", s.Limit)
	}
	if len(sel) == 1 {
		head += " " + sel[0]
	} else {
		head += "\n    " + strings.Join(sel, ",\n    ")
	}
	lines := append([]string{head}, from...)
	if len(where) > 0 {
		lines = append(lines, "WHERE "+strings.Join(where, "\n  AND "))
	}
	if len(group) > 0 {
		lines = append(lines, "GROUP BY "+strings.Join(group, ", "))
	}
	if order != "" {
		lines = append(lines, "ORDER BY "+order)
	}
	if !w.ms && s.Limit > 0 {
		lines = append(lines, fmt.Sprintf("LIMIT %d", s.Limit))
	}
	out.SQL = strings.Join(lines, "\n") + ";\n"
	out.Notes = append(out.Notes, w.notes()...)
	return out, nil
}

func (w *writer) column(table int, name string) (domain.Column, string, error) {
	if table < 0 || table >= len(w.st) {
		return domain.Column{}, "", bad("Tabelnya sudah tidak ada di rakitan ini")
	}
	c, ok := w.st[table].Column(name)
	if !ok {
		return c, "", bad("Kolom %q tidak ada di %s", name, w.st[table].Ref.Name)
	}
	n, err := adapter.Name(w.a, c.Name)
	return c, w.alias[table] + "." + n, err
}

func (w *writer) picks() (sel, group []string, order string, err error) {
	if len(w.spec.Picks) == 0 {
		for _, a := range w.alias {
			sel = append(sel, a+".*")
		}
		return sel, nil, "", nil
	}
	summed := slices.ContainsFunc(w.spec.Picks, func(p Pick) bool { return p.Agg != "" })
	names, given := map[string]int{}, map[string]int{}
	for _, p := range w.spec.Picks {
		if p.Agg == "" {
			names[strings.ToLower(p.Column)]++
		}
	}
	for i, p := range w.spec.Picks {
		c, q, err := w.column(p.Table, p.Column)
		if err != nil {
			return nil, nil, "", err
		}
		expr, as := q, ""
		if summed { // old large types can be neither grouped nor counted as they are
			if expr = w.a.Comparable(c, q); expr == "" {
				return nil, nil, "", bad("Kolom %s bertipe %s, jadi tidak bisa ikut diringkas", c.Name, c.Type)
			}
		}
		switch p.Agg {
		case "":
			if summed && !slices.Contains(group, expr) {
				group = append(group, expr)
			}
			if names[strings.ToLower(p.Column)] > 1 {
				as = w.st[p.Table].Ref.Name + "_" + c.Name
			} else if expr != q {
				as = c.Name
			}
		case "sum", "avg":
			if c.Kind != domain.KindInteger && c.Kind != domain.KindDecimal && c.Kind != domain.KindFloat {
				return nil, nil, "", bad("Kolom %s bukan angka, jadi tidak bisa dijumlah atau dirata-rata", c.Name)
			}
			if p.Agg == "avg" && w.ms && c.Kind == domain.KindInteger {
				expr += " * 1.0" // SQL Server would round the average of whole numbers down
			}
			expr, as = strings.ToUpper(p.Agg)+"("+expr+")", p.Agg+"_"+c.Name
		case "count", "min", "max":
			if p.Agg != "count" && w.ms && c.Kind == domain.KindBool {
				expr = "CONVERT(int, " + expr + ")"
			}
			expr, as = strings.ToUpper(p.Agg)+"("+expr+")", p.Agg+"_"+c.Name
		default:
			return nil, nil, "", bad("Ringkasan %q tidak dikenal", p.Agg)
		}
		if i == w.spec.Sort {
			order = expr
			if p.Agg == "" {
				if order = w.a.Comparable(c, q); order == "" {
					return nil, nil, "", bad("Kolom %s bertipe %s, jadi tidak bisa diurutkan", c.Name, c.Type)
				}
			}
			if w.spec.Desc {
				order += " DESC"
			}
		}
		if as != "" {
			// Names may be as long as the server allows; a joined one may not fit.
			if r := []rune(as); len(r) > 60 {
				as = string(r[:60])
			}
			// The same table twice, or of the same name in two databases.
			if given[strings.ToLower(as)]++; given[strings.ToLower(as)] > 1 {
				as = fmt.Sprint(as, "_", given[strings.ToLower(as)])
			}
			n, err := adapter.Name(w.a, as)
			if err != nil {
				return nil, nil, "", err
			}
			expr += " AS " + n
		}
		sel = append(sel, expr)
	}
	return sel, group, order, nil
}

func (w *writer) table(r domain.ObjectRef) (string, error) {
	parts := []string{r.Name}
	if w.ms {
		parts = []string{r.Schema, r.Name}
	}
	if r.Database != w.spec.Database {
		parts = append([]string{r.Database}, parts...)
	}
	for i, p := range parts {
		n, err := adapter.Name(w.a, p)
		if err != nil {
			return "", err
		}
		parts[i] = n
	}
	return strings.Join(parts, "."), nil
}

func (w *writer) from() ([]string, error) {
	var out []string
	for i, t := range w.spec.Tables {
		name, err := w.table(w.st[i].Ref)
		if err != nil {
			return nil, err
		}
		name += " AS " + w.alias[i]
		if i == 0 {
			out = append(out, "FROM "+name)
			continue
		}
		if t.Left < 0 || t.Left >= i {
			return nil, bad("%s belum tersambung ke tabel mana pun", t.Ref.Name)
		}
		if len(t.On) == 0 {
			return nil, bad("Pilih dulu kolom yang menyambungkan %s dan %s", w.st[t.Left].Ref.Name, t.Ref.Name)
		}
		var on []string
		for _, p := range t.On {
			l, lq, err := w.column(t.Left, p.Left)
			if err != nil {
				return nil, err
			}
			r, rq, err := w.column(i, p.Right)
			if err != nil {
				return nil, err
			}
			if lq, rq = w.a.Comparable(l, lq), w.a.Comparable(r, rq); lq == "" || rq == "" {
				return nil, bad("Kolom %s dan %s tidak bisa dibandingkan", p.Left, p.Right)
			}
			if col := w.a.Collate(l, r); col != "" {
				lq += col
				w.mixed = append(w.mixed, fmt.Sprintf("%s.%s dan %s.%s", w.st[t.Left].Ref.Name, l.Name, t.Ref.Name, r.Name))
			}
			on = append(on, rq+" = "+lq)
		}
		join := "INNER JOIN "
		if t.Keep {
			join = "LEFT JOIN "
		}
		out = append(out, join+name+" ON "+strings.Join(on, " AND "))
	}
	return out, nil
}

var dateOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (w *writer) value(c domain.Column, text string) (string, error) {
	if _, _, err := w.a.Param(c, text, 1); err != nil { // refuses what is not a value of this type
		return "", bad("%s: %s", c.Name, domain.AsError(err).Message)
	}
	switch c.Kind {
	case domain.KindInteger, domain.KindDecimal, domain.KindFloat, domain.KindUUID, domain.KindDate, domain.KindDateTime, domain.KindTime:
		text = strings.TrimSpace(text)
	case domain.KindBool:
		text = strings.NewReplacer("true", "1", "false", "0").Replace(strings.ToLower(strings.TrimSpace(text)))
	case domain.KindBinary:
		b, err := adapter.ParseHex(text)
		if err != nil {
			return "", err
		}
		text = fmt.Sprintf("0x%X", b)
	}
	if text == "" && c.Kind != domain.KindText && c.Kind != domain.KindJSON {
		return "", bad("Isi dulu nilai buat %s", c.Name)
	}
	if w.ms && c.Kind == domain.KindDateTime && dateOnly.MatchString(text) {
		text += "T00:00:00" // a bare date depends on the login's language
	}
	return adapter.Literal(w.ms, c, domain.TextCell(text)), nil
}

func (w *writer) where() ([]string, error) {
	var out []string
	for _, f := range w.spec.Filters {
		c, q, err := w.column(f.Table, f.Column)
		if err != nil {
			return nil, err
		}
		if f.Op == tabledata.IsNull {
			out = append(out, q+" IS NULL")
			continue
		} else if f.Op == tabledata.NotNull {
			out = append(out, q+" IS NOT NULL")
			continue
		}
		cmp := w.a.Comparable(c, q)
		if cmp == "" || (f.Op == tabledata.Contains && c.Kind == domain.KindBinary) {
			return nil, bad("Nilai bertipe %s tidak bisa dibandingkan, cuma bisa dicek NULL atau bukan", c.Type)
		}
		if f.Op == tabledata.Contains {
			out = append(out, w.like(c, cmp, f.Value))
			continue
		}
		v, err := w.value(c, f.Value)
		if err != nil {
			return nil, err
		}
		if f.Op == tabledata.Between {
			v2, err := w.value(c, f.Value2)
			if err != nil {
				return nil, err
			}
			out = append(out, cmp+" BETWEEN "+v+" AND "+v2)
			continue
		}
		op := ops[f.Op]
		if op == "" {
			return nil, bad("Operator saringan %q tidak dikenal", f.Op)
		}
		out = append(out, cmp+" "+op+" "+v)
	}
	return out, nil
}

func (w *writer) like(c domain.Column, q, text string) string {
	special := []string{"!", "!!", "%", "!%", "_", "!_"}
	if w.ms {
		special = append(special, "[", "![")
	}
	if c.Kind != domain.KindText {
		if w.ms {
			q = "CONVERT(nvarchar(max), " + q + ")"
		} else {
			q = "CAST(" + q + " AS CHAR)"
		}
	}
	esc := strings.NewReplacer(special...).Replace(text)
	s := q + " LIKE " + adapter.Literal(w.ms, domain.Column{Kind: domain.KindText}, domain.TextCell("%"+esc+"%"))
	if esc != text {
		s += " ESCAPE '!'"
	}
	return s
}

// many reports whether one row of the other side can match several rows of
// table i through its columns.
func many(st *domain.Structure, cols []string) bool {
	return !slices.ContainsFunc(st.Indexes, func(x domain.Index) bool {
		if !x.Unique || x.Partial || len(x.Columns) == 0 {
			return false
		}
		return !slices.ContainsFunc(x.Columns, func(c string) bool { return !slices.Contains(cols, c) })
	})
}

func (w *writer) notes() []string {
	var out []string
	for _, m := range w.mixed {
		out = append(out, fmt.Sprintf("Aturan banding teks (collation) kolom %s beda, jadi ditambahkan COLLATE. Di tabel besar JOIN-nya bisa lebih lambat.", m))
	}
	name := func(i int) string { return w.st[i].Ref.Name }
	// optional says that rows without this table are kept.
	optional := make([]bool, len(w.st))
	for i, t := range w.spec.Tables {
		if i == 0 {
			continue
		}
		optional[i] = t.Keep || optional[t.Left]
		if !t.Keep && optional[t.Left] {
			out = append(out, fmt.Sprintf("%s disambung ke %s dengan \"cuma yang cocok\", jadi baris %s yang tidak punya %s ikut hilang.", name(i), name(t.Left), name(0), name(t.Left)))
		}
	}
	told := map[int]bool{}
	for _, f := range w.spec.Filters {
		if optional[f.Table] && f.Op != tabledata.IsNull && !told[f.Table] {
			told[f.Table] = true
			out = append(out, fmt.Sprintf("Ada saringan di %s, jadi baris %s yang tidak punya %s ikut hilang.", name(f.Table), name(0), name(f.Table)))
		}
	}
	// A summed value is counted again for every match of a branch to many rows.
	doubled := map[int]bool{}
	for _, p := range w.spec.Picks {
		if (p.Agg == "sum" || p.Agg == "avg" || p.Agg == "count") && !doubled[p.Table] {
			if by := w.repeats(p.Table); by >= 0 {
				doubled[p.Table] = true
				out = append(out, fmt.Sprintf("Hitungan dari %s bisa dobel: satu baris %s bisa cocok dengan beberapa baris %s.", name(p.Table), name(p.Table), name(by)))
			}
		}
	}
	return out
}

// repeats walks the joins away from table i and returns a table that can repeat
// its rows, or -1.
func (w *writer) repeats(i int) int {
	seen := map[int]bool{i: true}
	todo := []int{i}
	for len(todo) > 0 {
		at := todo[0]
		todo = todo[1:]
		for k := 1; k < len(w.st); k++ {
			t := w.spec.Tables[k]
			var left, right []string
			for _, p := range t.On {
				left, right = append(left, p.Left), append(right, p.Right)
			}
			next, cols := -1, right
			if t.Left == at {
				next = k
			} else if k == at {
				next, cols = t.Left, left
			}
			if next < 0 || seen[next] {
				continue
			}
			if many(w.st[next], cols) {
				return next
			}
			seen[next] = true
			todo = append(todo, next)
		}
	}
	return -1
}

// ---- names ----

// Alias makes a short name from the first letters: order_items becomes oi.
func Alias(name string, taken map[string]bool) string {
	var b strings.Builder
	prev := '_'
	for _, r := range name {
		if r < unicode.MaxASCII && unicode.IsLetter(r) && (!unicode.IsLetter(prev) || (unicode.IsUpper(r) && unicode.IsLower(prev))) {
			b.WriteRune(unicode.ToLower(r))
		}
		prev = r
	}
	base := b.String()
	if base == "" {
		base = "t"
	}
	if len(base) > 4 {
		base = base[:4]
	}
	out := base
	for i := 2; taken[out] || adapter.Reserved(out); i++ {
		out = fmt.Sprint(base, i)
	}
	taken[out] = true
	return out
}

func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies") && len(s) > 4:
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "ses"), strings.HasSuffix(s, "xes"), strings.HasSuffix(s, "ches"), strings.HasSuffix(s, "shes"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss") && len(s) > 2:
		return s[:len(s)-1]
	}
	return s
}

// Guess finds a column pair that looks like a link, for tables without a
// foreign key: orders.customer_id or orders.id_customer with customers.id.
func Guess(left, right *domain.Structure) (Pair, bool) {
	flat := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }
	// from holds the pointing column, to the table with the key.
	find := func(from, to *domain.Structure) (string, string, bool) {
		id := to.RowIdentity()
		if len(id) != 1 {
			return "", "", false
		}
		k, _ := to.Column(id[0])
		table := strings.ToLower(to.Ref.Name)
		want := []string{flat(table + k.Name), flat(singular(table) + k.Name), flat(k.Name + table), flat(k.Name + singular(table))}
		if len(flat(k.Name)) > 2 { // a bare "id" in both tables means nothing
			want = append(want, flat(k.Name))
		}
		for _, c := range from.Columns {
			if c.Kind == k.Kind && slices.Contains(want, flat(c.Name)) {
				return c.Name, k.Name, true
			}
		}
		return "", "", false
	}
	if l, r, ok := find(left, right); ok {
		return Pair{l, r}, true
	}
	if r, l, ok := find(right, left); ok {
		return Pair{l, r}, true
	}
	return Pair{}, false
}

// ---- completion ----

// Used is a table already named in the text, with its alias or empty.
type Used struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Alias  string `json:"alias"`
}

type Option struct {
	Label  string `json:"label"`
	Text   string `json:"text"`
	Detail string `json:"detail"`
}

// Joins writes what may follow JOIN for the tables in use, from foreign keys.
func Joins(a adapter.Adapter, database string, rel []domain.Relation, used []Used) ([]Option, error) {
	out := []Option{}
	ms := a.Engine().Dialect() == domain.DialectTSQL
	taken := map[string]bool{}
	for _, u := range used {
		taken[strings.ToLower(u.Alias)], taken[strings.ToLower(u.Name)] = true, true
	}
	same := func(u Used, r domain.ObjectRef) bool {
		return strings.EqualFold(u.Name, r.Name) && r.Database == database && (!ms || strings.EqualFold(u.Schema, r.Schema) || (u.Schema == "" && r.Schema == "dbo"))
	}
	add := func(u Used, have, want []string, other domain.ObjectRef) error {
		w := writer{a: a, ms: ms, spec: Spec{Database: database}}
		name, err := w.table(other)
		if err != nil {
			return err
		}
		if ms && other.Schema == "dbo" && other.Database == database {
			name = strings.TrimPrefix(name, "dbo.")
		}
		mine := map[string]bool{}
		for k := range taken {
			mine[k] = true
		}
		as, left := Alias(other.Name, mine), u.Alias
		if left == "" {
			left = u.Name
		}
		if left, err = adapter.Name(a, left); err != nil {
			return err
		}
		var on []string
		for i := range have {
			l, err := adapter.Name(a, have[i])
			if err != nil {
				return err
			}
			r, err := adapter.Name(a, want[i])
			if err != nil {
				return err
			}
			on = append(on, as+"."+r+" = "+left+"."+l)
		}
		text := name + " " + as + " ON " + strings.Join(on, " AND ")
		if !slices.ContainsFunc(out, func(o Option) bool { return o.Text == text }) {
			out = append(out, Option{Label: text, Text: text, Detail: "relasi"})
		}
		return nil
	}
	for _, u := range used {
		for _, r := range rel {
			if same(u, r.From) {
				if err := add(u, r.Columns, r.RefColumns, r.To); err != nil {
					return nil, err
				}
			}
			if same(u, r.To) {
				if err := add(u, r.RefColumns, r.Columns, r.From); err != nil {
					return nil, err
				}
			}
			if len(out) >= 50 {
				return out, nil
			}
		}
	}
	return out, nil
}
