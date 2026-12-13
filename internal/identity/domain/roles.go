// Package domain holds identity rules: roles, permissions, membership invariants.
// No I/O and no imports from infra or transport.
package domain

import (
	"fmt"
	"slices"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleStaff  Role = "staff"
	RoleViewer Role = "viewer"
)

func ParseRole(s string) (Role, error) {
	switch r := Role(s); r {
	case RoleOwner, RoleAdmin, RoleStaff, RoleViewer:
		return r, nil
	}
	return "", fmt.Errorf("unknown role %q", s)
}

type Permission string

const (
	PermWorkspaceRead       Permission = "workspace.read"
	PermWorkspaceUpdate     Permission = "workspace.update" // name, prefixes, currency
	PermPaymentDetailsWrite Permission = "workspace.payment_details.write"
	PermWorkspaceDelete     Permission = "workspace.delete"
	PermOwnershipTransfer   Permission = "workspace.ownership.transfer"
	PermMembersRead         Permission = "members.read"
	PermMembersManage       Permission = "members.manage"
	PermInvitesManage       Permission = "invites.manage"
	PermBillingRead         Permission = "billing.read"
	PermBillingWrite        Permission = "billing.write" // quotes, invoices, clients, items
	PermPaymentsRecord      Permission = "payments.record"
)

var (
	viewerPerms = []Permission{PermWorkspaceRead, PermMembersRead, PermBillingRead}
	staffPerms  = append(slices.Clone(viewerPerms), PermBillingWrite, PermPaymentsRecord)
	adminPerms  = append(slices.Clone(staffPerms), PermWorkspaceUpdate, PermPaymentDetailsWrite,
		PermMembersManage, PermInvitesManage)
	ownerPerms = append(slices.Clone(adminPerms), PermWorkspaceDelete, PermOwnershipTransfer)
)

var rolePerms = map[Role][]Permission{
	RoleOwner:  ownerPerms,
	RoleAdmin:  adminPerms,
	RoleStaff:  staffPerms,
	RoleViewer: viewerPerms,
}

func (r Role) Can(p Permission) bool { return slices.Contains(rolePerms[r], p) }

// Permissions returns the role's permissions (for the UI to hide actions it can't take).
func (r Role) Permissions() []Permission { return slices.Clone(rolePerms[r]) }
