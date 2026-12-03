package gosta

import (
	"net/http"
	"strings"
	"sync"
)

// AuthContext is passed to authorization checks.
type AuthContext struct {
	UserID      string
	Roles       []string
	Permissions []string
	Extra       any
}

// HasRole reports role membership (admin implies all).
func (c AuthContext) HasRole(role string) bool {
	for _, r := range c.Roles {
		if r == role || r == "*" || r == "admin" {
			return true
		}
	}
	return false
}

// HasAnyRole.
func (c AuthContext) HasAnyRole(roles []string) bool {
	for _, r := range roles {
		if c.HasRole(r) {
			return true
		}
	}
	return false
}

// HasAllRoles.
func (c AuthContext) HasAllRoles(roles []string) bool {
	for _, r := range roles {
		if !c.HasRole(r) {
			return false
		}
	}
	return true
}

// HasPermission reports permission (wildcard `*`, `users.*`, admin implies all).
func (c AuthContext) HasPermission(permission string) bool {
	for _, p := range c.Permissions {
		if p == permission || p == "*" || p == "*.*" || wildcardMatch(p, permission) {
			return true
		}
	}
	return c.HasRole("admin") || c.HasRole("super-admin")
}

// HasAnyPermission.
func (c AuthContext) HasAnyPermission(permissions []string) bool {
	for _, p := range permissions {
		if c.HasPermission(p) {
			return true
		}
	}
	return false
}

func wildcardMatch(pattern, value string) bool {
	if pattern == value {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		prefix := strings.TrimSuffix(pattern, ".*")
		return strings.HasPrefix(value, prefix) || value == strings.TrimSuffix(prefix, ".")
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(value, strings.TrimSuffix(pattern, "*"))
	}
	return false
}

// AbilityCheck.
type AbilityCheck func(ctx AuthContext, args any) bool

// Gate is an authorization gate.
type Gate struct {
	mu        sync.RWMutex
	abilities map[string]AbilityCheck
}

// NewGate.
func NewGate() *Gate { return &Gate{abilities: map[string]AbilityCheck{}} }

// Define defines an ability.
func (g *Gate) Define(ability string, check AbilityCheck) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.abilities[ability] = check
}

// Allows.
func (g *Gate) Allows(ctx AuthContext, ability string, args any) bool {
	g.mu.RLock()
	check, ok := g.abilities[ability]
	g.mu.RUnlock()
	if ok {
		return check(ctx, args)
	}
	return ctx.HasPermission(ability)
}

// Denies.
func (g *Gate) Denies(ctx AuthContext, ability string, args any) bool {
	return !g.Allows(ctx, ability, args)
}

// Any.
func (g *Gate) Any(ctx AuthContext, abilities []string, args any) bool {
	for _, a := range abilities {
		if g.Allows(ctx, a, args) {
			return true
		}
	}
	return false
}

// None.
func (g *Gate) None(ctx AuthContext, abilities []string, args any) bool {
	return !g.Any(ctx, abilities, args)
}

// Authorize.
func (g *Gate) Authorize(ctx AuthContext, ability string, args any) error {
	if g.Allows(ctx, ability, args) {
		return nil
	}
	return ErrForbidden
}

// ErrForbidden.
var ErrForbidden = &ForbiddenError{}

// ForbiddenError.
type ForbiddenError struct{}

func (e *ForbiddenError) Error() string { return "This action is unauthorized." }

// Policy for a model.
type Policy interface {
	ViewAny(ctx AuthContext) bool
	View(ctx AuthContext, model any) bool
	Create(ctx AuthContext) bool
	Update(ctx AuthContext, model any) bool
	Delete(ctx AuthContext, model any) bool
	Restore(ctx AuthContext, model any) bool
	ForceDelete(ctx AuthContext, model any) bool
}

// ContextFrom extracts auth context from a request.
func ContextFrom(app *App, r *http.Request) AuthContext {
	sid := SessionID(r)
	return AuthContext{
		UserID:      AuthID(app, r),
		Roles:       app.Sessions.GetStrings(sid, AuthRolesKey),
		Permissions: app.Sessions.GetStrings(sid, AuthPermsKey),
	}
}

// Can checks ability via app gate.
func Can(app *App, r *http.Request, ability string, args any) bool {
	return app.Gate.Allows(ContextFrom(app, r), ability, args)
}

// Authorize checks ability -> error.
func Authorize(app *App, r *http.Request, ability string, args any) error {
	return app.Gate.Authorize(ContextFrom(app, r), ability, args)
}
