package integration

import (
	"context"
	"strings"
	"testing"

	"dbnyawit/internal/domain"
)

func TestChecksAndTriggers(t *testing.T) {
	Need(t)
	for _, srv := range Servers() {
		t.Run(srv.Key, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, srv, nil)
			c, _ := r.mgr.Get(r.p.ID)
			ctx := context.Background()
			do := func(q string) {
				t.Helper()
				if _, err := c.DB.ExecContext(ctx, q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			_, _ = c.DB.ExecContext(ctx, "DROP TABLE dbn_rules")
			do("CREATE TABLE dbn_rules (id INT PRIMARY KEY, n INT, CONSTRAINT ck_rules CHECK (n > 5))")
			defer do("DROP TABLE dbn_rules")
			want := "BEFORE INSERT"
			if srv.Profile.Engine == domain.SQLServer {
				do("CREATE TRIGGER tr_rules ON dbn_rules AFTER INSERT, UPDATE AS SET NOCOUNT ON")
				do("DISABLE TRIGGER tr_rules ON dbn_rules")
				want = "AFTER INSERT, UPDATE"
			} else {
				do("CREATE TRIGGER tr_rules BEFORE INSERT ON dbn_rules FOR EACH ROW SET NEW.n = NEW.n + 1")
			}
			st, err := c.Adapter.Structure(ctx, c.DB, domain.ObjectRef{Database: "dbn_test", Schema: r.pick("dbo", ""), Name: "dbn_rules", Kind: domain.ObjTable})
			if err != nil {
				t.Fatal(err)
			}
			if len(st.Triggers) != 1 || st.Triggers[0].Name != "tr_rules" || st.Triggers[0].Detail != want || st.Triggers[0].Disabled != (srv.Profile.Engine == domain.SQLServer) {
				t.Errorf("triggers: %+v", st.Triggers)
			}
			if srv.Key == "mysql57" { // accepts the clause and discards it
				if len(st.Checks) != 0 {
					t.Errorf("checks: %+v", st.Checks)
				}
			} else if len(st.Checks) != 1 || st.Checks[0].Name != "ck_rules" || !strings.Contains(st.Checks[0].Detail, "5") || st.Checks[0].Disabled {
				t.Errorf("checks: %+v", st.Checks)
			}
		})
	}
}
