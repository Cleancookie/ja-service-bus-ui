package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newTestStores redirects the config directory so tests never touch the real
// one. os.UserConfigDir honours XDG_CONFIG_HOME on Linux and this is set per
// test process, so it stays isolated.
func newTestStores(t *testing.T) (*Store, *TemplateStore) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	s, err := NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	ts, err := NewTemplateStore()
	if err != nil {
		t.Fatalf("NewTemplateStore: %v", err)
	}
	return s, ts
}

func TestProfileSaveRequiresConsentWithoutKeyring(t *testing.T) {
	s, _ := newTestStores(t)

	// Force the "no keyring" path deterministically rather than depending on
	// whether the test machine happens to have a secret service running.
	unavailable := false
	s.keyringOK = &unavailable
	s.keyringErr = "no secret service in tests"

	err := s.Save("prod", "ns.servicebus.windows.net", "Endpoint=sb://ns/;key", false)
	if err == nil {
		t.Fatal("saving without a keyring and without consent should fail")
	}
	if !strings.Contains(err.Error(), "plain text") {
		t.Errorf("the error should say the secret would be written in plain text, got: %v", err)
	}

	if _, statErr := os.Stat(s.Path()); statErr == nil {
		t.Error("a refused save must not create the profiles file")
	}
}

func TestProfileRoundTripPlaintextFallback(t *testing.T) {
	s, _ := newTestStores(t)
	unavailable := false
	s.keyringOK = &unavailable

	const secret = "Endpoint=sb://ns.servicebus.windows.net/;SharedAccessKey=abc="
	if err := s.Save("prod", "ns.servicebus.windows.net", secret, true); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Secret("prod")
	if err != nil {
		t.Fatalf("Secret: %v", err)
	}
	if got != secret {
		t.Errorf("secret round-trip failed: %q", got)
	}

	list, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(list))
	}
	if !list[0].SecretInFile {
		t.Error("the profile should be flagged as holding its secret in the file")
	}
	// List feeds the UI; leaking the secret there would put it in places it
	// has no reason to be.
	if list[0].Secret != "" {
		t.Error("List must not return the secret")
	}
}

func TestProfileSaveReplacesRatherThanDuplicates(t *testing.T) {
	s, _ := newTestStores(t)
	unavailable := false
	s.keyringOK = &unavailable

	if err := s.Save("prod", "ns1", "secret-1", true); err != nil {
		t.Fatalf("first Save: %v", err)
	}
	if err := s.Save("prod", "ns2", "secret-2", true); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	list, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected the profile to be replaced, got %d entries", len(list))
	}
	if list[0].Namespace != "ns2" {
		t.Errorf("namespace = %q, want ns2", list[0].Namespace)
	}

	secret, err := s.Secret("prod")
	if err != nil {
		t.Fatalf("Secret: %v", err)
	}
	if secret != "secret-2" {
		t.Errorf("secret = %q, want secret-2", secret)
	}
}

func TestProfileDelete(t *testing.T) {
	s, _ := newTestStores(t)
	unavailable := false
	s.keyringOK = &unavailable

	if err := s.Save("gone", "ns", "secret", true); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Delete("gone"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := s.Delete("gone"); err == nil {
		t.Error("deleting a missing profile should report that it is missing")
	}

	list, _ := s.List()
	if len(list) != 0 {
		t.Errorf("expected no profiles, got %d", len(list))
	}
}

func TestMissingProfileFileIsNotAnError(t *testing.T) {
	s, _ := newTestStores(t)

	list, err := s.List()
	if err != nil {
		t.Fatalf("listing with no file on disk should succeed: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("expected an empty list, got %d", len(list))
	}
}

func TestCorruptProfileFileIsReported(t *testing.T) {
	s, _ := newTestStores(t)
	if err := os.WriteFile(s.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatalf("seeding a corrupt file: %v", err)
	}

	if _, err := s.List(); err == nil {
		t.Fatal("a corrupt profiles file should be reported, not silently ignored")
	}
}

func TestTemplatesIncludeBuiltIns(t *testing.T) {
	_, ts := newTestStores(t)

	list, err := ts.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("built-in templates should be available on first run")
	}
	for _, tpl := range list {
		if !tpl.BuiltIn {
			t.Errorf("template %q should be flagged built-in", tpl.Name)
		}
		if tpl.Name == "" || tpl.Body == "" {
			t.Errorf("built-in template %q is incomplete", tpl.Name)
		}
	}
}

func TestTemplateSaveAndDelete(t *testing.T) {
	_, ts := newTestStores(t)
	builtInCount := len(builtIns())

	tpl := Template{
		Name:        "my-test",
		Entity:      "alex-test-topic1",
		Body:        `{"hello":"world"}`,
		ContentType: "application/json",
		Properties:  map[string]any{"region": "uk-south"},
		BuiltIn:     true, // should be forced false on save
	}
	if err := ts.Save(tpl); err != nil {
		t.Fatalf("Save: %v", err)
	}

	list, err := ts.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != builtInCount+1 {
		t.Fatalf("expected %d templates, got %d", builtInCount+1, len(list))
	}

	var saved *Template
	for i := range list {
		if list[i].Name == "my-test" {
			saved = &list[i]
		}
	}
	if saved == nil {
		t.Fatal("the saved template is missing from the list")
	}
	if saved.BuiltIn {
		t.Error("a user-saved template must not claim to be built-in")
	}
	if saved.Properties["region"] != "uk-south" {
		t.Errorf("properties did not round-trip: %#v", saved.Properties)
	}

	if err := ts.Delete("my-test"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := ts.Delete("Simple JSON event"); err == nil {
		t.Error("built-in templates should not be deletable")
	}
}

func TestStorePathsAreUnderConfigDir(t *testing.T) {
	s, ts := newTestStores(t)

	if filepath.Base(s.Path()) != "profiles.json" {
		t.Errorf("unexpected profile path: %s", s.Path())
	}
	if filepath.Base(ts.Path()) != "templates.json" {
		t.Errorf("unexpected template path: %s", ts.Path())
	}
	if filepath.Dir(s.Path()) != filepath.Dir(ts.Path()) {
		t.Error("profiles and templates should live in the same directory")
	}
}
