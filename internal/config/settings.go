package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// ThemeIDs are the palettes the UI can render. Each is a [data-theme] block in
// frontend/src/themes.css and an entry in frontend/src/lib/themes.svelte.ts.
// Mirrors ja-db so a hand-edited file cannot leave the app with no palette.
var ThemeIDs = []string{"sherbet", "gruvbox-dark", "gruvbox-light", "one-dark",
	"catppuccin-latte", "catppuccin-frappe", "catppuccin-macchiato", "catppuccin-mocha"}

const (
	DefaultTheme   = "one-dark"
	DefaultFontPx  = 16
	MinFontPx      = 10
	MaxFontPx      = 28
	MaxAnimationK  = 4
	maxHotkeyIDs   = 200
	maxChordsPerID = 4

	DefaultAuditEndpoint = "https://tal-audit-log-production.documents.azure.com:443/"

	DefaultSidebarPx = 300
	MinSidebarPx     = 180
	MaxSidebarPx     = 560
	DefaultDetailPx  = 520
	MinDetailPx      = 320
	MaxDetailPx      = 1200
)

// Settings are the user's preferences, shared in shape with ja-db.
type Settings struct {
	Theme string `json:"theme"`
	// FontSizePx is the root font size. Everything is sized in rem, so this is
	// also the zoom level (16px = 100%).
	FontSizePx int `json:"fontSizePx"`
	// AnimationScale multiplies animation durations; 0 is off, nil follows the
	// OS reduced-motion preference.
	AnimationScale *float64 `json:"animationScale"`
	// Hotkeys maps a command id to the chords replacing its defaults. An absent
	// id keeps its defaults; an empty list means no hotkey.
	Hotkeys map[string][]string `json:"hotkeys"`
	// SidebarWidthPx and DetailWidthPx are dragged, not set in the dialog. In
	// pixels, not rem, so a zoom does not move an edge the user placed.
	SidebarWidthPx int `json:"sidebarWidthPx"`
	DetailWidthPx  int `json:"detailWidthPx"`
	// SidebarHidden (Ctrl+B) and DetailHidden (Ctrl+→) slide those panes away.
	SidebarHidden bool `json:"sidebarHidden"`
	DetailHidden  bool `json:"detailHidden"`
	// AuditCosmosEndpoint is the Cosmos account holding the message audit log.
	// Empty disables the History nodes.
	AuditCosmosEndpoint string `json:"auditCosmosEndpoint"`
}

func DefaultSettings() Settings {
	return Settings{
		Theme: DefaultTheme, FontSizePx: DefaultFontPx, Hotkeys: map[string][]string{},
		SidebarWidthPx: DefaultSidebarPx, DetailWidthPx: DefaultDetailPx,
		AuditCosmosEndpoint: DefaultAuditEndpoint,
	}
}

// clamp keeps hand-edited or stale files from producing an unusable UI.
func (s Settings) clamp() Settings {
	d := DefaultSettings()
	if !slices.Contains(ThemeIDs, s.Theme) {
		s.Theme = d.Theme
	}
	if s.FontSizePx < MinFontPx || s.FontSizePx > MaxFontPx {
		s.FontSizePx = d.FontSizePx
	}
	if s.SidebarWidthPx < MinSidebarPx || s.SidebarWidthPx > MaxSidebarPx {
		s.SidebarWidthPx = d.SidebarWidthPx
	}
	if s.DetailWidthPx < MinDetailPx || s.DetailWidthPx > MaxDetailPx {
		s.DetailWidthPx = d.DetailWidthPx
	}
	if a := s.AnimationScale; a != nil && !(*a >= 0 && *a <= MaxAnimationK) {
		s.AnimationScale = nil
	}
	s.AuditCosmosEndpoint = strings.TrimSpace(s.AuditCosmosEndpoint)
	hk := map[string][]string{}
	for id, chords := range s.Hotkeys {
		if len(hk) >= maxHotkeyIDs {
			break
		}
		if len(chords) > maxChordsPerID {
			chords = chords[:maxChordsPerID]
		}
		hk[id] = append([]string{}, chords...)
	}
	s.Hotkeys = hk
	return s
}

// SettingsStore persists Settings as settings.json. Safe for concurrent use.
type SettingsStore struct {
	mu    sync.RWMutex
	path  string
	value Settings
}

func OpenSettings(dir string) (*SettingsStore, error) {
	path := filepath.Join(dir, "settings.json")
	s := &SettingsStore{path: path, value: DefaultSettings()}

	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading settings: %w", err)
	}
	// Unmarshal onto defaults so fields added later keep their default.
	loaded := DefaultSettings()
	if err := json.Unmarshal(b, &loaded); err != nil {
		return nil, fmt.Errorf("parsing settings: %w", err)
	}
	s.value = loaded.clamp()
	return s, nil
}

func (s *SettingsStore) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

func (s *SettingsStore) Set(v Settings) (Settings, error) {
	v = v.clamp()

	s.mu.Lock()
	defer s.mu.Unlock()

	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return s.value, fmt.Errorf("encoding settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return s.value, fmt.Errorf("creating settings dir: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return s.value, fmt.Errorf("writing settings: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return s.value, fmt.Errorf("saving settings: %w", err)
	}
	s.value = v
	slog.Info("settings saved", "theme", v.Theme, "fontSizePx", v.FontSizePx,
		"animationScale", v.AnimationScale, "rebound", len(v.Hotkeys),
		"sidebarWidthPx", v.SidebarWidthPx, "detailWidthPx", v.DetailWidthPx,
		"sidebarHidden", v.SidebarHidden, "detailHidden", v.DetailHidden)
	return v, nil
}
