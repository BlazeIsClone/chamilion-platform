package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// WorkOS verifies AuthKit access tokens (RS256, JWKS published per client id) and fetches
// user profiles from the User Management API, since access tokens carry no email.
type WorkOS struct {
	clientID string
	apiKey   string
	issuer   string
	jwks     keyfunc.Keyfunc
	http     *http.Client
	apiBase  string
}

func NewWorkOS(ctx context.Context, clientID, apiKey, issuer string) (*WorkOS, error) {
	jwksURL := "https://api.workos.com/sso/jwks/" + url.PathEscape(clientID)
	kf, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("load workos jwks: %w", err)
	}
	return &WorkOS{
		clientID: clientID, apiKey: apiKey, issuer: issuer, jwks: kf,
		http: &http.Client{Timeout: 10 * time.Second}, apiBase: "https://api.workos.com",
	}, nil
}

func (w *WorkOS) Verify(_ context.Context, raw string) (Identity, error) {
	opts := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired()}
	if w.issuer != "" {
		opts = append(opts, jwt.WithIssuer(w.issuer))
	}
	var c jwt.RegisteredClaims
	if _, err := jwt.ParseWithClaims(raw, &c, w.jwks.Keyfunc, opts...); err != nil || c.Subject == "" {
		return Identity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	return Identity{Subject: c.Subject}, nil
}

func (w *WorkOS) Profile(ctx context.Context, id Identity) (Identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		w.apiBase+"/user_management/users/"+url.PathEscape(id.Subject), nil)
	if err != nil {
		return id, err
	}
	req.Header.Set("Authorization", "Bearer "+w.apiKey)
	resp, err := w.http.Do(req)
	if err != nil {
		return id, fmt.Errorf("workos get user: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return id, fmt.Errorf("workos get user: status %d", resp.StatusCode)
	}
	var u struct {
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return id, fmt.Errorf("workos decode user: %w", err)
	}
	id.Email = u.Email
	id.Name = strings.TrimSpace(u.FirstName + " " + u.LastName)
	return id, nil
}
