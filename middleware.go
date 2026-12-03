package gosta

import (
	"net/http"
	"strings"
	"time"
)

// Recover converts panics to 500.
func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					Error("panic: %v", rec)
					http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// LogRequests logs method + path + status.
func LogRequests() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := &statusRecorder{ResponseWriter: w, status: 200}
			start := time.Now()
			next.ServeHTTP(rec, r)
			Info("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start))
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

// Cors adds CORS headers + handles OPTIONS.
func Cors(allowedOrigins []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			allow := "*"
			if len(allowedOrigins) > 0 && !contains(allowedOrigins, "*") {
				allow = ""
				if contains(allowedOrigins, origin) {
					allow = origin
				}
			}
			if allow != "" {
				w.Header().Set("Access-Control-Allow-Origin", allow)
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// Throttle rate-limits per IP+path. max attempts per window seconds.
func Throttle(app *App, maxAttempts int, windowSeconds int) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "throttle:" + ClientIP(r) + ":" + r.URL.Path
			hits := app.Cache.Increment(key, 1)
			if app.Cache.TTLSeconds(key) < 0 {
				app.Cache.Put(key, itoa(int(hits)), windowSeconds)
			}
			if int(hits) > maxAttempts {
				w.Header().Set("Retry-After", itoa(windowSeconds))
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Authenticate requires an authenticated session.
func Authenticate(app *App) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if AuthCheck(app, r) {
				next.ServeHTTP(w, r)
				return
			}
			if WantsJSON(r) {
				JSON(w, http.StatusUnauthorized, map[string]string{"message": "Unauthenticated."})
				return
			}
			Redirect(w, "/login")
		})
	}
}

// RequireRole requires one of roles.
func RequireRole(app *App, roles ...string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := ContextFrom(app, r)
			for _, role := range roles {
				if ctx.HasRole(role) {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "This action is unauthorized.", http.StatusForbidden)
		})
	}
}

// RequirePermission requires one of permissions.
func RequirePermission(app *App, permissions ...string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := ContextFrom(app, r)
			for _, p := range permissions {
				if ctx.HasPermission(p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "This action is unauthorized.", http.StatusForbidden)
		})
	}
}

// AuthorizeMiddleware requires a Gate ability.
func AuthorizeMiddleware(app *App, ability string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if Can(app, r, ability, nil) {
				next.ServeHTTP(w, r)
				return
			}
			http.Error(w, "This action is unauthorized.", http.StatusForbidden)
		})
	}
}

// VerifyCsrfToken verifies CSRF on state-changing methods.
func VerifyCsrfToken(app *App) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
			default:
				if VerifyCSRF(app, r) {
					next.ServeHTTP(w, r)
				} else {
					http.Error(w, "CSRF token mismatch.", http.StatusForbidden)
				}
			}
		})
	}
}

// StartSession starts a session (loads + sets cookie + auth from session).
func StartSession(app *App) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sid := Cookie(r, SessionCookie)
			isNew := sid == ""
			if isNew {
				sid = app.Sessions.NewID()
			}
			app.Sessions.Touch(sid)
			// expose session id
			r.Header.Set("X-Session-ID", sid)
			// We store session id in request context for helpers.
			next.ServeHTTP(w, r.WithContext(withSessionID(r, sid)))
			if isNew {
				http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: sid, Path: "/", HttpOnly: true})
			}
		})
	}
}

// ForceHttps redirects http->https (non-local).
func ForceHttps() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Forwarded-Proto") == "https" || r.TLS != nil {
				next.ServeHTTP(w, r)
				return
			}
			host := r.Host
			if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") {
				next.ServeHTTP(w, r)
				return
			}
			RedirectStatus(w, "https://"+host+r.URL.Path, http.StatusMovedPermanently)
		})
	}
}

// TrimStrings marker (no-op; inputs read trimmed in helpers).
func TrimStrings() Middleware { return func(next http.Handler) http.Handler { return next } }

// ConvertEmptyStringsToNull marker.
func ConvertEmptyStringsToNull() Middleware {
	return func(next http.Handler) http.Handler { return next }
}
