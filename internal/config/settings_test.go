package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsDefaultsWhenMissing(t *testing.T) {
	s, err := OpenSettings(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Get(); got.Theme != DefaultTheme || got.FontSizePx != DefaultFontPx {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestSettingsRoundTripAndClamp(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSettings(dir)
	k := 0.5
	got, err := s.Set(Settings{Theme: "nope", FontSizePx: 99, AnimationScale: &k,
		Hotkeys: map[string][]string{"app:goto": {"Ctrl+K"}, "sign-out": {}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != DefaultTheme || got.FontSizePx != DefaultFontPx {
		t.Fatalf("not clamped: %+v", got)
	}

	again, err := OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := again.Get()
	if v.AnimationScale == nil || *v.AnimationScale != 0.5 {
		t.Fatalf("animation lost: %+v", v)
	}
	if h := v.Hotkeys["app:goto"]; len(h) != 1 || h[0] != "Ctrl+K" {
		t.Fatalf("hotkeys lost: %+v", v.Hotkeys)
	}
	if h, ok := v.Hotkeys["sign-out"]; !ok || len(h) != 0 {
		t.Fatalf("empty binding must persist: %+v", v.Hotkeys)
	}
}

func TestSettingsRejectsBadAnimationAndCorruptFile(t *testing.T) {
	bad := 9.0
	if got := (Settings{Theme: DefaultTheme, FontSizePx: 16, AnimationScale: &bad}).clamp(); got.AnimationScale != nil {
		t.Fatal("out of range animation scale should reset")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{"), 0o600)
	if _, err := OpenSettings(dir); err == nil {
		t.Fatal("corrupt file should error")
	}
}

func TestSettingsClampsPaneWidthsAndKeepsHidden(t *testing.T) {
	s, _ := OpenSettings(t.TempDir())
	got, err := s.Set(Settings{Theme: DefaultTheme, FontSizePx: DefaultFontPx,
		SidebarWidthPx: 10, DetailWidthPx: MaxDetailPx + 1, SidebarHidden: true, DetailHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.SidebarWidthPx != DefaultSidebarPx || got.DetailWidthPx != DefaultDetailPx {
		t.Fatalf("widths not clamped: %+v", got)
	}
	if !got.SidebarHidden || !got.DetailHidden {
		t.Fatalf("hidden flags lost: %+v", got)
	}
}
