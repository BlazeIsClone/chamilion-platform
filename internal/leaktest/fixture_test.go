package leaktest

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fixture struct {
	alice, bob, carol *client
	A, B              wsResp
	bobID, carolID    uuid.UUID
	daveInviteID      uuid.UUID
	daveToken         string
	aliceInviteID     uuid.UUID
	secretsB          []string

	clientA, itemA            uuid.UUID
	clientB, itemB            uuid.UUID
	draftB, issuedB, paymentB uuid.UUID
}

type idResp struct {
	ID uuid.UUID `json:"id"`
}

type invoiceResp struct {
	ID       uuid.UUID `json:"id"`
	Number   string    `json:"number"`
	Status   string    `json:"status"`
	Payments []idResp  `json:"payments"`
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
	var r idResp
	f.alice.must("POST", "/v1/clients", map[string]any{"name": "Alpha client " + s}, 201, &r)
	f.clientA = r.ID
	f.alice.must("POST", "/v1/items", map[string]any{"kind": "product", "name": "Alpha item " + s, "unit_price": 100}, 201, &r)
	f.itemA = r.ID

	f.bob.must("POST", "/v1/clients", map[string]any{"name": "Bravo client " + s, "email": "bravo-client-" + s + "@example.test",
		"phone": "+94 77 " + s, "address": "Bravo street " + s}, 201, &r)
	f.clientB = r.ID
	f.bob.must("PATCH", "/v1/workspace", map[string]any{"track_serials_warranties": true}, 200, nil)
	f.bob.must("POST", "/v1/items", map[string]any{"kind": "product", "name": "Bravo item " + s,
		"sku": "SKU-" + s, "unit_price": 123456, "default_warranty_months": 12}, 201, &r)
	f.itemB = r.ID
	f.bob.must("POST", "/v1/invoices", map[string]any{"client_id": f.clientB, "notes": "Bravo draft " + s,
		"lines": []map[string]any{{"item_id": f.itemB, "quantity": 1, "serial_number": "SN-draft-" + s}}}, 201, &r)
	f.draftB = r.ID
	f.bob.must("POST", "/v1/invoices", map[string]any{"client_id": f.clientB, "notes": "Bravo issued " + s,
		"lines": []map[string]any{{"item_id": f.itemB, "quantity": 2, "serial_number": "SN-issued-" + s}}}, 201, &r)
	f.issuedB = r.ID
	var inv invoiceResp
	f.bob.must("POST", "/v1/invoices/"+f.issuedB.String()+"/issue", nil, 200, &inv)
	f.bob.must("POST", "/v1/invoices/"+f.issuedB.String()+"/payments",
		map[string]any{"amount": 1000, "method": "cash", "reference": "Bravo receipt " + s}, 201, &inv)
	f.paymentB = inv.Payments[0].ID

	f.secretsB = []string{
		f.B.ID.String(), f.B.Slug, f.B.Name, f.bobID.String(), f.carolID.String(),
		f.bob.email(), f.carol.email(), f.daveInviteID.String(), "dave-" + s,
		f.clientB.String(), f.itemB.String(), f.draftB.String(), f.issuedB.String(), f.paymentB.String(),
		"Bravo client", "Bravo item", "Bravo draft", "Bravo issued", "Bravo street", "Bravo receipt",
		"SKU-" + s, "SN-draft-" + s, "SN-issued-" + s,
	}
	return f
}

func (f *fixture) assertNoSecrets(t *testing.T, label string, body []byte) {
	t.Helper()
	lower := strings.ToLower(string(body))
	for _, s := range f.secretsB {
		if strings.Contains(lower, strings.ToLower(s)) {
			t.Errorf("%s: response leaks tenant B data %q: %s", label, s, body)
		}
	}
}

// Read as superuser, bypassing RLS, so attacks are checked for side effects too, not just
// for what they return.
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
		  (SELECT jsonb_agg(c ORDER BY id)::text FROM clients c WHERE tenant_id = $1),
		  (SELECT jsonb_agg(i ORDER BY id)::text FROM items i WHERE tenant_id = $1),
		  (SELECT jsonb_agg(i ORDER BY id)::text FROM invoices i WHERE tenant_id = $1),
		  (SELECT jsonb_agg(l ORDER BY id)::text FROM invoice_lines l WHERE tenant_id = $1),
		  (SELECT jsonb_agg(p ORDER BY id)::text FROM payments p WHERE tenant_id = $1),
		  (SELECT count(*)::text FROM status_history WHERE tenant_id = $1),
		  (SELECT jsonb_agg(u ORDER BY id)::text FROM users u WHERE id IN ($2, $3)))`,
		f.B.ID, f.bobID, f.carolID).Scan(&snap)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}
