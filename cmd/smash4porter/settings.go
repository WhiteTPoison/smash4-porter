package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"smash4-porter/internal/convert"
	"smash4-porter/internal/fighter"
)

type settings struct {
	Game  string                   `json:"smash4"`
	Base  string                   `json:"brawl"`
	Disc  string                   `json:"brawl_fighters"`
	Mod   string                   `json:"mod_fighters"`
	Out   string                   `json:"output"`
	Keys  bool                     `json:"all_keyframes"`
	Parts map[string]fighter.Parts `json:"meshes"`
	Moves map[string]convert.Edits `json:"moves"`
	Swaps map[string]convert.Swaps `json:"brawl_animations"`
}

func settingsFile() string {
	if d := dataDir(); d != "" {
		return filepath.Join(d, "settings.json")
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "Smash 4 Porter", "settings.json")
}

func loadSettings() (s settings) {
	if b, err := os.ReadFile(settingsFile()); err == nil {
		json.Unmarshal(b, &s)
	}
	if s.Disc == "" && s.Base != "" {
		s.Disc = filepath.Dir(s.Base)
	}
	if s.Parts == nil {
		s.Parts = map[string]fighter.Parts{}
	}
	if s.Moves == nil {
		s.Moves = map[string]convert.Edits{}
	}
	if s.Swaps == nil {
		s.Swaps = map[string]convert.Swaps{}
	}
	return
}

func (s *settings) save() {
	b, _ := json.MarshalIndent(s, "", "  ")
	os.MkdirAll(filepath.Dir(settingsFile()), 0o755)
	os.WriteFile(settingsFile(), b, 0o644)
}
