package leaktest

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// fixture: two fully populated tenants. The attacker is alice (owner of A); B belongs to bob.
type fixture struct {
	alice, bob, carol *client
	A, B              wsResp
	bobID, carolID    uuid.UUID
	daveInviteID      uuid.UUID // open invite in B
	daveToken         string
	aliceInviteID     uuid.UUID // open invite in A
	secretsB          []string  // strings that must never appear in a response to alice
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s := randSuffix()
	f := &fixture{
		alice: as(t, "alice-"+s),
		bob:   as(t, "bob-"+s),
		carol: as(t, "carol-"+s),
	}
	f.A = f.alice.createWorkspace("Alpha " + s)
	f.B = f.bob.createWorkspace("Bravo " + s)
	f.alice = f.alice.in(f.A.ID)
	f.bob = f.bob.in(f.B.ID)

	join(t, f.bob, f.carol, "staff")
	f.carol = f.carol.in(f.B.ID)
	f.daveInviteID, f.daveToken = f.bob.invite("dave-"+s+"@example.test", "viewer")
	f.aliceInviteID, _ = f.alice.invite("erin-"+s+"@example.test", "viewer")

	f.bobID = f.bob.me().User.ID
	f.carolID = f.carol.me().User.ID
	f.secretsB = []string{
		f.B.ID.String(), f.B.Slug, f.B.Name, f.bobID.String(), f.carolID.String(),
		f.bob.email(), f.carol.email(), f.daveInviteID.String(), "dave-" + s,
	}
	return f
}

// assertNoSecrets fails if a response body mentions anything belonging to tenant B.
func (f *fixture) assertNoSecrets(t *testing.T, label string, body []byte) {
	t.Helper()
	lower := strings.ToLower(string(body))
	for _, s := range f.secretsB {
		if strings.Contains(lower, strings.ToLower(s)) {
			t.Errorf("%s: response leaks tenant B data %q: %s", label, s, body)
		}
	}
}

// snapshotB captures all of tenant B's state (via superuser, bypassing RLS) so attacks can
// be checked for side effects.
func (f *fixture) snapshotB(t *testing.T) string {
	t.Helper()
	var snap string
	err := env.Super.QueryRow(context.Background(), `
		SELECT concat_ws('|',
		  (SELECT to_jsonb(w)::text FROM workspaces w WHERE id = $1),
		  (SELECT jsonb_agg(m ORDER BY user_id)::text FROM memberships m WHERE workspace_id = $1),
		  (SELECT jsonb_agg(i ORDER BY id)::text FROM workspace_invites i WHERE workspace_id = $1),
		  (SELECT jsonb_agg(c ORDER BY kind)::text FROM workspace_counters c WHERE tenant_id = $1),
		  (SELECT count(*)::text FROM audit_log WHERE tenant_id = $1),
		  (SELECT jsonb_agg(u ORDER BY id)::text FROM users u WHERE id IN ($2, $3)))`,
		f.B.ID, f.bobID, f.carolID).Scan(&snap)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}
