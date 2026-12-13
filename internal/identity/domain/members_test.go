package domain

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestRolePermissions(t *testing.T) {
	cases := []struct {
		role Role
		perm Permission
		want bool
	}{
		{RoleViewer, PermBillingRead, true},
		{RoleViewer, PermBillingWrite, false},
		{RoleStaff, PermBillingWrite, true},
		{RoleStaff, PermPaymentsRecord, true},
		{RoleStaff, PermMembersManage, false},
		{RoleAdmin, PermMembersManage, true},
		{RoleAdmin, PermPaymentDetailsWrite, true},
		{RoleAdmin, PermWorkspaceDelete, false},
		{RoleAdmin, PermOwnershipTransfer, false},
		{RoleOwner, PermWorkspaceDelete, true},
		{RoleOwner, PermOwnershipTransfer, true},
		{Role("bogus"), PermWorkspaceRead, false},
	}
	for _, c := range cases {
		if got := c.role.Can(c.perm); got != c.want {
			t.Errorf("%s.Can(%s) = %v, want %v", c.role, c.perm, got, c.want)
		}
	}
}

func TestCheckRoleChange(t *testing.T) {
	owner, owner2, admin, staff := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	one := []Member{{owner, RoleOwner}, {admin, RoleAdmin}, {staff, RoleStaff}}
	two := append([]Member{{owner2, RoleOwner}}, one...)

	cases := []struct {
		name    string
		ms      []Member
		actor   uuid.UUID
		target  uuid.UUID
		newRole Role
		want    error
	}{
		{"last owner cannot demote self", one, owner, owner, RoleAdmin, ErrLastOwner},
		{"owner can demote another owner", two, owner, owner2, RoleAdmin, nil},
		{"owner can promote to owner", one, owner, admin, RoleOwner, nil},
		{"admin cannot promote to owner", one, admin, staff, RoleOwner, ErrOwnerViaTransfer},
		{"admin cannot demote owner", two, admin, owner, RoleStaff, ErrOwnerViaTransfer},
		{"admin can change staff", one, admin, staff, RoleViewer, nil},
		{"staff cannot manage", one, staff, admin, RoleViewer, ErrNotPermitted},
		{"unknown actor", one, uuid.New(), staff, RoleViewer, ErrNotPermitted},
		{"unknown target", one, owner, uuid.New(), RoleViewer, ErrMemberNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := CheckRoleChange(c.ms, c.actor, c.target, c.newRole); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestCheckRemoval(t *testing.T) {
	owner, owner2, admin, staff := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	one := []Member{{owner, RoleOwner}, {admin, RoleAdmin}, {staff, RoleStaff}}
	two := append([]Member{{owner2, RoleOwner}}, one...)

	cases := []struct {
		name          string
		ms            []Member
		actor, target uuid.UUID
		want          error
	}{
		{"last owner cannot leave", one, owner, owner, ErrLastOwner},
		{"owner can leave when another owner exists", two, owner, owner, nil},
		{"staff can leave", one, staff, staff, nil},
		{"staff cannot remove others", one, staff, admin, ErrNotPermitted},
		{"admin removes staff", one, admin, staff, nil},
		{"admin cannot remove owner", two, admin, owner, ErrNotPermitted},
		{"owner cannot remove last owner (self via other path)", one, owner, owner, ErrLastOwner},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := CheckRemoval(c.ms, c.actor, c.target); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestCanInvite(t *testing.T) {
	if CanInvite(RoleOwner, RoleOwner) {
		t.Error("owners must not be invitable")
	}
	if !CanInvite(RoleAdmin, RoleAdmin) || CanInvite(RoleStaff, RoleViewer) {
		t.Error("invite permission matrix wrong")
	}
}
