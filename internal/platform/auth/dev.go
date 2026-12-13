package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	devIssuer   = "dev-auth"
	devAudience = "app-api-dev"
)

// Anyone with the shared secret can mint any identity, so config refuses this mode in
// staging and production.
type Dev struct{ secret []byte }

func NewDev(secret string) *Dev { return &Dev{secret: []byte(secret)} }

type devClaims struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	jwt.RegisteredClaims
}

func (d *Dev) Mint(subject, email, name string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := devClaims{Email: email, Name: name, RegisteredClaims: jwt.RegisteredClaims{
		Subject: subject, Issuer: devIssuer, Audience: jwt.ClaimStrings{devAudience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(d.secret)
}

func (d *Dev) Verify(_ context.Context, raw string) (Identity, error) {
	var c devClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return d.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(devIssuer),
		jwt.WithAudience(devAudience), jwt.WithExpirationRequired())
	if err != nil || c.Subject == "" {
		return Identity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	return Identity{Subject: c.Subject, Email: c.Email, Name: c.Name}, nil
}

func (d *Dev) Profile(_ context.Context, id Identity) (Identity, error) { return id, nil }
