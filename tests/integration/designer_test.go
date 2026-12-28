package integration

import (
	"context"
	"strings"
	"testing"

	"dbnyawit/internal/designer"
	"dbnyawit/internal/domain"
)

// Every generated statement runs on every server version.
func TestDesigner(t *testing.T) {
	Need(t)
	for _, srv := range Servers() {
		t.Run(srv.Key, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, srv, nil)
			ctx := context.Background()
			c, _ := r.mgr.Get(r.p.ID)
			schema := r.pick("dbo", "")
			ref := domain.ObjectRef{Database: "dbn_test", Schema: schema, Name: "design ]`t", Kind: domain.ObjTable}
			if r.ms {
				ref.Name = "design ]t"
			}
			renamed := ref
			renamed.Name = "design 'new"
			parent := ref
			parent.Name = "design_parent"
			do := func(ref domain.ObjectRef, op designer.Op) {
				t.Helper()
				ss, err := designer.Generate(ctx, c, ref, op)
				if err != nil {
					t.Fatalf("%s: %v", op.Kind, err)
				}
				r.ok("t", strings.Join(ss, ";\n")+";")
			}
			refuse := func(ref domain.ObjectRef, op designer.Op) {
				t.Helper()
				if ss, err := designer.Generate(ctx, c, ref, op); err == nil {
					t.Errorf("%+v gave %q", op, ss)
				}
			}
			for _, x := range []domain.ObjectRef{ref, renamed, parent} {
				if ss, err := designer.Generate(ctx, c, x, designer.Op{Kind: "drop-table"}); err == nil {
					r.run("t", ss[0])
				}
			}
			str := r.pick("nvarchar(50)", "varchar(50)")
			do(parent, designer.Op{Kind: "create-table", Columns: []designer.Column{{Name: "id", Type: "int", Key: true}}})
			do(ref, designer.Op{Kind: "create-table", Columns: []designer.Column{{Name: "id", Type: "bigint", Key: true, Auto: true}, {Name: "na me", Type: str, Default: "'it''s'"}, {Name: "n", Type: "decimal(12,2)", Nullable: true}}})
			do(ref, designer.Op{Kind: "add-check", Name: "ck_design", Expression: "n >= 0"})
			heap := ref
			heap.Name = "design_heap"
			if ss, _ := designer.Generate(ctx, c, heap, designer.Op{Kind: "drop-table"}); len(ss) == 1 {
				r.run("t", ss[0])
			}
			do(heap, designer.Op{Kind: "create-table", Columns: []designer.Column{{Name: "a", Type: "int"}, {Name: "b", Type: "int"}}})
			do(heap, designer.Op{Kind: "add-primary-key", Name: "pk_design_heap", Keys: []string{"b", "a"}})
			do(heap, designer.Op{Kind: "drop-table"})
			do(ref, designer.Op{Kind: "add-column", Columns: []designer.Column{{Name: "pid", Type: "int", Nullable: true}}})
			do(ref, designer.Op{Kind: "add-foreign-key", Name: "fk_design", Keys: []string{"pid"}, RefSchema: schema, RefTable: parent.Name, RefColumns: []string{"id"}, OnDelete: "SET NULL"})
			do(ref, designer.Op{Kind: "add-index", Name: "ix_n", Keys: []string{"n", "na me"}})
			do(ref, designer.Op{Kind: "add-index", Name: "uq_n", Keys: []string{"n"}, Unique: true})
			do(ref, designer.Op{Kind: "drop-index", Name: "ix_n"})
			do(ref, designer.Op{Kind: "rename-column", Name: "na me", NewName: "title"})
			do(ref, designer.Op{Kind: "change-column", Columns: []designer.Column{{Name: "title", Type: strings.Replace(str, "50", "80", 1), Nullable: true, Default: "'x'"}}})
			st, err := r.meta.Structure(ctx, r.p.ID, ref, true)
			if err != nil {
				t.Fatal(err)
			}
			col, ok := st.Column("title")
			if !ok || !strings.Contains(col.Type, "80") || !col.Nullable || col.Default == nil || !strings.Contains(*col.Default, "x") || len(st.ForeignKeys) != 1 || st.ForeignKeys[0].OnDelete != "SET NULL" || strings.Join(st.Key, "") != "id" {
				t.Fatalf("%+v", st)
			}
			// The listed default is SQL that can be sent back as it is.
			do(ref, designer.Op{Kind: "change-column", Columns: []designer.Column{{Name: "title", Type: str, Nullable: true, Default: *col.Default}}})
			if again, err := r.meta.Structure(ctx, r.p.ID, ref, true); err != nil {
				t.Fatal(err)
			} else if c, _ := again.Column("title"); c.Default == nil || *c.Default != *col.Default {
				t.Errorf("the default changed: %+v", c)
			}
			if r.ms { // unchanged default with a new type
				do(ref, designer.Op{Kind: "change-column", Columns: []designer.Column{{Name: "title", Type: "nvarchar(90)", Nullable: true, Default: *col.Default}}})
			} else {
				r.ok("t", "ALTER TABLE dbn_test.`design ]``t` ADD COLUMN upd TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'a, ''b'''")
				refuse(ref, designer.Op{Kind: "change-column", Columns: []designer.Column{{Name: "upd", Type: "datetime"}}})
				do(ref, designer.Op{Kind: "rename-column", Name: "upd", NewName: "changed"}) // keeps ON UPDATE
				if d, _, _ := c.Adapter.Definition(ctx, c.DB, ref); !strings.Contains(strings.ToUpper(d), "ON UPDATE CURRENT_TIMESTAMP") || !strings.Contains(d, "a, ''b''") {
					t.Errorf("renaming lost options: %s", d)
				}
			}
			do(ref, designer.Op{Kind: "drop-foreign-key", Name: "fk_design"})
			do(ref, designer.Op{Kind: "drop-column", Name: "title"}) // has a default constraint on SQL Server
			do(ref, designer.Op{Kind: "drop-index", Name: "uq_n"})
			do(ref, designer.Op{Kind: "truncate-table"})
			do(ref, designer.Op{Kind: "rename-table", NewName: renamed.Name})
			do(renamed, designer.Op{Kind: "drop-table"})
			do(parent, designer.Op{Kind: "drop-table"})
			for _, k := range []string{"create-schema", "drop-schema"} {
				if op := (designer.Op{Kind: k, Name: "design]s"}); r.ms {
					do(ref, op)
				} else {
					refuse(ref, op)
				}
			}
			refuse(ref, designer.Op{Kind: "add-column", Columns: []designer.Column{{Name: "x", Type: "int); DROP TABLE y; --"}}})
			refuse(ref, designer.Op{Kind: "add-column", Columns: []designer.Column{{Name: "", Type: "int"}}})
			refuse(ref, designer.Op{Kind: "create-table"})
			refuse(ref, designer.Op{Kind: "add-foreign-key", Name: "f", Keys: []string{"a"}, RefSchema: schema, RefTable: "p", RefColumns: []string{"b"}, OnDelete: "CASCADE; DROP"})
		})
	}
}
