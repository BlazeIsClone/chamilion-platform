package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID        uuid.UUID
	Email     string
	Name      string
	CreatedAt time.Time
}

type Workspace struct {
	ID                 uuid.UUID
	Name               string
	Slug               string
	Currency           string
	InvoicePrefix      string
	QuotePrefix        string
	PaymentDetailsText string
	Suspended          bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// WorkspaceSummary is one entry in the caller's workspace switcher.
type WorkspaceSummary struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	Role      Role
	Suspended bool
}

type MemberView struct {
	UserID   uuid.UUID
	Email    string
	Name     string
	Role     Role
	JoinedAt time.Time
}

type Invite struct {
	ID        uuid.UUID
	Email     string
	Role      Role
	ExpiresAt time.Time
	InvitedBy uuid.UUID
	CreatedAt time.Time
}
