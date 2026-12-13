// Package auth verifies bearer tokens. The API never issues tokens itself: users sign in
// with the identity provider (WorkOS AuthKit), or with locally minted tokens in dev mode.
package auth

import (
	"context"
	"errors"
)

var ErrInvalidToken = errors.New("invalid token")

// Identity is who the token says the caller is. Email and Name may be empty when the
// token doesn't carry them; Profile fills them in.
type Identity struct {
	Subject string
	Email   string
	Name    string
}

type Verifier interface {
	// Verify checks signature, expiry, issuer and audience, and returns the identity.
	Verify(ctx context.Context, rawToken string) (Identity, error)
	// Profile returns email and name for a subject. Called only when a user is first seen.
	Profile(ctx context.Context, id Identity) (Identity, error)
}
