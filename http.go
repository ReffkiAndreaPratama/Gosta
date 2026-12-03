package gosta

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// JSON writes a JSON response with status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// HTML writes an HTML response.
func HTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// Text writes a plain-text response.
func Text(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// Redirect issues an HTTP redirect (302).
func Redirect(w http.ResponseWriter, location string) {
	http.Redirect(w, nil, location, http.StatusFound)
}

// RedirectStatus issues a redirect with a custom status.
func RedirectStatus(w http.ResponseWriter, location string, status int) {
	http.Redirect(w, nil, location, status)
}

// NoContent writes 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// NotFound writes 404.
func NotFound(w http.ResponseWriter, msg string) { http.Error(w, msg, http.StatusNotFound) }

// Abort writes an error status.
func Abort(w http.ResponseWriter, status int, msg string) { http.Error(w, msg, status) }

// Param returns a route parameter (set by the router).
func Param(r *http.Request, name string) string {
	if v, ok := r.Context().Value(paramKey{}).(map[string]string); ok {
		return v[name]
	}
	return ""
}

// Params returns all route parameters.
func Params(r *http.Request) map[string]string {
	if v, ok := r.Context().Value(paramKey{}).(map[string]string); ok {
		return v
	}
	return map[string]string{}
}

type paramKey struct{}

// Input returns a unified input value: query string, form body, then JSON body.
func Input(r *http.Request, name string) string {
	if v := r.URL.Query().Get(name); v != "" {
		return v
	}
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/x-www-form-urlencoded") || strings.Contains(ct, "multipart/form-data") {
		_ = r.ParseForm()
		if v := r.Form.Get(name); v != "" {
			return v
		}
		if v := r.PostFormValue(name); v != "" {
			return v
		}
	}
	if strings.Contains(ct, "application/json") {
		var m map[string]any
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &m)
		// restore body for downstream
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		if v, ok := m[name]; ok {
			switch t := v.(type) {
			case string:
				return t
			case bool:
				return strconv.FormatBool(t)
			case float64:
				return strconv.FormatFloat(t, 'f', -1, 64)
			default:
				b, _ := json.Marshal(v)
				return string(b)
			}
		}
		// dot notation
		if strings.Contains(name, ".") {
			if v := dig(m, name); v != nil {
				return jsonScalar(v)
			}
		}
	}
	return ""
}

// InputOr returns input or default.
func InputOr(r *http.Request, name, def string) string {
	if v := Input(r, name); v != "" {
		return v
	}
	return def
}

// AllInputs returns merged query + form + JSON inputs.
func AllInputs(r *http.Request) map[string]string {
	out := map[string]string{}
	for k, vs := range r.URL.Query() {
		if len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/x-www-form-urlencoded") || strings.Contains(ct, "multipart/form-data") {
		_ = r.ParseForm()
		for k, vs := range r.Form {
			if len(vs) > 0 {
				out[k] = vs[0]
			}
		}
	}
	if strings.Contains(ct, "application/json") {
		var m map[string]any
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &m)
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		for k, v := range m {
			out[k] = jsonScalar(v)
		}
	}
	return out
}

// JSONBody decodes the JSON body into v. (Body is restored.)
func JSONBody(r *http.Request, v any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	r.Body = io.NopCloser(strings.NewReader(string(body)))
	return json.Unmarshal(body, v)
}

// RawBody reads the raw body (restores it).
func RawBody(r *http.Request) []byte {
	b, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	return b
}

// Cookie returns a cookie value.
func Cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// BearerToken returns the Bearer token.
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

// IsAjax reports X-Requested-With.
func IsAjax(r *http.Request) bool {
	return r.Header.Get("X-Requested-With") == "XMLHttpRequest"
}

// WantsJSON reports whether the client prefers JSON.
func WantsJSON(r *http.Request) bool {
	a := r.Header.Get("Accept")
	return strings.Contains(a, "application/json") || strings.Contains(a, "+json") || IsAjax(r)
}

// ClientIP returns the client IP (X-Forwarded-For aware).
func ClientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		return strings.TrimSpace(strings.Split(v, ",")[0])
	}
	if v := r.Header.Get("X-Real-IP"); v != "" {
		return v
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		return host[:i]
	}
	return host
}

// URLEncode encodes a string for URLs.
func URLEncode(s string) string { return url.QueryEscape(s) }

func jsonScalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case nil:
		return ""
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func dig(m map[string]any, dot string) any {
	parts := strings.Split(dot, ".")
	var cur any = m
	for _, p := range parts {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[p]
	}
	return cur
}
