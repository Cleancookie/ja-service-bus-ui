package azure

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "tree.json")
	c := NewCache(path)
	if err := c.Set("ns:1", []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}

	var got []string
	if !NewCache(path).Get("ns:1", &got) || len(got) != 2 {
		t.Fatalf("reload lost the entry: %v", got)
	}
}

func TestCacheMiss(t *testing.T) {
	var v string
	if NewCache(filepath.Join(t.TempDir(), "x.json")).Get("nope", &v) {
		t.Fatal("expected miss")
	}
}

func TestCacheClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tree.json")
	c := NewCache(path)
	_ = c.Set("k", 1)
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	var v int
	if c.Get("k", &v) {
		t.Error("memory not cleared")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file not removed")
	}
	if err := c.Clear(); err != nil {
		t.Errorf("clearing an empty cache failed: %v", err)
	}
}

func TestCacheCorruptFileStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tree.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewCache(path)
	if len(c.Keys("")) != 0 {
		t.Fatal("expected empty cache")
	}
	if err := c.Set("k", 1); err != nil {
		t.Fatalf("cache unusable after corrupt load: %v", err)
	}
}

func TestCacheKeysByPrefix(t *testing.T) {
	c := NewCache(filepath.Join(t.TempDir(), "t.json"))
	_ = c.Set("ns:a", 1)
	_ = c.Set("ns:b", 1)
	_ = c.Set("subs", 1)
	if got := c.Keys("ns:"); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}
