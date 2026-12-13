package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Client struct {
	ID        uuid.UUID
	Name      string
	Email     string
	Phone     string
	Address   string
	Notes     string
	Archived  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Patch struct {
	Name     *string
	Email    *string
	Phone    *string
	Address  *string
	Notes    *string
	Archived *bool
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// Apply returns the client with the patch applied, normalized and validated, so create
// and update share one set of rules.
func (c Client) Apply(p Patch) (Client, map[string]string) {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&c.Name, p.Name)
	set(&c.Email, p.Email)
	set(&c.Phone, p.Phone)
	set(&c.Address, p.Address)
	set(&c.Notes, p.Notes)
	c.Email = strings.ToLower(c.Email)
	if p.Archived != nil {
		c.Archived = *p.Archived
	}

	f := map[string]string{}
	if n := len(c.Name); n == 0 || n > 200 {
		f["name"] = "must be 1 to 200 characters"
	}
	if c.Email != "" && (len(c.Email) > 320 || !emailRe.MatchString(c.Email)) {
		f["email"] = "must be a valid email address"
	}
	if len(c.Phone) > 50 {
		f["phone"] = "must be at most 50 characters"
	}
	if len(c.Address) > 1000 {
		f["address"] = "must be at most 1000 characters"
	}
	if len(c.Notes) > 2000 {
		f["notes"] = "must be at most 2000 characters"
	}
	return c, f
}
