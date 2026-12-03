package gosta

import "sync"

// EventDispatcher.
type EventDispatcher struct {
	mu        sync.RWMutex
	listeners map[string][]func(payload any)
}

func NewEventDispatcher() *EventDispatcher {
	return &EventDispatcher{listeners: map[string][]func(any){}}
}

// Listen registers a listener.
func (e *EventDispatcher) Listen(name string, listener func(payload any)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners[name] = append(e.listeners[name], listener)
}

// Dispatch invokes listeners. Returns count.
func (e *EventDispatcher) Dispatch(name string, payload any) int {
	e.mu.RLock()
	ls := append([]func(any){}, e.listeners[name]...)
	e.mu.RUnlock()
	for _, l := range ls {
		l(payload)
	}
	return len(ls)
}

// Forget removes listeners.
func (e *EventDispatcher) Forget(name string) { e.mu.Lock(); delete(e.listeners, name); e.mu.Unlock() }

// HasListeners.
func (e *EventDispatcher) HasListeners(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.listeners[name]
	return ok
}
