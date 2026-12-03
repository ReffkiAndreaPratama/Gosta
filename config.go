package gosta

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

// Config is a key/value configuration repository.
type Config struct {
	mu    sync.RWMutex
	inner map[string]string
}

// NewConfig returns an empty config.
func NewConfig() *Config { return &Config{inner: map[string]string{}} }

// LoadEnvFile loads a `.env` file (does not override existing process env).
func (c *Config) LoadEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, kv := range parseEnv(string(data)) {
		if _, exists := os.LookupEnv(kv[0]); !exists {
			c.mu.Lock()
			if _, ok := c.inner[kv[0]]; !ok {
				c.inner[kv[0]] = kv[1]
			}
			c.mu.Unlock()
		}
	}
	return nil
}

// Get returns process env first, then loaded config.
func (c *Config) Get(key string) (string, bool) {
	if v, ok := os.LookupEnv(key); ok {
		return v, true
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.inner[key]
	return v, ok
}

// GetOr returns value or default.
func (c *Config) GetOr(key, def string) string {
	if v, ok := c.Get(key); ok {
		return v
	}
	return def
}

// GetBool returns bool.
func (c *Config) GetBool(key string, def bool) bool {
	v, ok := c.Get(key)
	if !ok {
		return def
	}
	switch strings.ToLower(v) {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return def
}

// GetInt returns int.
func (c *Config) GetInt(key string, def int) int {
	if v, ok := c.Get(key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// Set sets a value.
func (c *Config) Set(key, value string) { c.mu.Lock(); c.inner[key] = value; c.mu.Unlock() }

// Has reports presence.
func (c *Config) Has(key string) bool { _, ok := c.Get(key); return ok }

// Env reads process env.
func Env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseEnv(content string) [][2]string {
	var out [][2]string
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])
		if !strings.HasPrefix(value, "\"") && !strings.HasPrefix(value, "'") {
			if i := strings.Index(value, " #"); i >= 0 {
				value = strings.TrimSpace(value[:i])
			}
		}
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		value = strings.ReplaceAll(value, "\\n", "\n")
		value = strings.ReplaceAll(value, "\\t", "\t")
		out = append(out, [2]string{key, value})
	}
	return out
}
