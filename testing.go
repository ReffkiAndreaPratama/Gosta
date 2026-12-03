package gosta

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCase wraps an app for testing.
type TestCase struct {
	App *App
	T   *testing.T
}

func NewTestCase(app *App, t *testing.T) *TestCase { return &TestCase{App: app, T: t} }

func (tc *TestCase) request(method, path string, body []byte, headers map[string]string) *TestResponse {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	tc.App.ServeHTTP(rec, req)
	return &TestResponse{rec: rec, t: tc.T}
}

func (tc *TestCase) Get(path string) *TestResponse { return tc.request("GET", path, nil, nil) }

func (tc *TestCase) Post(path string, body []byte) *TestResponse {
	return tc.request("POST", path, body, map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
}

func (tc *TestCase) PostJSON(path string, v any) *TestResponse {
	b, _ := json.Marshal(v)
	return tc.request("POST", path, b, map[string]string{"Content-Type": "application/json"})
}

func (tc *TestCase) PutJSON(path string, v any) *TestResponse {
	b, _ := json.Marshal(v)
	return tc.request("PUT", path, b, map[string]string{"Content-Type": "application/json"})
}

func (tc *TestCase) Delete(path string) *TestResponse { return tc.request("DELETE", path, nil, nil) }

// TestResponse.
type TestResponse struct {
	rec *httptest.ResponseRecorder
	t   *testing.T
}

func (r *TestResponse) Status() int            { return r.rec.Code }
func (r *TestResponse) Body() string           { return r.rec.Body.String() }
func (r *TestResponse) Header(k string) string { return r.rec.Header().Get(k) }

func (r *TestResponse) AssertOK() *TestResponse {
	if r.rec.Code < 200 || r.rec.Code >= 300 {
		r.t.Errorf("expected 2xx, got %d body=%s", r.rec.Code, r.Body())
	}
	return r
}

func (r *TestResponse) AssertStatus(status int) *TestResponse {
	if r.rec.Code != status {
		r.t.Errorf("expected %d, got %d body=%s", status, r.rec.Code, r.Body())
	}
	return r
}

func (r *TestResponse) AssertSee(needle string) *TestResponse {
	if !strings.Contains(r.Body(), needle) {
		r.t.Errorf("body does not contain %q: %s", needle, r.Body())
	}
	return r
}

func (r *TestResponse) AssertDontSee(needle string) *TestResponse {
	if strings.Contains(r.Body(), needle) {
		r.t.Errorf("body should not contain %q", needle)
	}
	return r
}

func (r *TestResponse) AssertJSON(key string, value any) *TestResponse {
	var m map[string]any
	if json.Unmarshal(r.rec.Body.Bytes(), &m) != nil {
		r.t.Errorf("not json: %s", r.Body())
		return r
	}
	if got, _ := json.Marshal(m[key]); string(got) != string(mustJSON(value)) {
		r.t.Errorf("json key %s mismatch; body=%s", key, r.Body())
	}
	return r
}

func (r *TestResponse) AssertRedirect(location string) *TestResponse {
	if r.rec.Code < 300 || r.rec.Code >= 400 {
		r.t.Errorf("expected redirect, got %d", r.rec.Code)
	}
	if r.rec.Header().Get("Location") != location {
		r.t.Errorf("expected Location %q, got %q", location, r.rec.Header().Get("Location"))
	}
	return r
}

func (r *TestResponse) AssertHeader(key, value string) *TestResponse {
	if r.rec.Header().Get(key) != value {
		r.t.Errorf("header %s = %q, want %q", key, r.rec.Header().Get(key), value)
	}
	return r
}

func (r *TestResponse) JSON() map[string]any {
	var m map[string]any
	_ = json.Unmarshal(r.rec.Body.Bytes(), &m)
	return m
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// compile-time check
var _ http.Handler = (*App)(nil)
