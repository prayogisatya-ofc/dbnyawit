package compose

import (
	"testing"

	"dbnyawit/internal/domain"
)

func TestAlias(t *testing.T) {
	taken := map[string]bool{}
	for _, x := range [][2]string{{"order_items", "oi"}, {"OrderItems", "oi2"}, {"tblPelanggan", "tp"}, {"orders", "o"}, {"others", "o2"}, {"入力", "t"}, {"a_b_c_d_e_f", "abcd"}, {"2026_log", "l"}} {
		if got := Alias(x[0], taken); got != x[1] {
			t.Errorf("%s: %s, want %s", x[0], got, x[1])
		}
	}
	for _, name := range []string{"accounts_sales", "in_store", "order_names", "is_new", "one_net"} { // as, is, on, in, or are words of SQL
		if got := Alias(name, map[string]bool{}); got == "as" || got == "is" || got == "on" || got == "in" || got == "or" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func table(name, key string, columns ...string) *domain.Structure {
	st := &domain.Structure{Ref: domain.ObjectRef{Database: "d", Name: name, Kind: domain.ObjTable}}
	for _, c := range columns {
		st.Columns = append(st.Columns, domain.Column{Name: c, Kind: domain.KindInteger, Type: "int"})
	}
	if key != "" {
		st.Indexes = []domain.Index{{Name: "PRIMARY", Primary: true, Unique: true, Columns: []string{key}}}
	}
	return st
}

func TestGuess(t *testing.T) {
	customers, orders := table("customers", "id", "id", "name"), table("orders", "id", "id", "customer_id")
	for _, x := range []struct {
		l, r *domain.Structure
		want Pair
		ok   bool
	}{
		{orders, customers, Pair{"customer_id", "id"}, true},
		{customers, orders, Pair{"id", "customer_id"}, true},
		{table("pesanan", "id", "id", "id_pelanggan"), table("pelanggan", "id", "id"), Pair{"id_pelanggan", "id"}, true},
		{table("T_ORDER", "", "NO", "KODE_BARANG"), table("barang", "kode_barang", "kode_barang"), Pair{"KODE_BARANG", "kode_barang"}, true},
		{table("cities", "id", "id"), table("houses", "", "city_id"), Pair{"id", "city_id"}, true},
		{table("a", "id", "id"), table("b", "id", "id"), Pair{}, false}, // two ids say nothing
		{table("log", "", "line"), table("stock", "", "item"), Pair{}, false},
	} {
		if got, ok := Guess(x.l, x.r); ok != x.ok || got != x.want {
			t.Errorf("%s, %s: %v %v", x.l.Ref.Name, x.r.Ref.Name, got, ok)
		}
	}
	text := table("orders", "id", "id", "customer_id")
	text.Columns[1].Kind = domain.KindText
	if got, ok := Guess(text, customers); ok {
		t.Errorf("text was matched with a number: %v", got)
	}
}
