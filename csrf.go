package gosta

import (
	"crypto/subtle"
	"net/http"
)

// CSRFToken returns the session CSRF token, creating it if needed.
func CSRFToken(app *App, r *http.Request) string {
	sid := SessionID(r)
	if v, ok := app.Sessions.Get(sid, "_token"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	tok := RandomToken(40)
	app.Sessions.Put(sid, "_token", tok)
	return tok
}

// CSRFInput returns a hidden input HTML.
func CSRFInput(app *App, r *http.Request) string {
	return `<input type="hidden" name="_token" value="` + EscapeHTML(CSRFToken(app, r)) + `">`
}

// VerifyCSRF verifies the request token against session.
func VerifyCSRF(app *App, r *http.Request) bool {
	sid := SessionID(r)
	v, ok := app.Sessions.Get(sid, "_token")
	if !ok {
		return false
	}
	expected, _ := v.(string)
	if expected == "" {
		return false
	}
	provided := Input(r, "_token")
	if provided == "" {
		provided = Input(r, "_csrf")
	}
	if provided == "" {
		provided = r.Header.Get("X-CSRF-TOKEN")
	}
	if provided == "" {
		provided = r.Header.Get("X-XSRF-TOKEN")
	}
	if provided == "" {
		provided = Cookie(r, "XSRF-TOKEN")
	}
	return constantTimeEq(provided, expected)
}

func constantTimeEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
