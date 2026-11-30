package azure

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Cache is the tree cache: a memory map mirrored to one JSON file. It holds
// resource names and ids only; counts, keys and connection strings never go in.
type Cache struct {
	mu      sync.RWMutex
	path    string
	entries map[string]json.RawMessage
}

// NewCache loads path if it exists. A missing or corrupt file yields an empty
// cache rather than an error, since the cache is always rebuildable.
func NewCache(path string) *Cache {
	c := &Cache{path: path, entries: map[string]json.RawMessage{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	var loaded map[string]json.RawMessage
	if json.Unmarshal(data, &loaded) == nil && loaded != nil {
		c.entries = loaded
	}
	return c
}

// Get decodes the entry for key into v and reports whether it was present.
func (c *Cache) Get(key string, v any) bool {
	c.mu.RLock()
	raw, ok := c.entries[key]
	c.mu.RUnlock()
	return ok && json.Unmarshal(raw, v) == nil
}

func (c *Cache) Set(key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = raw
	return c.saveLocked()
}

// Keys returns the sorted keys that start with prefix.
func (c *Cache) Keys(prefix string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []string
	for k := range c.entries {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Clear wipes memory and deletes the file.
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]json.RawMessage{}
	if err := os.Remove(c.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *Cache) saveLocked() error {
	data, err := json.Marshal(c.entries)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
