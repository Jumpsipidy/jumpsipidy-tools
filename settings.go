package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings are saved to settings.json next to the tweak state.
type Settings struct {
	PreferNative bool `json:"prefer_native"`
	NoChoco      bool `json:"no_choco"`
	Retries      int  `json:"retries"`
	SkipBoot     bool `json:"skip_boot"`
}

var cfg = Settings{Retries: 1}

func loadSettings() {
	if b, err := os.ReadFile(filepath.Join(configDir(), "settings.json")); err == nil {
		json.Unmarshal(b, &cfg)
	}
}

func saveSettings() error {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(filepath.Join(configDir(), "settings.json"), b, 0o644)
}

type setting struct {
	Name, Desc, OS string
	val            func() string
	next           func()
}

func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

var settingsList = []setting{
	{"Prefer distro packages over Flatpak", "Try apt/dnf/pacman/zypper before Flathub", "linux",
		func() string { return onOff(cfg.PreferNative) }, func() { cfg.PreferNative = !cfg.PreferNative }},
	{"Chocolatey fallback", "When winget fails, try Chocolatey (installs it if needed)", "windows",
		func() string { return onOff(!cfg.NoChoco) }, func() { cfg.NoChoco = !cfg.NoChoco }},
	{"Retries per install method", "Retry flaky downloads before falling back to the next method", "",
		func() string { return string(rune('0' + cfg.Retries)) }, func() { cfg.Retries = (cfg.Retries + 1) % 3 }},
	{"Skip the boot animation", "Go straight to the menu", "",
		func() string { return onOff(cfg.SkipBoot) }, func() { cfg.SkipBoot = !cfg.SkipBoot }},
}
