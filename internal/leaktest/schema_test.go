package leaktest

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Every SECURITY DEFINER function must be listed here after a security review.
var allowedDefinerFuncs = []string{
	"app_accept_invite", "app_create_workspace", "app_find_user_id", "app_upsert_user",
}

// TestSchemaGuard enforces that tenant isolation can't be forgotten by a future migration.
func TestSchemaGuard(t *testing.T) {
	needDB(t)
	ctx := context.Background()

	rows, err := env.Super.Query(ctx, `
		SELECT c.relname,
		       c.relrowsecurity,
		       c.relforcerowsecurity,
		       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid) AS policies,
		       has_table_privilege('app_rw', c.oid, 'SELECT,INSERT,UPDATE,DELETE') AS rw_access,
		       EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND NOT a.attisdropped
		               AND a.attname IN ('tenant_id', 'workspace_id')) AS tenant_col,
		       pg_get_userbyid(c.relowner) AS owner
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var (
			name, owner                     string
			rls, force, rwAccess, tenantCol bool
			policies                        int
		)
		if err := rows.Scan(&name, &rls, &force, &policies, &rwAccess, &tenantCol, &owner); err != nil {
			t.Fatal(err)
		}
		n++
		if owner != "app_migrate" {
			t.Errorf("table %s owned by %s, want app_migrate", name, owner)
		}
		if name == "goose_db_version" {
			if rwAccess {
				t.Errorf("app_rw must not access goose_db_version")
			}
			continue
		}
		if (rwAccess || tenantCol) && (!rls || !force) {
			t.Errorf("table %s: RLS enabled=%v forced=%v; every app table needs ENABLE + FORCE ROW LEVEL SECURITY", name, rls, force)
		}
		if rwAccess && policies == 0 {
			t.Errorf("table %s is reachable by app_rw but has no RLS policy", name)
		}
	}
	if n < 8 {
		t.Fatalf("schema guard saw only %d tables; query is broken", n)
	}

	// Role attributes.
	for _, r := range []struct {
		role   string
		bypass bool
	}{{"app_rw", false}, {"app_migrate", false}, {"app_admin", true}, {"app_definer", true}} {
		var super, bypass, login bool
		if err := env.Super.QueryRow(ctx,
			`SELECT rolsuper, rolbypassrls, rolcanlogin FROM pg_roles WHERE rolname = $1`, r.role).
			Scan(&super, &bypass, &login); err != nil {
			t.Fatalf("role %s: %v", r.role, err)
		}
		if super || bypass != r.bypass {
			t.Errorf("role %s: superuser=%v bypassrls=%v (want bypassrls=%v)", r.role, super, bypass, r.bypass)
		}
		if r.role == "app_definer" && login {
			t.Error("app_definer must be NOLOGIN")
		}
	}

	// SECURITY DEFINER functions: allowlisted, owned by app_definer, pinned search_path,
	// and not executable by PUBLIC.
	frows, err := env.Super.Query(ctx, `
		SELECT p.proname, pg_get_userbyid(p.proowner), coalesce(array_to_string(p.proconfig, ','), ''),
		       has_function_privilege('public', p.oid, 'EXECUTE')
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = 'public' AND p.prosecdef`)
	if err != nil {
		t.Fatal(err)
	}
	defer frows.Close()
	for frows.Next() {
		var name, owner, cfg string
		var publicExec bool
		if err := frows.Scan(&name, &owner, &cfg, &publicExec); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(allowedDefinerFuncs, name) {
			t.Errorf("SECURITY DEFINER function %s is not allowlisted; review it and add it to allowedDefinerFuncs", name)
		}
		if owner != "app_definer" {
			t.Errorf("SECURITY DEFINER function %s owned by %s, want app_definer", name, owner)
		}
		if !strings.Contains(cfg, "search_path=") {
			t.Errorf("SECURITY DEFINER function %s must pin search_path", name)
		}
		if publicExec {
			t.Errorf("SECURITY DEFINER function %s is executable by PUBLIC", name)
		}
	}
}
