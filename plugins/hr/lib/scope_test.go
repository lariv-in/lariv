package lib

import (
	"testing"

	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestPeopleScopeOwnRowsForNonSuperuser(t *testing.T) {
	if got := peopleScope(usersLib.Actor{UserID: 1, Role: RoleSuperuser, Superuser: true}); got != "1=1" {
		t.Fatalf("superuser scope = %q, want 1=1", got)
	}
	for _, tc := range []struct {
		name  string
		actor usersLib.Actor
		want  string
	}{
		{
			name:  "admin role without superuser",
			actor: usersLib.Actor{UserID: 42, Role: usersLib.RoleAdmin, Superuser: false},
			want:  "user_id = 42",
		},
		{
			name:  "employee role",
			actor: usersLib.Actor{UserID: 7, Role: "employee", Superuser: false},
			want:  "user_id = 7",
		},
	} {
		if got := peopleScope(tc.actor); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCanViewExEmployee(t *testing.T) {
	super := usersLib.Actor{UserID: 1, Role: RoleSuperuser, Superuser: true}
	admin := usersLib.Actor{UserID: 2, Role: usersLib.RoleAdmin, Superuser: false}

	if !canViewExEmployee(super, 99) {
		t.Fatal("superuser should view any ex-employee")
	}
	if !canViewExEmployee(admin, 2) {
		t.Fatal("non-superuser should view own ex-employee record")
	}
	if canViewExEmployee(admin, 99) {
		t.Fatal("non-superuser must not view another user's ex-employee record")
	}
}
