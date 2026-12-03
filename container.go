package gosta

import "sync"

// Container is a service container.
type Container struct {
	mu        sync.RWMutex
	bindings  map[string]func(*Container) any
	instances map[string]any
	aliases   map[string]string
}

// NewContainer returns a container.
func NewContainer() *Container {
	return &Container{bindings: map[string]func(*Container) any{}, instances: map[string]any{}, aliases: map[string]string{}}
}

// Bind registers a factory.
func (c *Container) Bind(name string, factory func(*Container) any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings[name] = factory
	delete(c.instances, name)
}

// Singleton registers a singleton factory.
func (c *Container) Singleton(name string, factory func(*Container) any) { c.Bind(name, factory) }

// Instance registers an existing value.
func (c *Container) Instance(name string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.instances[name] = value
}

// Alias registers an alias.
func (c *Container) Alias(alias, target string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.aliases[alias] = target
}

// Make resolves a service.
func (c *Container) Make(name string) any {
	c.mu.RLock()
	if target, ok := c.aliases[name]; ok {
		name = target
	}
	if inst, ok := c.instances[name]; ok {
		c.mu.RUnlock()
		return inst
	}
	factory, ok := c.bindings[name]
	c.mu.RUnlock()
	if !ok {
		return nil
	}
	built := factory(c)
	c.mu.Lock()
	c.instances[name] = built
	c.mu.Unlock()
	return built
}

// Bound reports whether a binding exists.
func (c *Container) Bound(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if target, ok := c.aliases[name]; ok {
		name = target
	}
	_, b := c.bindings[name]
	_, i := c.instances[name]
	return b || i
}

// Forget removes a binding.
func (c *Container) Forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.bindings, name)
	delete(c.instances, name)
}
