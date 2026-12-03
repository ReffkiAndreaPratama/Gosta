package gosta

import (
	"context"
	"net/http"
	"strings"
)

// Handler is a request handler.
type Handler func(http.ResponseWriter, *http.Request)

// Middleware wraps an http.Handler.
type Middleware func(http.Handler) http.Handler

// Route is a registered route.
type Route struct {
	Method     string
	Path       string
	Name       string
	Handler    Handler
	Middleware []Middleware
}

// Router registers routes + dispatches.
type Router struct {
	routes          []*Route
	global          []Middleware
	fallback        Handler
	prefix          string
	middlewareStack []Middleware
}

// NewRouter returns a router.
func NewRouter() *Router { return &Router{} }

func (rt *Router) fullPath(path string) string {
	prefix := strings.TrimSuffix(rt.prefix, "/")
	path = strings.TrimPrefix(path, "/")
	var combined string
	if prefix == "" {
		combined = "/" + path
	} else if path == "" {
		combined = prefix
	} else {
		combined = prefix + "/" + path
	}
	if len(combined) > 1 {
		combined = strings.TrimSuffix(combined, "/")
	}
	return combined
}

func (rt *Router) add(method, path string, h Handler) *Route {
	r := &Route{Method: method, Path: rt.fullPath(path), Handler: h, Middleware: append([]Middleware{}, rt.middlewareStack...)}
	rt.routes = append(rt.routes, r)
	return r
}

// Name names a route.
func (r *Route) Named(name string) *Route { r.Name = name; return r }

// WithMiddleware attaches middleware.
func (r *Route) WithMiddleware(mw Middleware) *Route {
	r.Middleware = append(r.Middleware, mw)
	return r
}

// Get registers GET.
func (rt *Router) Get(path string, h Handler) *Route { return rt.add("GET", path, h) }

// Post registers POST.
func (rt *Router) Post(path string, h Handler) *Route { return rt.add("POST", path, h) }

// Put registers PUT.
func (rt *Router) Put(path string, h Handler) *Route { return rt.add("PUT", path, h) }

// Patch registers PATCH.
func (rt *Router) Patch(path string, h Handler) *Route { return rt.add("PATCH", path, h) }

// Delete registers DELETE.
func (rt *Router) Delete(path string, h Handler) *Route { return rt.add("DELETE", path, h) }

// Options registers OPTIONS.
func (rt *Router) Options(path string, h Handler) *Route { return rt.add("OPTIONS", path, h) }

// Any registers all common methods.
func (rt *Router) Any(path string, h Handler) *Route {
	var last *Route
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		last = rt.add(m, path, h)
	}
	return last
}

// Group applies a prefix + middleware.
func (rt *Router) Group(prefix string, fn func(g *Router)) {
	savedPrefix := rt.prefix
	savedMw := rt.middlewareStack
	if savedPrefix == "" {
		rt.prefix = strings.Trim(prefix, "/")
	} else {
		rt.prefix = strings.TrimSuffix(savedPrefix, "/") + "/" + strings.Trim(prefix, "/")
	}
	fn(rt)
	rt.prefix = savedPrefix
	rt.middlewareStack = savedMw
}

// UseMiddleware adds global middleware.
func (rt *Router) UseMiddleware(mw Middleware) { rt.global = append(rt.global, mw) }

// Fallback sets a not-found handler.
func (rt *Router) Fallback(h Handler) { rt.fallback = h }

// Routes lists routes.
func (rt *Router) Routes() []*Route { return rt.routes }

// URLFor generates a URL for a named route.
func (rt *Router) URLFor(name string, params map[string]string) string {
	for _, r := range rt.routes {
		if r.Name == name {
			return substitute(r.Path, params)
		}
	}
	return ""
}

func substitute(pattern string, params map[string]string) string {
	out := pattern
	for k, v := range params {
		out = strings.ReplaceAll(out, "{"+k+"}", URLEncode(v))
		out = strings.ReplaceAll(out, "{"+k+"?}", URLEncode(v))
	}
	return out
}

// ServeHTTP dispatches.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method := r.Method
	// Laravel-style method spoofing
	if method == http.MethodPost {
		if m := Input(r, "_method"); m != "" {
			method = strings.ToUpper(m)
		}
	}

	path := normalizePath(r.URL.Path)
	var match *Route
	var params map[string]string

	for _, route := range rt.routes {
		if !route.matchesMethod(method) {
			continue
		}
		if p, ok := matchPattern(route.Path, path); ok {
			match = route
			params = p
			break
		}
	}

	// attach params
	ctx := context.WithValue(r.Context(), paramKey{}, params)
	r = r.WithContext(ctx)

	if match == nil {
		// 405 if path exists for another method
		if rt.pathExists(path) {
			w.Header().Set("Allow", strings.Join(rt.allowedMethods(path), ", "))
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if rt.fallback != nil {
			rt.runMiddleware(w, r, rt.global, rt.fallback)
			return
		}
		http.NotFound(w, r)
		return
	}

	mw := append([]Middleware{}, rt.global...)
	mw = append(mw, match.Middleware...)
	rt.runMiddleware(w, r, mw, match.Handler)
}

func (rt *Router) runMiddleware(w http.ResponseWriter, r *http.Request, mw []Middleware, h Handler) {
	var final http.Handler = http.HandlerFunc(h)
	for i := len(mw) - 1; i >= 0; i-- {
		final = mw[i](final)
	}
	final.ServeHTTP(w, r)
}

func (r *Route) matchesMethod(method string) bool {
	if r.Method == method {
		return true
	}
	if method == "HEAD" && r.Method == "GET" {
		return true
	}
	return false
}

func (rt *Router) pathExists(path string) bool {
	for _, route := range rt.routes {
		if _, ok := matchPattern(route.Path, path); ok {
			return true
		}
	}
	return false
}

func (rt *Router) allowedMethods(path string) []string {
	var out []string
	for _, route := range rt.routes {
		if _, ok := matchPattern(route.Path, path); ok {
			out = append(out, route.Method)
		}
	}
	return out
}

// normalizePath ensures leading slash, no trailing slash (except root).
func normalizePath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}

// matchPattern matches `{name}`, `{name?}`, `*`, `{*name}`.
func matchPattern(pattern, path string) (map[string]string, bool) {
	pat := normalizePath(pattern)
	tgt := normalizePath(path)
	patSegs := splitNonEmpty(pat)
	tgtSegs := splitNonEmpty(tgt)

	params := map[string]string{}
	i := 0
	for i < len(patSegs) {
		seg := patSegs[i]

		if seg == "*" || seg == "{*}" {
			params["*"] = strings.Join(tgtSegsMin(i, tgtSegs), "/")
			return params, true
		}
		if strings.HasPrefix(seg, "{*") && strings.HasSuffix(seg, "}") {
			name := seg[2 : len(seg)-1]
			params[name] = strings.Join(tgtSegsMin(i, tgtSegs), "/")
			return params, true
		}
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "*}") {
			name := seg[1 : len(seg)-2]
			params[name] = strings.Join(tgtSegsMin(i, tgtSegs), "/")
			return params, true
		}
		// optional
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "?}") {
			name := seg[1 : len(seg)-2]
			if i < len(tgtSegs) {
				params[name] = tgtSegs[i]
				i++
			}
			break
		}

		if i >= len(tgtSegs) {
			return nil, false
		}
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			name := seg[1 : len(seg)-1]
			params[name] = tgtSegs[i]
		} else if seg != tgtSegs[i] {
			return nil, false
		}
		i++
	}
	if len(tgtSegs) <= i {
		return params, true
	}
	return nil, false
}

func splitNonEmpty(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "/") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func tgtSegsMin(i int, segs []string) []string {
	if i >= len(segs) {
		return []string{}
	}
	return segs[i:]
}

// Chain composes middleware.
func Chain(mw ...Middleware) Middleware {
	return func(next http.Handler) http.Handler {
		for i := len(mw) - 1; i >= 0; i-- {
			next = mw[i](next)
		}
		return next
	}
}
