package lib

import (
	"errors"
	"fmt"
	"strings"

	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Permissions are Unix-style access bits for one node. They match the Rust NodePermissions
// layout, so stored values carry over. Unknown bits are kept as they are.
type Permissions int32

// Unix-style 12-bit permission flags: owner (bits 0–2), role (bits 3–5),
// other (bits 6–8), and all (bits 9–11). The All* bits apply to every actor.
const (
	UserRead    Permissions = 1 << 0
	UserWrite   Permissions = 1 << 1
	UserExecute Permissions = 1 << 2
	RoleRead    Permissions = 1 << 3
	RoleWrite   Permissions = 1 << 4
	RoleExecute Permissions = 1 << 5
	OtherRead   Permissions = 1 << 6
	OtherWrite  Permissions = 1 << 7
	OtherExec   Permissions = 1 << 8
	AllRead     Permissions = 1 << 9
	AllWrite    Permissions = 1 << 10
	AllExecute  Permissions = 1 << 11
)

// Right is one access right checked on a node.
type Right int

// Access rights corresponding to the read, write, and execute permission bits.
const (
	RightRead Right = iota
	RightWrite
	RightExecute
)

// ForOwner is the owner-only preset: the owner can view, change, and use. Nobody else can.
func ForOwner() Permissions {
	return UserRead | UserWrite | UserExecute
}

// DefaultNew is the seed for new items: owner full access, role read.
func DefaultNew() Permissions {
	return ForOwner() | RoleRead
}

// Legacy is the fully open preset (0777: User/Role/Other read, write, execute; All bits unset),
// used for items created by services without an actor.
func Legacy() Permissions {
	return UserRead | UserWrite | UserExecute |
		RoleRead | RoleWrite | RoleExecute |
		OtherRead | OtherWrite | OtherExec
}

// Allows reports whether an actor holds right. A superuser always does. Otherwise the
// class is exclusive: the owner uses only user bits, a role match uses only role bits,
// and everyone else uses only other bits. The all bits apply to everyone.
func (p Permissions) Allows(right Right, isOwner, inGroup bool, actor usersLib.Actor) bool {
	if actor.Superuser {
		return true
	}
	if p&allFlag(right) != 0 {
		return true
	}
	var class Permissions
	switch {
	case isOwner:
		class = userFlag(right)
	case inGroup:
		class = roleFlag(right)
	default:
		class = otherFlag(right)
	}
	return p&class != 0
}

// Has reports whether every bit in bits is set.
func (p Permissions) Has(bits Permissions) bool {
	return p&bits == bits
}

// AccessSummary holds human-readable permission descriptions for each access class.
type AccessSummary struct {
	Owner  string
	Role   string
	Others string
	All    string
}

// Describe formats the permissions of each class in plain English.
func (p Permissions) Describe() AccessSummary {
	return AccessSummary{
		Owner:  formatRights(p.Has(UserRead), p.Has(UserWrite), p.Has(UserExecute)),
		Role:   formatRights(p.Has(RoleRead), p.Has(RoleWrite), p.Has(RoleExecute)),
		Others: formatRights(p.Has(OtherRead), p.Has(OtherWrite), p.Has(OtherExec)),
		All:    formatRights(p.Has(AllRead), p.Has(AllWrite), p.Has(AllExecute)),
	}
}

func formatRights(read, write, execute bool) string {
	var parts []string
	if read {
		parts = append(parts, "Read")
	}
	if write {
		parts = append(parts, "Write")
	}
	if execute {
		parts = append(parts, "Execute")
	}
	switch len(parts) {
	case 0:
		return "No Permissions Granted"
	case 1:
		return parts[0] + " only"
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return parts[0] + ", " + parts[1] + " and " + parts[2]
	}
}

// Summary is the Unix-style view of the bits, for example "user rw- | role r-- | other r-- | all ---".
func (p Permissions) Summary() string {
	triple := func(read, write, execute Permissions) string {
		var b strings.Builder
		for _, pair := range []struct {
			bit Permissions
			ch  byte
		}{{read, 'r'}, {write, 'w'}, {execute, 'x'}} {
			if p.Has(pair.bit) {
				b.WriteByte(pair.ch)
			} else {
				b.WriteByte('-')
			}
		}
		return b.String()
	}
	return fmt.Sprintf("user %s | role %s | other %s | all %s",
		triple(UserRead, UserWrite, UserExecute),
		triple(RoleRead, RoleWrite, RoleExecute),
		triple(OtherRead, OtherWrite, OtherExec),
		triple(AllRead, AllWrite, AllExecute))
}

func userFlag(right Right) Permissions {
	return [...]Permissions{UserRead, UserWrite, UserExecute}[right]
}

func roleFlag(right Right) Permissions {
	return [...]Permissions{RoleRead, RoleWrite, RoleExecute}[right]
}

func otherFlag(right Right) Permissions {
	return [...]Permissions{OtherRead, OtherWrite, OtherExec}[right]
}

func allFlag(right Right) Permissions {
	return [...]Permissions{AllRead, AllWrite, AllExecute}[right]
}

// ErrForbidden is returned when the actor lacks the needed right.
var ErrForbidden = errors.New("you do not have access to this item")

// Access is the owner, role, and permission bits of one document or template.
type Access struct {
	// OwnerID is the owning user's ID, or nil when unowned.
	OwnerID *int64
	// Role is the role name matched against actor.Role, or nil when unset.
	Role *string
	// Permissions stores the Unix-style access bitmask for the item.
	Permissions Permissions
}

// Allows reports whether actor holds right on the item.
func (a Access) Allows(right Right, actor usersLib.Actor) bool {
	isOwner := actor.UserID != 0 && a.OwnerID != nil && *a.OwnerID == actor.UserID
	inGroup := actor.Role != "" && a.Role != nil && *a.Role == actor.Role
	return a.Permissions.Allows(right, isOwner, inGroup, actor)
}

func (a Access) require(right Right, actor usersLib.Actor) error {
	if a.Allows(right, actor) {
		return nil
	}
	return ErrForbidden
}

// AuthorizeView needs read.
func AuthorizeView(a Access, actor usersLib.Actor) error { return a.require(RightRead, actor) }

// AuthorizeChange needs write. Used for edit, restore, and delete.
func AuthorizeChange(a Access, actor usersLib.Actor) error { return a.require(RightWrite, actor) }

// AuthorizeUse needs execute. Used to apply a template to a document.
func AuthorizeUse(a Access, actor usersLib.Actor) error { return a.require(RightExecute, actor) }

// AuthorizeSetAccess: only the owner or a superuser may replace owner, role, and bits.
func AuthorizeSetAccess(a Access, actor usersLib.Actor) error {
	if actor.Superuser || (actor.UserID != 0 && a.OwnerID != nil && *a.OwnerID == actor.UserID) {
		return nil
	}
	return ErrForbidden
}

// accessPredicate returns a SQL condition that is true for rows of alias where actor holds
// right, using the same exclusive-class rule as Allows. Placeholders start at argStart.
func accessPredicate(alias string, right Right, actor usersLib.Actor, argStart int) (string, []any) {
	if actor.Superuser {
		return "TRUE", nil
	}
	col := func(c string) string { return alias + "." + c }
	perms := col("permissions")
	owner := col("owner_id")
	role := col("role")
	all, user, rol, other := int32(allFlag(right)), int32(userFlag(right)), int32(roleFlag(right)), int32(otherFlag(right))
	uid := actor.UserID
	var roleArg any
	if actor.Role != "" {
		roleArg = actor.Role
	}
	// $uidN: 0 means anonymous, which never owns. $roleN is NULL when the actor has no role.
	u := fmt.Sprintf("$%d::bigint", argStart)
	r := fmt.Sprintf("$%d::text", argStart+1)
	isOwner := fmt.Sprintf("(%s <> 0 AND COALESCE(%s = %s, FALSE))", u, owner, u)
	inGroup := fmt.Sprintf("(%s IS NOT NULL AND COALESCE(%s = %s, FALSE))", r, role, r)
	sql := fmt.Sprintf("((%s & %d) <> 0 OR (%s AND (%s & %d) <> 0) OR (NOT %s AND %s AND (%s & %d) <> 0) OR (NOT %s AND NOT %s AND (%s & %d) <> 0))",
		perms, all,
		isOwner, perms, user,
		isOwner, inGroup, perms, rol,
		isOwner, inGroup, perms, other)
	return sql, []any{uid, roleArg}
}
