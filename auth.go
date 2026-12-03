package gosta

import (
	"net/http"
	"strings"
)

// Session keys.
const (
	AuthSessionKey   = "auth_user_id"
	AuthRolesKey     = "auth.roles"
	AuthPermsKey     = "auth.permissions"
	AuthRememberName = "gosta_remember"
)

// Authenticatable is implemented by authenticatable models.
type Authenticatable interface {
	AuthID() string
	PasswordHash() string
	Roles() []string
	Permissions() []string
	Email() string
}

// AuthID returns authenticated user id.
func AuthID(app *App, r *http.Request) string {
	sid := SessionID(r)
	return app.Sessions.GetString(sid, AuthSessionKey)
}

// AuthCheck reports authentication.
func AuthCheck(app *App, r *http.Request) bool { return AuthID(app, r) != "" }

// AuthGuest reports guest.
func AuthGuest(app *App, r *http.Request) bool { return !AuthCheck(app, r) }

// AuthLogin logs in by id.
func AuthLogin(app *App, r *http.Request, userID string) {
	app.Sessions.Put(SessionID(r), AuthSessionKey, userID)
}

// AuthLoginUser logs in a user + roles.
func AuthLoginUser(app *App, r *http.Request, user Authenticatable) {
	sid := SessionID(r)
	app.Sessions.Put(sid, AuthSessionKey, user.AuthID())
	app.Sessions.Put(sid, AuthRolesKey, user.Roles())
	app.Sessions.Put(sid, AuthPermsKey, user.Permissions())
	app.Sessions.Put(sid, "auth.email", user.Email())
}

// AuthLoginWithRoles logs in + roles.
func AuthLoginWithRoles(app *App, r *http.Request, userID string, roles []string) {
	sid := SessionID(r)
	app.Sessions.Put(sid, AuthSessionKey, userID)
	app.Sessions.Put(sid, AuthRolesKey, roles)
}

// AuthLogout logs out.
func AuthLogout(app *App, r *http.Request) {
	sid := SessionID(r)
	app.Sessions.Forget(sid, AuthSessionKey)
	app.Sessions.Forget(sid, AuthRolesKey)
	app.Sessions.Forget(sid, AuthPermsKey)
	app.Sessions.Forget(sid, AuthRememberName)
}

// AuthAttempt finds + verifies password + login. `findUser` returns (user, ok).
func AuthAttempt(app *App, r *http.Request, password string, findUser func() (Authenticatable, bool)) (Authenticatable, bool) {
	user, ok := findUser()
	if !ok {
		return nil, false
	}
	if !VerifyPassword(password, user.PasswordHash()) {
		return nil, false
	}
	AuthLoginUser(app, r, user)
	return user, true
}

// RememberCookie returns a remember-me cookie.
func RememberCookie(userID, token string) *http.Cookie {
	return &http.Cookie{Name: AuthRememberName, Value: userID + "|" + token, Path: "/", HttpOnly: true, MaxAge: 60 * 60 * 24 * 30}
}

// RememberToken generates a remember-me token.
func RememberToken() string { return RandomToken(40) }

// Recall recalls remember-me cookie -> (userID, token).
func Recall(r *http.Request) (string, string, bool) {
	v := Cookie(r, AuthRememberName)
	if v == "" {
		return "", "", false
	}
	parts := strings.SplitN(v, "|", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// HashToken hashes a token (e.g. remember, personal access).
func HashToken(token string) string { return SHA256Hex([]byte(token)) }

// AuthHasRole reports role.
func AuthHasRole(app *App, r *http.Request, role string) bool {
	return ContextFrom(app, r).HasRole(role)
}

// AuthHasPermission reports permission.
func AuthHasPermission(app *App, r *http.Request, permission string) bool {
	return ContextFrom(app, r).HasPermission(permission)
}

// AuthIsAdmin reports admin.
func AuthIsAdmin(app *App, r *http.Request) bool {
	c := ContextFrom(app, r)
	return c.HasRole("admin") || c.HasRole("super-admin")
}

// Can reports ability.
func AuthCan(app *App, r *http.Request, ability string, args any) bool {
	return Can(app, r, ability, args)
}

// Cannot reports not allowed.
func AuthCannot(app *App, r *http.Request, ability string, args any) bool {
	return !Can(app, r, ability, args)
}
