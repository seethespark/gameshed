// Package rbac is roles and permissions: what an administrator may do. Permissions are declared in
// code, which decides what exists. Roles are data: named sets of permissions, one built in and others
// made by administrators. Somebody's rights are everything their roles allow. It began as plinth's.
//
// Two rules are kept here and, where it can, by the database too:
//   - nobody can give out a permission they don't hold;
//   - somebody must always be able to give out roles.
package rbac

import (
	"regexp"
	"sort"
	"strings"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

// The permissions about roles. A registry always holds them: the second is what makes
// the first possible to grant, and the first is the one that can never be left with no holder.
const (
	RolesAssign = "roles.assign" // grant and revoke roles on accounts
	RolesManage = "roles.manage" // make roles, change what they carry, delete them
)

var (
	// ErrNotFound is a role or a permission that isn't stored.
	ErrNotFound = code.New("rbac.not_found")
	// ErrRoleExists is a name another role has.
	ErrRoleExists = code.New("rbac.role_exists")
	// ErrRoleInvalid is a role with no name, or one over 60 characters.
	ErrRoleInvalid = code.New("rbac.role_invalid")
	// ErrUnknownPermission is a permission that isn't declared. It carries "permission".
	ErrUnknownPermission = code.New("rbac.unknown_permission")
	// ErrSystemRole is a change a built-in role doesn't allow.
	ErrSystemRole = code.New("rbac.system_role")
	// ErrLastHolder is a change that would leave nobody holding RolesAssign.
	ErrLastHolder = code.New("rbac.last_holder")
	// ErrForbidden is an actor who lacks the permission the action needs. It carries "permission".
	ErrForbidden = code.New("rbac.forbidden")
	// ErrNotHeld is an actor giving away a permission they don't hold. It carries "permission".
	ErrNotHeld = code.New("rbac.not_held")
)

var (
	codeRe = regexp.MustCompile(`^[a-z]+\.[a-z_]+$`)
)

// Role is a role and the permissions it carries, sorted.
type Role struct {
	ID          ids.UUID
	Name        string
	System      bool
	Permissions []string
}

// Has reports whether the role carries a permission.
func (r Role) Has(permission string) bool {
	for _, p := range r.Permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// PermissionState is a stored permission.
type PermissionState struct {
	Code    string
	Retired bool
}

// Seed is a role the source declares. It is created, as a built-in role, if no role has its name.
// An administrator's later changes to it stay, except that a role with All always carries every
// declared permission, so a new permission reaches the administrator without a migration.
type Seed struct {
	Name        string
	Permissions []string
	All         bool
}

// Registry is the declared permissions and seeded roles.
type Registry struct {
	perms map[string]bool
	seeds []Seed
}

// NewRegistry has the two permissions roles themselves need.
func NewRegistry() *Registry {
	return (&Registry{perms: map[string]bool{}}).Declare(RolesAssign, RolesManage)
}

// Declare adds permissions. A malformed code panics, as a declaration is a programming error.
func (r *Registry) Declare(codes ...string) *Registry {
	for _, c := range codes {
		if !codeRe.MatchString(c) {
			panic("rbac: " + c + " is not a permission code")
		}
		r.perms[c] = true
	}
	return r
}

// Seed adds seeded roles. A role carrying a permission nobody declared, or a bad key, panics.
func (r *Registry) Seed(seeds ...Seed) *Registry {
	for _, s := range seeds {
		if !ValidName(s.Name) {
			panic("rbac: seeded role " + s.Name + " is malformed")
		}
		for _, p := range s.Permissions {
			if !r.perms[p] {
				panic("rbac: seeded role " + s.Name + " carries " + p + ", which is not declared")
			}
		}
		r.seeds = append(r.seeds, s)
	}
	return r
}

// Declared lists the declared permission codes, sorted.
func (r *Registry) Declared() []string {
	out := make([]string, 0, len(r.perms))
	for p := range r.perms {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// IsDeclared reports whether a permission is declared.
func (r *Registry) IsDeclared(permission string) bool { return r.perms[permission] }

// Seeds lists the seeded roles, with All resolved to every declared permission.
func (r *Registry) Seeds() []Seed {
	out := make([]Seed, len(r.seeds))
	for i, s := range r.seeds {
		if s.All {
			s.Permissions = r.Declared()
		}
		s.Permissions = sortedCopy(s.Permissions)
		out[i] = s
	}
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}

// ValidName reports whether a role name is acceptable.
func ValidName(n string) bool {
	l := len([]rune(n))
	return l >= 1 && l <= 60 && strings.TrimSpace(n) == n
}
