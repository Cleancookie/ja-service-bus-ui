package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Template is a reusable message the user can push with two clicks. Bodies are
// kept as raw strings rather than parsed JSON so a deliberately malformed
// payload stays malformed - reproducing a poison message is a real use case.
type Template struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Entity      string         `json:"entity"`
	Body        string         `json:"body"`
	ContentType string         `json:"contentType"`
	Subject     string         `json:"subject"`
	Properties  map[string]any `json:"applicationProperties"`
	// BuiltIn templates ship with the app and cannot be edited or deleted;
	// saving over one creates a user copy instead.
	BuiltIn  bool      `json:"builtIn"`
	LastUsed time.Time `json:"lastUsed"`
}

type templateFile struct {
	Templates []Template `json:"templates"`
}

// TemplateStore persists user-defined message templates next to the profiles.
type TemplateStore struct {
	mu   sync.Mutex
	path string
}

func NewTemplateStore() (*TemplateStore, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("cannot locate a config directory: %w", err)
	}
	dir = filepath.Join(dir, "ja-service-bus-ui")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cannot create %s: %w", dir, err)
	}
	return &TemplateStore{path: filepath.Join(dir, "templates.json")}, nil
}

// builtIns give the dropdown something useful on first run. They cover the
// shapes worth having to hand: a plain JSON event, a payload that will fail
// JSON parsing downstream, one carrying routing properties a subscription
// filter can match on, and a large body for throughput checks.
func builtIns() []Template {
	return []Template{
		{
			Name:        "Simple JSON event",
			Description: "A well-formed event with an id and timestamp",
			ContentType: "application/json",
			Subject:     "order.created",
			Body: `{
  "eventId": "00000000-0000-0000-0000-000000000001",
  "eventType": "order.created",
  "occurredAt": "2020-01-01T00:00:00Z",
  "data": {
    "orderId": "ORD-1001",
    "customerId": "CUST-42",
    "total": 99.95,
    "currency": "GBP"
  }
}`,
			Properties: map[string]any{"eventType": "order.created", "source": "ja-service-bus-ui"},
			BuiltIn:    true,
		},
		{
			Name:        "Malformed JSON (poison message)",
			Description: "Deliberately broken payload for testing dead-letter handling",
			ContentType: "application/json",
			Subject:     "order.created",
			Body:        `{"eventId": "broken", "data": {`,
			Properties:  map[string]any{"eventType": "order.created", "source": "ja-service-bus-ui"},
			BuiltIn:     true,
		},
		{
			Name:        "Routed message (filter properties)",
			Description: "Carries properties that subscription SQL filters can match on",
			ContentType: "application/json",
			Subject:     "routed.test",
			Body:        `{"message": "routing test"}`,
			Properties: map[string]any{
				"region":   "uk-south",
				"priority": "high",
				"tenantId": "tenant-001",
				"isRetry":  false,
				"attempt":  1,
				"source":   "ja-service-bus-ui",
			},
			BuiltIn: true,
		},
		{
			Name:        "Plain text",
			Description: "Non-JSON body, for checking content-type handling",
			ContentType: "text/plain",
			Subject:     "text.test",
			Body:        "hello from ja-service-bus-ui",
			Properties:  map[string]any{"source": "ja-service-bus-ui"},
			BuiltIn:     true,
		},
	}
}

// List returns built-in templates followed by user templates, each group
// ordered by most recently used.
func (t *TemplateStore) List() ([]Template, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	f, err := t.loadLocked()
	if err != nil {
		return nil, err
	}

	user := f.Templates
	sort.Slice(user, func(i, j int) bool { return user[i].LastUsed.After(user[j].LastUsed) })

	out := append(builtIns(), user...)
	return out, nil
}

func (t *TemplateStore) loadLocked() (*templateFile, error) {
	data, err := os.ReadFile(t.path)
	if errors.Is(err, os.ErrNotExist) {
		return &templateFile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", t.path, err)
	}

	var f templateFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s is corrupt: %w", t.path, err)
	}
	return &f, nil
}

func (t *TemplateStore) saveLocked(f *templateFile) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	return os.Rename(tmp, t.path)
}

// Save adds or replaces a user template. Built-in names are not protected from
// shadowing: a user template with the same name simply wins in the UI, which is
// the least surprising way to let someone tweak a starter template.
func (t *TemplateStore) Save(tpl Template) error {
	if tpl.Name == "" {
		return errors.New("a template needs a name")
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	f, err := t.loadLocked()
	if err != nil {
		return err
	}

	tpl.BuiltIn = false
	tpl.LastUsed = time.Now()

	replaced := false
	for i, existing := range f.Templates {
		if existing.Name == tpl.Name {
			f.Templates[i] = tpl
			replaced = true
			break
		}
	}
	if !replaced {
		f.Templates = append(f.Templates, tpl)
	}

	return t.saveLocked(f)
}

// Delete removes a user template. Built-ins are not deletable.
func (t *TemplateStore) Delete(name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	f, err := t.loadLocked()
	if err != nil {
		return err
	}

	kept := f.Templates[:0]
	found := false
	for _, tpl := range f.Templates {
		if tpl.Name == name {
			found = true
			continue
		}
		kept = append(kept, tpl)
	}
	if !found {
		return fmt.Errorf("no user template named %q (built-in templates cannot be deleted)", name)
	}

	f.Templates = kept
	return t.saveLocked(f)
}

func (t *TemplateStore) Path() string { return t.path }
