package leaktest

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestWorkspaceLifecycle(t *testing.T) {
	needDB(t)
	s := randSuffix()
	u := as(t, "owner-"+s)
	ws := u.createWorkspace("Shop " + s)

	m := u.me()
	if len(m.Workspaces) != 1 || m.Workspaces[0].ID != ws.ID || m.Workspaces[0].Role != "owner" {
		t.Fatalf("me: %+v", m)
	}
	var counters int
	if err := env.Super.QueryRow(context.Background(),
		"SELECT count(*) FROM workspace_counters WHERE tenant_id = $1 AND next_value = 1", ws.ID).Scan(&counters); err != nil || counters != 2 {
		t.Fatalf("counters: %d %v", counters, err)
	}
	var audits int
	_ = env.Super.QueryRow(context.Background(),
		"SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND action = 'workspace.created'", ws.ID).Scan(&audits)
	if audits != 1 {
		t.Fatalf("workspace.created audit rows: %d", audits)
	}

	c := u.in(ws.ID)
	var got map[string]any
	c.must("PATCH", "/v1/workspace", map[string]any{"invoice_prefix": "PC", "currency": "lkr"}, 200, &got)
	if got["invoice_prefix"] != "PC" || got["currency"] != "LKR" {
		t.Fatalf("patch: %+v", got)
	}
	// Written by the Go audit writer (not a DB function): actor, tenant and source come
	// from the request context.
	var (
		actorType, source string
		actorID           uuid.UUID
	)
	if err := env.Super.QueryRow(context.Background(),
		"SELECT actor_type, actor_id, source FROM audit_log WHERE tenant_id = $1 AND action = 'workspace.updated'",
		ws.ID).Scan(&actorType, &actorID, &source); err != nil {
		t.Fatalf("workspace.updated audit row: %v", err)
	}
	if actorType != "user" || actorID != m.User.ID || source == "" {
		t.Fatalf("workspace.updated audit row: actor_type=%q actor_id=%s source=%q", actorType, actorID, source)
	}
	status, _ := c.do("PATCH", "/v1/workspace", map[string]any{"invoice_prefix": "bad prefix!"})
	if status != 422 {
		t.Fatalf("invalid prefix: %d", status)
	}
	status, _ = c.do("PATCH", "/v1/workspace", `{"nope": 1}`)
	if status != 422 {
		t.Fatalf("unknown field: %d", status)
	}
	status, _ = u.do("POST", "/v1/workspaces", map[string]string{"name": "x", "slug": ws.Slug})
	if status != 409 {
		t.Fatalf("duplicate slug: %d", status)
	}
}

// TestPermissionMatrix checks each role against each tenant endpoint.
func TestPermissionMatrix(t *testing.T) {
	needDB(t)
	s := randSuffix()
	owner := as(t, "own-"+s)
	ws := owner.createWorkspace("Matrix " + s)
	owner = owner.in(ws.ID)
	users := map[string]*client{"owner": owner}
	for _, role := range []string{"admin", "staff", "viewer"} {
		c := as(t, role+"-"+s)
		join(t, owner, c, role)
		users[role] = c.in(ws.ID)
	}
	target := as(t, "target-"+s)
	join(t, owner, target, "viewer")
	targetID := target.me().User.ID

	type check struct {
		method, path string
		body         func(role string) any
		want         map[string]int
	}
	all := func(code int) map[string]int {
		return map[string]int{"owner": code, "admin": code, "staff": code, "viewer": code}
	}
	checks := []check{
		{"GET", "/v1/workspace", nil, all(200)},
		{"GET", "/v1/workspace/members", nil, all(200)},
		{"PATCH", "/v1/workspace", func(string) any { return map[string]string{"name": "Renamed"} },
			map[string]int{"owner": 200, "admin": 200, "staff": 403, "viewer": 403}},
		{"PATCH", "/v1/workspace", func(string) any { return map[string]string{"payment_details_text": "Bank: X"} },
			map[string]int{"owner": 200, "admin": 200, "staff": 403, "viewer": 403}},
		{"GET", "/v1/workspace/invites", nil, map[string]int{"owner": 200, "admin": 200, "staff": 403, "viewer": 403}},
		{"POST", "/v1/workspace/invites", func(role string) any {
			return map[string]string{"email": fmt.Sprintf("new-%s-%s@example.test", role, s), "role": "viewer"}
		}, map[string]int{"owner": 201, "admin": 201, "staff": 403, "viewer": 403}},
		{"PATCH", "/v1/workspace/members/" + targetID.String(), func(string) any { return map[string]string{"role": "staff"} },
			map[string]int{"owner": 204, "admin": 204, "staff": 403, "viewer": 403}},
	}
	for _, ch := range checks {
		for _, role := range []string{"owner", "admin", "staff", "viewer"} {
			t.Run(fmt.Sprintf("%s %s as %s", ch.method, ch.path, role), func(t *testing.T) {
				var body any
				if ch.body != nil {
					body = ch.body(role)
				}
				c := *users[role]
				c.t = t
				status, raw := c.do(ch.method, ch.path, body)
				if status != ch.want[role] {
					t.Errorf("status %d, want %d: %s", status, ch.want[role], raw)
				}
			})
		}
	}

	t.Run("admin cannot grant owner", func(t *testing.T) {
		c := *users["admin"]
		c.t = t
		if st, _ := c.do("PATCH", "/v1/workspace/members/"+targetID.String(), map[string]string{"role": "owner"}); st != 403 {
			t.Errorf("status %d", st)
		}
	})
	t.Run("owner role cannot be invited", func(t *testing.T) {
		c := *users["owner"]
		c.t = t
		if st, _ := c.do("POST", "/v1/workspace/invites", map[string]string{"email": "o@example.test", "role": "owner"}); st != 422 {
			t.Errorf("status %d", st)
		}
	})
}

func ownerCount(t *testing.T, ws uuid.UUID) int {
	t.Helper()
	var n int
	if err := env.Super.QueryRow(context.Background(),
		"SELECT count(*) FROM memberships WHERE workspace_id = $1 AND role = 'owner'", ws).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLastOwner(t *testing.T) {
	needDB(t)
	s := randSuffix()
	o1 := as(t, "o1-"+s)
	ws := o1.createWorkspace("Owners " + s)
	o1 = o1.in(ws.ID)
	o1ID := o1.me().User.ID

	if st, _ := o1.do("PATCH", "/v1/workspace/members/"+o1ID.String(), map[string]string{"role": "admin"}); st != 409 {
		t.Fatalf("demote last owner: %d", st)
	}
	if st, _ := o1.do("DELETE", "/v1/workspace/members/"+o1ID.String(), nil); st != 409 {
		t.Fatalf("last owner leaves: %d", st)
	}

	// Two owners demote each other at the same time: at least one owner must survive.
	for i := range 10 {
		o2 := as(t, fmt.Sprintf("o2-%d-%s", i, s))
		join(t, o1, o2, "admin")
		o2ID := o2.me().User.ID
		o1.must("PATCH", "/v1/workspace/members/"+o2ID.String(), map[string]string{"role": "owner"}, 204, nil)
		o2 = o2.in(ws.ID)

		var wg sync.WaitGroup
		codes := make([]int, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			codes[0], _ = o1.do("PATCH", "/v1/workspace/members/"+o2ID.String(), map[string]string{"role": "staff"})
		}()
		go func() {
			defer wg.Done()
			codes[1], _ = o2.do("PATCH", "/v1/workspace/members/"+o1ID.String(), map[string]string{"role": "staff"})
		}()
		wg.Wait()
		if n := ownerCount(t, ws.ID); n != 1 {
			t.Fatalf("round %d: %d owners after concurrent demotions (codes %v)", i, n, codes)
		}
		// Restore: if o2 won, it makes o1 owner again; then o1 removes o2.
		if codes[1] == 204 {
			o2.must("PATCH", "/v1/workspace/members/"+o1ID.String(), map[string]string{"role": "owner"}, 204, nil)
		}
		o1.must("DELETE", "/v1/workspace/members/"+o2ID.String(), nil, 204, nil)
	}
}

func TestInvites(t *testing.T) {
	needDB(t)
	s := randSuffix()
	owner := as(t, "inv-owner-"+s)
	ws := owner.createWorkspace("Invites " + s)
	owner = owner.in(ws.ID)
	ctx := context.Background()

	t.Run("happy path, single use", func(t *testing.T) {
		u := as(t, "joiner-"+s)
		_, tok := owner.invite(u.email(), "staff")
		u.accept(tok)
		if m := u.me(); len(m.Workspaces) != 1 || m.Workspaces[0].Role != "staff" {
			t.Fatalf("membership: %+v", m)
		}
		if st, _ := u.do("POST", "/v1/invites/accept", map[string]string{"token": tok}); st != 404 {
			t.Fatalf("reuse: %d", st)
		}
	})
	t.Run("wrong email", func(t *testing.T) {
		_, tok := owner.invite("someone-else-"+s+"@example.test", "viewer")
		u := as(t, "intruder-"+s)
		if st, _ := u.do("POST", "/v1/invites/accept", map[string]string{"token": tok}); st != 403 {
			t.Fatalf("status %d", st)
		}
		if len(u.me().Workspaces) != 0 {
			t.Fatal("intruder joined")
		}
	})
	t.Run("expired", func(t *testing.T) {
		u := as(t, "late-"+s)
		id, tok := owner.invite(u.email(), "viewer")
		if _, err := env.Super.Exec(ctx, "UPDATE workspace_invites SET expires_at = now() - interval '1 minute' WHERE id = $1", id); err != nil {
			t.Fatal(err)
		}
		if st, _ := u.do("POST", "/v1/invites/accept", map[string]string{"token": tok}); st != 404 {
			t.Fatalf("status %d", st)
		}
	})
	t.Run("revoked", func(t *testing.T) {
		u := as(t, "revoked-"+s)
		id, tok := owner.invite(u.email(), "viewer")
		owner.must("DELETE", "/v1/workspace/invites/"+id.String(), nil, 204, nil)
		if st, _ := u.do("POST", "/v1/invites/accept", map[string]string{"token": tok}); st != 404 {
			t.Fatalf("status %d", st)
		}
	})
	t.Run("duplicate pending invite", func(t *testing.T) {
		email := "dup-" + s + "@example.test"
		owner.invite(email, "viewer")
		if st, _ := owner.do("POST", "/v1/workspace/invites", map[string]string{"email": email, "role": "viewer"}); st != 409 {
			t.Fatalf("status %d", st)
		}
	})
	t.Run("token is stored hashed", func(t *testing.T) {
		_, tok := owner.invite("hash-"+s+"@example.test", "viewer")
		var n int
		_ = env.Super.QueryRow(ctx, "SELECT count(*) FROM workspace_invites WHERE encode(token_hash, 'escape') LIKE '%' || $1 || '%'", tok).Scan(&n)
		if n != 0 {
			t.Fatal("raw token found in database")
		}
	})
}
