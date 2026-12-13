package leaktest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/identity/app"
	"github.com/blazeisclone/chamilion-platform/internal/identity/infra"
	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
	"github.com/blazeisclone/chamilion-platform/internal/platform/brand"
	"github.com/blazeisclone/chamilion-platform/internal/testdb"
	transport "github.com/blazeisclone/chamilion-platform/internal/transport/http"
)

var (
	env    *testdb.Env
	srv    *httptest.Server
	server *transport.Server
	dev    = auth.NewDev("test-secret-0123456789abcdef")
)

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run()) // DB tests call needDB and skip
	}
	// Server logs are noise in a passing run. Set APP_TEST_LOG=1 to see them when debugging.
	logOut := io.Discard
	if os.Getenv("APP_TEST_LOG") != "" {
		logOut = os.Stderr
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(logOut, nil)))
	ctx := context.Background()
	var err error
	if env, err = testdb.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "leaktest: database setup failed:", err)
		os.Exit(1)
	}
	identity := app.NewService(infra.NewStore(env.RW), dev, 7*24*time.Hour, "http://app.test")
	server = transport.NewServer(identity, dev, testBrand(), func(*http.Request) error { return nil })
	srv = httptest.NewServer(server.Handler())
	code := m.Run()
	srv.Close()
	env.Close()
	os.Exit(code)
}

func needDB(t *testing.T) {
	t.Helper()
	if env == nil {
		t.Skip("database tests skipped in -short mode")
	}
}

func testBrand() brand.Brand {
	return brand.Brand{ProductName: "Test Brand", AppURL: "http://app.test", PublicInvoiceURL: "http://app.test/i",
		APIURL: "http://api.test", ShowPlatformFooter: true}
}

func randSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- HTTP client helpers ----

type client struct {
	t      *testing.T
	handle string
	token  string
	ws     string
}

// as returns a client authenticated as a dev user. Handles are suffixed per test run
// so fixtures never collide.
func as(t *testing.T, handle string) *client {
	t.Helper()
	tok, err := dev.Mint("dev|"+handle, handle+"@example.test", handle, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, handle: handle, token: tok}
}

func (c *client) in(ws uuid.UUID) *client {
	cp := *c
	cp.ws = ws.String()
	return &cp
}

func (c *client) inRaw(ws string) *client {
	cp := *c
	cp.ws = ws
	return &cp
}

func (c *client) email() string { return c.handle + "@example.test" }

func (c *client) do(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var rdr io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rdr = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, srv.URL+path, rdr)
	if err != nil {
		c.t.Fatal(err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.ws != "" {
		req.Header.Set(transport.WorkspaceHeader, c.ws)
	}
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

// must performs a request, asserts the status and decodes the response into out (if non-nil).
func (c *client) must(method, path string, body any, want int, out any) {
	c.t.Helper()
	status, raw := c.do(method, path, body)
	if status != want {
		c.t.Fatalf("%s %s as %s: status %d, want %d: %s", method, path, c.handle, status, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("decode %s %s: %v: %s", method, path, err, raw)
		}
	}
}

type wsResp struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
}

type meResp struct {
	User struct {
		ID    uuid.UUID `json:"id"`
		Email string    `json:"email"`
	} `json:"user"`
	Workspaces []struct {
		ID   uuid.UUID `json:"id"`
		Role string    `json:"role"`
	} `json:"workspaces"`
}

type inviteResp struct {
	ID   uuid.UUID `json:"id"`
	Link string    `json:"link"`
}

func (c *client) createWorkspace(name string) wsResp {
	c.t.Helper()
	var ws wsResp
	c.must("POST", "/v1/workspaces", map[string]string{"name": name, "slug": "ws-" + randSuffix()}, 201, &ws)
	return ws
}

func (c *client) me() meResp {
	c.t.Helper()
	var m meResp
	c.must("GET", "/v1/me", nil, 200, &m)
	return m
}

// invite creates an invite in c's active workspace and returns its id and raw token.
func (c *client) invite(email, role string) (uuid.UUID, string) {
	c.t.Helper()
	var inv inviteResp
	c.must("POST", "/v1/workspace/invites", map[string]string{"email": email, "role": role}, 201, &inv)
	i := strings.LastIndex(inv.Link, "/invite/")
	if i < 0 {
		c.t.Fatalf("invite link has no token: %q", inv.Link)
	}
	return inv.ID, inv.Link[i+len("/invite/"):]
}

func (c *client) accept(token string) {
	c.t.Helper()
	c.must("POST", "/v1/invites/accept", map[string]string{"token": token}, 200, nil)
}

// join makes `member` part of `owner`'s active workspace with the given role.
func join(t *testing.T, owner, member *client, role string) {
	t.Helper()
	_, tok := owner.invite(member.email(), role)
	member.accept(tok)
}
