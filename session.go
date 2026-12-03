package gosta

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// SessionCookie is the session cookie name.
const SessionCookie = "gosta_session"

// SessionStore stores sessions.
type SessionStore struct {
	mu   sync.RWMutex
	data map[string]map[string]any
	path string
}

// NewSessionStore returns a memory session store.
func NewSessionStore() *SessionStore { return &SessionStore{data: map[string]map[string]any{}} }

// NewFileSessionStore returns a file-backed session store.
func NewFileSessionStore(dir string) *SessionStore {
	_ = os.MkdirAll(dir, 0o755)
	return &SessionStore{data: map[string]map[string]any{}, path: dir}
}

// NewID returns a random session id.
func (s *SessionStore) NewID() string { return randomToken(32) }

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Touch ensures a session exists.
func (s *SessionStore) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.data[id]; !ok {
		if s.path != "" {
			if raw, err := os.ReadFile(filepath.Join(s.path, id+".json")); err == nil {
				var m map[string]any
				if json.Unmarshal(raw, &m) == nil {
					s.data[id] = m
					return
				}
			}
		}
		s.data[id] = map[string]any{}
	}
}

func (s *SessionStore) persist(id string) {
	if s.path == "" {
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if m, ok := s.data[id]; ok {
		if raw, err := json.Marshal(m); err == nil {
			_ = os.WriteFile(filepath.Join(s.path, id+".json"), raw, 0o600)
		}
	}
}

// Get returns a value.
func (s *SessionStore) Get(id, key string) (any, bool) {
	s.Touch(id)
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[id][key]
	return v, ok
}

// GetString returns a string value.
func (s *SessionStore) GetString(id, key string) string {
	v, ok := s.Get(id, key)
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// GetStrings returns a []string value.
func (s *SessionStore) GetStrings(id, key string) []string {
	v, ok := s.Get(id, key)
	if !ok {
		return nil
	}
	if arr, ok := v.([]any); ok {
		var out []string
		for _, x := range arr {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	if arr, ok := v.([]string); ok {
		return arr
	}
	return nil
}

// Put sets a value.
func (s *SessionStore) Put(id, key string, value any) {
	s.Touch(id)
	s.mu.Lock()
	s.data[id][key] = value
	s.mu.Unlock()
	s.persist(id)
}

// Forget removes a key.
func (s *SessionStore) Forget(id, key string) {
	s.mu.Lock()
	if m, ok := s.data[id]; ok {
		delete(m, key)
	}
	s.mu.Unlock()
	s.persist(id)
}

// Flush clears a session.
func (s *SessionStore) Flush(id string) {
	s.mu.Lock()
	delete(s.data, id)
	s.mu.Unlock()
	if s.path != "" {
		_ = os.Remove(filepath.Join(s.path, id+".json"))
	}
}

// Regenerate returns a new id preserving data.
func (s *SessionStore) Regenerate(oldID string) string {
	newID := s.NewID()
	s.mu.Lock()
	if m, ok := s.data[oldID]; ok {
		s.data[newID] = m
		delete(s.data, oldID)
	}
	s.mu.Unlock()
	s.persist(newID)
	return newID
}

// session id in context
type sessionIDKey struct{}

func withSessionID(r *http.Request, sid string) context.Context {
	return context.WithValue(r.Context(), sessionIDKey{}, sid)
}

// SessionID returns the current session id for a request.
func SessionID(r *http.Request) string {
	if v, ok := r.Context().Value(sessionIDKey{}).(string); ok {
		return v
	}
	if v := r.Header.Get("X-Session-ID"); v != "" {
		return v
	}
	return Cookie(r, SessionCookie)
}

// Session returns the session store (nil-safe).
func Session(app *App) *SessionStore { return app.Sessions }

// SetSession sets a session value for the current request's session.
func SetSession(app *App, r *http.Request, key string, value any) {
	app.Sessions.Put(SessionID(r), key, value)
}

// GetSession gets a session value.
func GetSession(app *App, r *http.Request, key string) any {
	v, _ := app.Sessions.Get(SessionID(r), key)
	return v
}
