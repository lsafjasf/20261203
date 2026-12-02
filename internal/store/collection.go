package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrNotFound is returned when an entity id does not exist.
var ErrNotFound = errors.New("entity not found")

// Collection is a mutex-protected JSON file backing a slice of entities.
type Collection[T any] struct {
	mu       sync.RWMutex
	path     string
	elements []T
}

// LoadCollection opens an existing JSON file or initializes an empty one.
func LoadCollection[T any](dir, name string) (*Collection[T], error) {
	c := &Collection[T]{path: filepath.Join(dir, name)}
	data, err := os.ReadFile(c.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &c.elements); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
		c.elements = []T{}
	default:
		return nil, err
	}
	return c, nil
}

// All returns a copy of every stored element.
func (c *Collection[T]) All() []T {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]T, len(c.elements))
	copy(out, c.elements)
	return out
}

// Add appends an element and persists synchronously.
func (c *Collection[T]) Add(element T) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.elements = append(c.elements, element)
	return c.persistLocked()
}

// ReplaceAll overwrites the whole collection (used by multi-entity updates).
func (c *Collection[T]) ReplaceAll(elements []T) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.elements = make([]T, len(elements))
	copy(c.elements, elements)
	return c.persistLocked()
}

// Update mutates one element selected by match and persists. The match
// callback receives a pointer so callers can edit it in place.
func (c *Collection[T]) Update(match func(*T) bool, mutate func(*T)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.elements {
		if match(&c.elements[i]) {
			mutate(&c.elements[i])
			return c.persistLocked()
		}
	}
	return ErrNotFound
}

// Find returns a pointer to the first matching element.
func (c *Collection[T]) Find(match func(*T) bool) (*T, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for i := range c.elements {
		if match(&c.elements[i]) {
			found := c.elements[i]
			return &found, true
		}
	}
	return nil, false
}

// Filter returns every matching element.
func (c *Collection[T]) Filter(match func(*T) bool) []T {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []T
	for i := range c.elements {
		if match(&c.elements[i]) {
			out = append(out, c.elements[i])
		}
	}
	return out
}

func (c *Collection[T]) persistLocked() error {
	data, err := json.MarshalIndent(c.elements, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
