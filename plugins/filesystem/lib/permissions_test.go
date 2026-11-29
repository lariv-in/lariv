package lib

import (
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestDefaultMasks(t *testing.T) {
	file := ForFile()
	if !file.Has(UserRead|UserWrite|RoleRead|OtherRead) || file.Has(UserExecute|RoleWrite|OtherWrite|AllRead) {
		t.Fatalf("ForFile = %b", file)
	}
	dir := ForDirectory()
	if !dir.Has(UserRead | UserWrite | UserExecute | RoleRead | RoleExecute | OtherRead | OtherExec) {
		t.Fatalf("ForDirectory missing bits: %b", dir)
	}
	if dir.Has(RoleWrite | OtherWrite | AllRead) {
		t.Fatalf("ForDirectory has write or all bits: %b", dir)
	}
	if ForOwner() != UserRead|UserWrite|UserExecute {
		t.Fatalf("ForOwner = %b", ForOwner())
	}
	if Legacy().Has(AllRead|AllWrite|AllExecute) || !Legacy().Has(OtherExec|RoleWrite) {
		t.Fatalf("Legacy = %b", Legacy())
	}
}

func TestAllowsClassesAreExclusive(t *testing.T) {
	anon := usersLib.Actor{}
	someone := usersLib.Actor{UserID: 2}
	userRead := UserRead
	if !userRead.Allows(RightRead, true, false, someone) {
		t.Error("owner should read through user bits")
	}
	if userRead.Allows(RightRead, false, true, someone) {
		t.Error("a role match must not use user bits")
	}
	if userRead.Allows(RightRead, false, false, anon) {
		t.Error("others must not use user bits")
	}

	roleRead := RoleRead
	if !roleRead.Allows(RightRead, false, true, someone) || roleRead.Allows(RightRead, true, true, someone) {
		t.Error("role bits should apply only to a role match that is not the owner")
	}

	other := OtherRead
	if !other.Allows(RightRead, false, false, anon) || other.Allows(RightRead, true, false, someone) {
		t.Error("other bits should apply only to non-owners without a role match")
	}

	all := AllRead
	if !all.Allows(RightRead, true, false, someone) || !all.Allows(RightRead, false, false, anon) {
		t.Error("all bits apply to everyone")
	}
}

func TestSuperuserAlwaysAllowed(t *testing.T) {
	if !Permissions(0).Allows(RightWrite, false, false, usersLib.Actor{UserID: 1, Superuser: true}) {
		t.Fatal("a superuser should pass with no bits set")
	}
	if Permissions(0).Allows(RightRead, false, false, usersLib.Actor{UserID: 1}) {
		t.Fatal("an empty mask should deny a normal actor")
	}
}

func TestNullOwnerAndRoleOnlyMatchOtherOrAll(t *testing.T) {
	node := Node{Permissions: UserRead | RoleRead}
	if nodeAllows(node.Permissions, nil, nil, RightRead, usersLib.Actor{UserID: 9, Role: "x"}) {
		t.Fatal("a null owner must not match user bits, and a null role must not match role bits")
	}
	node.Permissions |= OtherRead
	if !nodeAllows(node.Permissions, nil, nil, RightRead, usersLib.Actor{UserID: 9}) {
		t.Fatal("other bits should apply once set")
	}
}

func TestAuthorizeSetAccessOwnerOrSuperuser(t *testing.T) {
	owner := int64(7)
	n := Node{OwnerID: &owner}
	if err := AuthorizeSetAccess(n, usersLib.Actor{UserID: 7}); err != nil {
		t.Fatalf("owner should set access: %v", err)
	}
	if err := AuthorizeSetAccess(n, usersLib.Actor{UserID: 8}); err == nil {
		t.Fatal("a non-owner should not set access")
	}
	if err := AuthorizeSetAccess(n, usersLib.Actor{UserID: 8, Superuser: true}); err != nil {
		t.Fatalf("superuser should set access: %v", err)
	}
}

func TestSummaryShowsEachClass(t *testing.T) {
	got := (UserRead | UserWrite | OtherRead).Summary()
	want := "user rw- | role --- | other r-- | all ---"
	if got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
}

func TestDescribeFormatsAllRightCombinations(t *testing.T) {
	cases := []struct {
		read, write, exec bool
		want              string
	}{
		{false, false, false, "No Permissions Granted"},
		{true, false, false, "Read only"},
		{false, true, false, "Write only"},
		{false, false, true, "Execute only"},
		{true, true, false, "Read and Write"},
		{true, false, true, "Read and Execute"},
		{false, true, true, "Write and Execute"},
		{true, true, true, "Read, Write and Execute"},
	}
	for _, c := range cases {
		if got := formatRights(c.read, c.write, c.exec); got != c.want {
			t.Errorf("formatRights(%v,%v,%v) = %q, want %q", c.read, c.write, c.exec, got, c.want)
		}
	}

	got := (UserRead | UserWrite | UserExecute | RoleRead | RoleWrite | OtherRead).Describe()
	want := AccessSummary{
		Owner:  "Read, Write and Execute",
		Role:   "Read and Write",
		Others: "Read only",
		All:    "No Permissions Granted",
	}
	if got != want {
		t.Fatalf("Describe() = %+v, want %+v", got, want)
	}
}

func TestRoleOptionsAndParseRole(t *testing.T) {
	app := &core.App{}
	if err := usersLib.InstallRoleCatalog(app); err != nil {
		t.Fatalf("InstallRoleCatalog: %v", err)
	}
	if err := usersLib.RegisterRole(app, usersLib.Role{Name: "editors", Title: "Editors", Description: "Can edit"}); err != nil {
		t.Fatalf("RegisterRole: %v", err)
	}

	opts := roleOptions(app, "editors")
	var values []string
	var selected string
	for _, opt := range opts {
		values = append(values, opt.Value)
		if opt.Selected {
			selected = opt.Value
		}
	}
	want := []string{usersLib.RoleSuperuser, usersLib.RoleUnassigned, usersLib.RoleAdmin, "editors"}
	if !slices.Equal(values, want) {
		t.Fatalf("roleOptions values = %v, want %v", values, want)
	}
	if selected != "editors" {
		t.Fatalf("selected role = %q, want %q", selected, "editors")
	}

	if got, err := parseRole(app, "  "); err != nil || got != nil {
		t.Fatalf("parseRole blank = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := parseRole(app, "admin"); err != nil || got == nil || *got != "admin" {
		t.Fatalf("parseRole admin = (%v, %v), want (&admin, nil)", got, err)
	}
	if got, err := parseRole(app, "editors"); err != nil || got == nil || *got != "editors" {
		t.Fatalf("parseRole editors = (%v, %v), want (&editors, nil)", got, err)
	}
	if got, err := parseRole(app, "random_text"); !isValidation(err, "choose a valid role") || got != nil {
		t.Fatalf("parseRole unknown = (%v, %v), want ValidationError", got, err)
	}
}
