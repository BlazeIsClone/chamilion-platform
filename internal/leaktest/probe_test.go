package leaktest

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type tenantTable struct {
	name, col      string
	update, delete bool // app_rw privileges
}

func tenantTables(t *testing.T) []tenantTable {
	t.Helper()
	rows, err := env.Super.Query(context.Background(), `
		SELECT c.relname, a.attname,
		       has_table_privilege('app_rw', c.oid, 'UPDATE'),
		       has_table_privilege('app_rw', c.oid, 'DELETE')
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname IN ('tenant_id', 'workspace_id') AND NOT a.attisdropped
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		  AND has_table_privilege('app_rw', c.oid, 'SELECT')
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (tenantTable, error) {
		var tt tenantTable
		return tt, r.Scan(&tt.name, &tt.col, &tt.update, &tt.delete)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) < 5 {
		t.Fatalf("found only %d tenant tables", len(tables))
	}
	return tables
}

// rwTx runs fn as app_rw with the given RLS context.
func rwTx(t *testing.T, tenant, user uuid.UUID, fn func(tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := env.RW.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // probes never commit
	str := func(id uuid.UUID) string {
		if id == uuid.Nil {
			return ""
		}
		return id.String()
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)",
		str(tenant), str(user)); err != nil {
		t.Fatal(err)
	}
	fn(tx)
}

func count(t *testing.T, tx pgx.Tx, q string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// TestRLSProbe checks isolation directly at the database, independent of the app layer.
func TestRLSProbe(t *testing.T) {
	needDB(t)
	f := newFixture(t)
	aliceID := f.alice.me().User.ID
	tables := tenantTables(t)
	ctx := context.Background()

	// Sanity: B really has rows in each table we probe (else the probe proves nothing).
	for _, tt := range tables {
		var n int
		if err := env.Super.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1",
			pgx.Identifier{tt.name}.Sanitize(), tt.col), f.B.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 && tt.name != "status_history" { // status_history is populated from M1
			t.Errorf("fixture has no rows for B in %s", tt.name)
		}
	}

	t.Run("tenant A sees nothing of B", func(t *testing.T) {
		rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
			for _, tt := range tables {
				tbl := pgx.Identifier{tt.name}.Sanitize()
				if n := count(t, tx, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1", tbl, tt.col), f.B.ID); n != 0 {
					t.Errorf("%s: %d rows of B visible", tt.name, n)
				}
				if n := count(t, tx, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s <> $1", tbl, tt.col), f.A.ID); n != 0 && tt.name != "memberships" {
					t.Errorf("%s: %d foreign rows visible", tt.name, n)
				}
			}
			if n := count(t, tx, "SELECT count(*) FROM workspaces WHERE id = $1", f.B.ID); n != 0 {
				t.Error("workspace B visible")
			}
			if n := count(t, tx, "SELECT count(*) FROM users WHERE id = ANY($1)", []uuid.UUID{f.bobID, f.carolID}); n != 0 {
				t.Error("B's users visible")
			}
		})
	})

	t.Run("tenant A cannot modify B", func(t *testing.T) {
		for _, tt := range tables {
			tbl := pgx.Identifier{tt.name}.Sanitize()
			if tt.update {
				rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
					tag, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s SET %s = %s WHERE %s = $1", tbl, tt.col, tt.col, tt.col), f.B.ID)
					if err == nil && tag.RowsAffected() != 0 {
						t.Errorf("%s: updated %d rows of B", tt.name, tag.RowsAffected())
					}
				})
				// Moving own rows into B must be rejected by WITH CHECK.
				rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
					tag, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s SET %s = $1 WHERE %s = $2", tbl, tt.col, tt.col), f.B.ID, f.A.ID)
					if err == nil && tag.RowsAffected() != 0 {
						t.Errorf("%s: moved %d rows into B", tt.name, tag.RowsAffected())
					}
				})
			}
			if tt.delete {
				rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
					tag, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = $1", tbl, tt.col), f.B.ID)
					if err == nil && tag.RowsAffected() != 0 {
						t.Errorf("%s: deleted %d rows of B", tt.name, tag.RowsAffected())
					}
				})
			}
		}
		rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
			tag, err := tx.Exec(ctx, "UPDATE workspaces SET name = 'pwned' WHERE id = $1", f.B.ID)
			if err == nil && tag.RowsAffected() != 0 {
				t.Error("updated workspace B")
			}
		})
	})

	t.Run("tenant A cannot insert into B", func(t *testing.T) {
		both := []any{f.B.ID, aliceID}
		onlyB := []any{f.B.ID}
		inserts := map[string]struct {
			q    string
			args []any
		}{
			"memberships":       {"INSERT INTO memberships (user_id, workspace_id, role) VALUES ($2, $1, 'owner')", both},
			"workspace_invites": {"INSERT INTO workspace_invites (workspace_id, email, role, token_hash, expires_at, invited_by) VALUES ($1, 'x@example.test', 'admin', decode(repeat('ab', 32), 'hex'), now() + interval '1 day', $2)", both},
			"audit_log":         {"INSERT INTO audit_log (actor_type, tenant_id, action, target_type, target_id, source) VALUES ('user', $1, 'x.y', 'x', 'x', 'ui')", onlyB},
			"status_history":    {"INSERT INTO status_history (tenant_id, entity_type, entity_id, to_status, source) VALUES ($1, 'invoice', gen_random_uuid(), 'sent', 'ui')", onlyB},
		}
		for name, in := range inserts {
			rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
				_, err := tx.Exec(ctx, in.q, in.args...)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
					t.Errorf("%s: insert into B: got %v, want RLS violation (42501)", name, err)
				}
			})
		}
	})

	t.Run("no tenant set sees nothing", func(t *testing.T) {
		rwTx(t, uuid.Nil, uuid.Nil, func(tx pgx.Tx) {
			for _, tbl := range append(tables, tenantTable{name: "workspaces"}, tenantTable{name: "users"}) {
				if n := count(t, tx, "SELECT count(*) FROM "+pgx.Identifier{tbl.name}.Sanitize()); n != 0 {
					t.Errorf("%s: %d rows visible without tenant", tbl.name, n)
				}
			}
		})
	})

	t.Run("app_rw cannot reach admin or migration tables", func(t *testing.T) {
		for _, q := range []string{"SELECT count(*) FROM platform_admins", "SELECT count(*) FROM goose_db_version"} {
			rwTx(t, f.A.ID, aliceID, func(tx pgx.Tx) {
				var n int
				err := tx.QueryRow(ctx, q).Scan(&n)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
					t.Errorf("%s: got %v, want permission denied", q, err)
				}
			})
		}
	})

	t.Run("audit log is append-only", func(t *testing.T) {
		_, err := env.Super.Exec(ctx, "UPDATE audit_log SET action = 'x.y' WHERE tenant_id = $1", f.A.ID)
		if err == nil {
			t.Error("audit_log UPDATE succeeded even for superuser")
		}
		_, err = env.Super.Exec(ctx, "DELETE FROM audit_log WHERE tenant_id = $1", f.A.ID)
		if err == nil {
			t.Error("audit_log DELETE succeeded")
		}
	})
}
