// Package identity is the context's published API: the only identity package other
// contexts may import. It must not import identity/app or identity/infra, so that
// depending on it never pulls in identity's use cases or storage.
package identity

import (
	"context"

	"github.com/blazeisclone/chamilion-platform/internal/identity/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

type (
	Role       = domain.Role
	Permission = domain.Permission
)

const (
	RoleOwner  = domain.RoleOwner
	RoleAdmin  = domain.RoleAdmin
	RoleStaff  = domain.RoleStaff
	RoleViewer = domain.RoleViewer

	PermWorkspaceRead       = domain.PermWorkspaceRead
	PermWorkspaceUpdate     = domain.PermWorkspaceUpdate
	PermPaymentDetailsWrite = domain.PermPaymentDetailsWrite
	PermWorkspaceDelete     = domain.PermWorkspaceDelete
	PermOwnershipTransfer   = domain.PermOwnershipTransfer
	PermMembersRead         = domain.PermMembersRead
	PermMembersManage       = domain.PermMembersManage
	PermInvitesManage       = domain.PermInvitesManage
	PermBillingRead         = domain.PermBillingRead
	PermBillingWrite        = domain.PermBillingWrite
	PermPaymentsRecord      = domain.PermPaymentsRecord
)

// The role comes from the request context, set only after membership was validated, so
// a caller cannot claim a role it does not hold.
func Require(ctx context.Context, p Permission) error {
	if !domain.Role(reqctx.Role(ctx)).Can(p) {
		return errs.Forbidden("forbidden", "your role does not allow this action")
	}
	return nil
}
