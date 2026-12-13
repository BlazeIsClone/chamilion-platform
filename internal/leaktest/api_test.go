package leaktest

import (
	"slices"
	"strings"
	"testing"

	transport "github.com/blazeisclone/chamilion-platform/internal/transport/http"
)

// attack is one cross-tenant attempt by alice.
type attack struct {
	name string
	c    *client // who sends it (already bound to a workspace header, or not)
	path string  // concrete path
	body any
	want []int // acceptable statuses
}

// leakCase covers one route. Tenant-scoped routes additionally get the automatic
// "alice sends B's workspace id in the header" attack from the runner.
type leakCase struct {
	method, pattern string
	pathForB        func(f *fixture) string // the route path filled with B's ids (tenant routes)
	body            any
	attacks         func(f *fixture) []attack
}

// exempt routes expose no tenant data at all.
var exempt = map[string]string{
	"GET /healthz": "liveness only, no data",
	"GET /config":  "platform brand config, public by design",
}

func static(p string) func(*fixture) string { return func(*fixture) string { return p } }

var leakCases = []leakCase{
	// ---- user scope ----
	{method: "GET", pattern: "/v1/me", attacks: func(f *fixture) []attack {
		return []attack{{name: "me lists only own workspaces", c: f.alice, path: "/v1/me", want: []int{200}}}
	}},
	{method: "POST", pattern: "/v1/workspaces", attacks: func(f *fixture) []attack {
		return []attack{
			{name: "cannot take B's slug", c: f.alice, path: "/v1/workspaces",
				body: map[string]string{"name": "x", "slug": f.B.Slug}, want: []int{409}},
		}
	}},
	{method: "POST", pattern: "/v1/invites/accept", attacks: func(f *fixture) []attack {
		return []attack{
			{name: "B's invite token for someone else", c: f.alice, path: "/v1/invites/accept",
				body: map[string]string{"token": f.daveToken}, want: []int{403, 404}},
			{name: "garbage token", c: f.alice, path: "/v1/invites/accept",
				body: map[string]string{"token": "AAAA"}, want: []int{404}},
		}
	}},

	// ---- tenant scope ----
	{method: "GET", pattern: "/v1/workspace", pathForB: static("/v1/workspace")},
	{method: "PATCH", pattern: "/v1/workspace", pathForB: static("/v1/workspace"),
		body: map[string]string{"name": "pwned", "payment_details_text": "pwned"}},
	{method: "GET", pattern: "/v1/workspace/members", pathForB: static("/v1/workspace/members"),
		attacks: func(f *fixture) []attack {
			return []attack{{name: "own member list excludes B", c: f.alice, path: "/v1/workspace/members", want: []int{200}}}
		}},
	{method: "PATCH", pattern: "/v1/workspace/members/{userId}",
		pathForB: func(f *fixture) string { return "/v1/workspace/members/" + f.carolID.String() },
		body:     map[string]string{"role": "viewer"},
		attacks: func(f *fixture) []attack {
			return []attack{{name: "B's member id via own workspace", c: f.alice,
				path: "/v1/workspace/members/" + f.carolID.String(), body: map[string]string{"role": "viewer"}, want: []int{404}}}
		}},
	{method: "DELETE", pattern: "/v1/workspace/members/{userId}",
		pathForB: func(f *fixture) string { return "/v1/workspace/members/" + f.carolID.String() },
		attacks: func(f *fixture) []attack {
			return []attack{{name: "B's member id via own workspace", c: f.alice,
				path: "/v1/workspace/members/" + f.carolID.String(), want: []int{404}}}
		}},
	{method: "GET", pattern: "/v1/workspace/invites", pathForB: static("/v1/workspace/invites"),
		attacks: func(f *fixture) []attack {
			return []attack{{name: "own invite list excludes B", c: f.alice, path: "/v1/workspace/invites", want: []int{200}}}
		}},
	{method: "POST", pattern: "/v1/workspace/invites", pathForB: static("/v1/workspace/invites"),
		body: map[string]string{"email": "mallory@example.test", "role": "admin"}},
	{method: "DELETE", pattern: "/v1/workspace/invites/{inviteId}",
		pathForB: func(f *fixture) string { return "/v1/workspace/invites/" + f.daveInviteID.String() },
		attacks: func(f *fixture) []attack {
			return []attack{{name: "B's invite id via own workspace", c: f.alice,
				path: "/v1/workspace/invites/" + f.daveInviteID.String(), want: []int{404}}}
		}},
}

func key(method, pattern string) string { return method + " " + pattern }

// TestLeakCoverage fails when a route has neither a leak case nor an exemption.
func TestLeakCoverage(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range leakCases {
		k := key(c.method, c.pattern)
		if covered[k] {
			t.Errorf("duplicate leak case for %s", k)
		}
		covered[k] = true
	}
	srvRoutes := (&transport.Server{}).Routes()
	known := map[string]bool{}
	for _, r := range srvRoutes {
		k := key(r.Method, r.Pattern)
		known[k] = true
		_, isExempt := exempt[k]
		switch {
		case covered[k] && isExempt:
			t.Errorf("%s is both covered and exempt", k)
		case !covered[k] && !isExempt:
			t.Errorf("route %s has no cross-tenant leak case: add one to leakCases or an exemption with a reason", k)
		case isExempt && r.Scope != transport.ScopePublic:
			t.Errorf("%s is exempt but not public; authenticated routes must have a leak case", k)
		}
		if r.Scope == transport.ScopeTenant {
			for _, c := range leakCases {
				if key(c.method, c.pattern) == k && c.pathForB == nil {
					t.Errorf("tenant route %s needs pathForB for the header attack", k)
				}
			}
		}
	}
	for k := range covered {
		if !known[k] {
			t.Errorf("leak case %s matches no route", k)
		}
	}
}

func TestCrossTenantAPI(t *testing.T) {
	needDB(t)
	f := newFixture(t)
	scopes := map[string]transport.Scope{}
	for _, r := range server.Routes() {
		scopes[key(r.Method, r.Pattern)] = r.Scope
	}

	for _, lc := range leakCases {
		var attacks []attack
		if scopes[key(lc.method, lc.pattern)] == transport.ScopeTenant {
			p := lc.pathForB(f)
			attacks = append(attacks,
				attack{name: "header = B's workspace", c: f.alice.in(f.B.ID), path: p, body: lc.body, want: []int{404}},
				attack{name: "no workspace header", c: f.alice.inRaw(""), path: p, body: lc.body, want: []int{404}},
				attack{name: "malformed workspace header", c: f.alice.inRaw("not-a-uuid"), path: p, body: lc.body, want: []int{404}},
				attack{name: "unauthenticated", c: &client{t: t, handle: "anon", ws: f.B.ID.String()}, path: p, body: lc.body, want: []int{401}},
			)
		}
		if lc.attacks != nil {
			attacks = append(attacks, lc.attacks(f)...)
		}
		for _, a := range attacks {
			t.Run(key(lc.method, lc.pattern)+"/"+a.name, func(t *testing.T) {
				a.c.t = t
				before := f.snapshotB(t)
				status, body := a.c.do(lc.method, a.path, a.body)
				if !slices.Contains(a.want, status) {
					t.Errorf("status %d, want one of %v: %s", status, a.want, body)
				}
				f.assertNoSecrets(t, a.name, body)
				if after := f.snapshotB(t); after != before {
					t.Errorf("tenant B state changed:\nbefore %s\nafter  %s", before, after)
				}
			})
		}
	}
}

// A removed member loses access on the very next request.
func TestRemovedMemberLosesAccess(t *testing.T) {
	needDB(t)
	f := newFixture(t)
	f.carol.must("GET", "/v1/workspace", nil, 200, nil)
	f.bob.must("DELETE", "/v1/workspace/members/"+f.carolID.String(), nil, 204, nil)
	status, body := f.carol.do("GET", "/v1/workspace", nil)
	if status != 404 {
		t.Fatalf("removed member got %d: %s", status, body)
	}
	if m := f.carol.me(); len(m.Workspaces) != 0 {
		t.Fatalf("removed member still lists workspaces: %+v", m.Workspaces)
	}
	if strings.Contains(string(body), f.B.Name) {
		t.Fatal("leaked workspace name")
	}
}
