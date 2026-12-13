package domain

import (
	"errors"

	"github.com/google/uuid"
)

var (
	ErrLastOwner        = errors.New("a workspace must keep at least one owner")
	ErrNotPermitted     = errors.New("not permitted")
	ErrMemberNotFound   = errors.New("member not found")
	ErrOwnerViaTransfer = errors.New("owner role can only be granted by an owner")
)

type Member struct {
	UserID uuid.UUID
	Role   Role
}

func ownerCount(ms []Member) int {
	n := 0
	for _, m := range ms {
		if m.Role == RoleOwner {
			n++
		}
	}
	return n
}

func find(ms []Member, id uuid.UUID) (Member, bool) {
	for _, m := range ms {
		if m.UserID == id {
			return m, true
		}
	}
	return Member{}, false
}

// CheckRoleChange validates actor changing target's role to newRole, given every
// current member of the workspace.
//
// Rules: needs members.manage; only owners may touch owners or grant owner;
// the last owner can never be demoted.
func CheckRoleChange(members []Member, actor uuid.UUID, target uuid.UUID, newRole Role) error {
	a, ok := find(members, actor)
	if !ok || !a.Role.Can(PermMembersManage) {
		return ErrNotPermitted
	}
	t, ok := find(members, target)
	if !ok {
		return ErrMemberNotFound
	}
	if (t.Role == RoleOwner || newRole == RoleOwner) && a.Role != RoleOwner {
		return ErrOwnerViaTransfer
	}
	if t.Role == RoleOwner && newRole != RoleOwner && ownerCount(members) <= 1 {
		return ErrLastOwner
	}
	return nil
}

// CheckRemoval validates actor removing target. Anyone may remove themselves (leave);
// otherwise members.manage is needed and only owners may remove owners.
// The last owner can never be removed.
func CheckRemoval(members []Member, actor uuid.UUID, target uuid.UUID) error {
	a, ok := find(members, actor)
	if !ok {
		return ErrNotPermitted
	}
	t, ok := find(members, target)
	if !ok {
		return ErrMemberNotFound
	}
	if actor != target {
		if !a.Role.Can(PermMembersManage) {
			return ErrNotPermitted
		}
		if t.Role == RoleOwner && a.Role != RoleOwner {
			return ErrNotPermitted
		}
	}
	if t.Role == RoleOwner && ownerCount(members) <= 1 {
		return ErrLastOwner
	}
	return nil
}

// CanInvite reports whether actorRole may invite someone with role invitee.
// Owners are never invited (ownership is transferred), and admins can invite up to admin.
func CanInvite(actorRole, invitee Role) bool {
	return actorRole.Can(PermInvitesManage) && invitee != RoleOwner
}
