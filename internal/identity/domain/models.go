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
	// Shows serial number and warranty fields on invoice lines (decision 0007).
	TrackSerialsWarranties bool
	Suspended              bool
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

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
