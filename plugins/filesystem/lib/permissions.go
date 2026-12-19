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

// Access bit masks for owner (user), role, other, and anyone (all).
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

// Access rights checked by Permissions.Allows and node/root authorization helpers.
const (
	RightRead Right = iota
	RightWrite
	RightExecute
)

// ForFile is a new file: user read and write, role read, other read.
func ForFile() Permissions {
	return UserRead | UserWrite | RoleRead | OtherRead
}

// ForDirectory is a new folder: user read, write, and execute, role and other read and execute.
func ForDirectory() Permissions {
	return UserRead | UserWrite | UserExecute | RoleRead | RoleExecute | OtherRead | OtherExec
}

// ForOwner is an upload owned by a user: the owner can view, change, and open. Nobody else can.
func ForOwner() Permissions {
	return UserRead | UserWrite | UserExecute
}

// Legacy is the open default for rows that predate access bits, including the root row.
func Legacy() Permissions {
	return UserRead | UserWrite | UserExecute |
		RoleRead | RoleWrite | RoleExecute |
		OtherRead | OtherWrite | OtherExec
}

// ForKind picks ForDirectory or ForFile.
func ForKind(isDirectory bool) Permissions {
	if isDirectory {
		return ForDirectory()
	}
	return ForFile()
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

// ErrConflict is returned when a path already exists.
var ErrConflict = errors.New("an item with this name already exists here")

// ValidationError is a user-facing input error. Handlers show it as-is.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

func validationf(format string, args ...any) error {
	return ValidationError{Message: fmt.Sprintf(format, args...)}
}

// nodeAllows checks one node's bits for an actor, using the node's owner and role.
func nodeAllows(bits Permissions, owner *int64, role *string, right Right, actor usersLib.Actor) bool {
	isOwner := actor.UserID != 0 && owner != nil && *owner == actor.UserID
	inGroup := actor.Role != "" && role != nil && *role == actor.Role
	return bits.Allows(right, isOwner, inGroup, actor)
}

// AuthorizeView: view on the node itself. Parent bits are never checked.
func AuthorizeView(n Node, actor usersLib.Actor) error {
	return requireNode(n, RightRead, actor)
}

// AuthorizeOpen: entering a folder, or opening a file, needs execute on the node itself.
func AuthorizeOpen(n Node, actor usersLib.Actor) error {
	return requireNode(n, RightExecute, actor)
}

// AuthorizeChange: change or remove the node itself. Used for write, rename, delete, and move.
func AuthorizeChange(n Node, actor usersLib.Actor) error {
	return requireNode(n, RightWrite, actor)
}

// AuthorizeSetAccess reports whether actor may replace owner, role, and access on n.
// Only the owner or a superuser passes; permission HTTP routes additionally require requireAdmin.
func AuthorizeSetAccess(n Node, actor usersLib.Actor) error {
	if actor.Superuser || (actor.UserID != 0 && n.OwnerID != nil && *n.OwnerID == actor.UserID) {
		return nil
	}
	return ErrForbidden
}

// AuthorizeViewTree checks view on every node. Used for folder and bulk downloads.
func AuthorizeViewTree(nodes []Node, actor usersLib.Actor) error {
	for _, n := range nodes {
		if err := AuthorizeView(n, actor); err != nil {
			return err
		}
	}
	return nil
}

// RootAllows checks the filesystem root's global bits.
func RootAllows(root Preferences, right Right, actor usersLib.Actor) bool {
	return nodeAllows(root.Permissions, root.OwnerID, root.Role, right, actor)
}

// AuthorizeViewRoot: view on the filesystem root.
func AuthorizeViewRoot(root Preferences, actor usersLib.Actor) error {
	if RootAllows(root, RightRead, actor) {
		return nil
	}
	return ErrForbidden
}

// AuthorizeCreateIn: create inside parent. A nil parent is the root, which needs execute and
// write on the root bits. A folder needs execute and write on the folder itself.
func AuthorizeCreateIn(parent *Node, root Preferences, actor usersLib.Actor) error {
	if parent == nil {
		if RootAllows(root, RightExecute, actor) && RootAllows(root, RightWrite, actor) {
			return nil
		}
		return ErrForbidden
	}
	if err := requireNode(*parent, RightExecute, actor); err != nil {
		return err
	}
	return requireNode(*parent, RightWrite, actor)
}

// AuthorizeSetRootAccess reports whether actor may replace the root's access.
// Only the root owner or a superuser passes; permission HTTP routes additionally require requireAdmin.
func AuthorizeSetRootAccess(root Preferences, actor usersLib.Actor) error {
	if actor.Superuser || (actor.UserID != 0 && root.OwnerID != nil && *root.OwnerID == actor.UserID) {
		return nil
	}
	return ErrForbidden
}

func requireNode(n Node, right Right, actor usersLib.Actor) error {
	if nodeAllows(n.Permissions, n.OwnerID, n.Role, right, actor) {
		return nil
	}
	return ErrForbidden
}
