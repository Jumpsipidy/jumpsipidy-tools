package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// TestRecord writes ANSI frames for the README GIFs:
//
//	JUMPSIPIDY_RECORD=frames go test -run TestRecord && python3 tools/gif.py frames docs
func TestRecord(t *testing.T) {
	dir := os.Getenv("JUMPSIPIDY_RECORD")
	if dir == "" {
		t.Skip("set JUMPSIPIDY_RECORD=<dir> to record")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	dryRun, cfg.Retries = true, 0
	os.MkdirAll(dir, 0o755)

	m := newModel()
	m.state = map[string]bool{"l-flathub": true, "l-trim": true}
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})
	m.Update(sysMsg(SysInfo{OS: "CachyOS Linux", Kernel: "6.17.9-cachyos", CPU: "AMD Ryzen 7 7800X3D 8-Core Processor", Cores: 16,
		GPU: "NVIDIA GeForce RTX 4070", RAM: "31.2 GB", Disk: "812 GB free of 1863 GB", PM: "pacman", AUR: "paru", HasFlatpak: true, Desktop: "GNOME wayland",
		Type: "Desktop · NVIDIA graphics", Tags: map[string]bool{"linux": true, "pacman": true, "aur": true, "gnome": true, "nvidia": true, "cpu-amd": true, "flatpak": true}}))
	m.Update(scanMsg{"Firefox": true, "Steam": true, "Git": true})

	n := 0
	snap := func(scene string) {
		n++
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s_%04d.ans", scene, n)), []byte(m.View()), 0o644)
	}
	ticks := func(scene string, k, every int) {
		for i := 0; i < k; i++ {
			m.Update(tickMsg{})
			if i%every == 0 {
				snap(scene)
			}
		}
	}
	key := func(scene string, k tea.KeyMsg, hold int) {
		m.Update(k)
		ticks(scene, hold, 2)
	}
	down := tea.KeyMsg{Type: tea.KeyDown}
	right := tea.KeyMsg{Type: tea.KeyRight}
	space := tea.KeyMsg{Type: tea.KeySpace}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	runes := func(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

	// 1. boot
	ticks("boot", m.bootEnd+20, 2)

	// 2. apps: move, tick, search, install with live progress
	n = 0
	ticks("apps", 10, 2)
	for _, k := range []tea.KeyMsg{right, down, space, space} {
		key("apps", k, 6)
	}
	key("apps", runes("/"), 4)
	for _, r := range "disc" {
		key("apps", runes(string(r)), 3)
	}
	key("apps", enter, 6)
	key("apps", down, 4)
	key("apps", space, 8)
	key("apps", tea.KeyMsg{Type: tea.KeyEsc}, 8)
	key("apps", enter, 24)
	m.Update(enter) // GO
	for !m.done {
		deadline := time.After(frameTime)
	drain:
		for {
			select {
			case msg := <-m.ch:
				if _, ok := msg.(allDoneMsg); ok {
					m.Update(msg)
					break drain
				}
				m.Update(msg)
			case <-deadline:
				break drain
			}
		}
		ticks("apps", 1, 1)
	}
	ticks("apps", 40, 2)
	m.Update(enter)

	// 3. tweaks + presets
	n = 0
	key("tweaks", runes("2"), 10)
	for _, k := range []tea.KeyMsg{right, down, space, space, space, down, down, down, space} {
		key("tweaks", k, 5)
	}
	key("tweaks", runes("3"), 12)
	key("tweaks", space, 10)
	key("tweaks", runes("4"), 10)
	key("tweaks", right, 6)
	key("tweaks", down, 4)
	key("tweaks", space, 8)
	key("tweaks", runes("5"), 8)
	for _, k := range []tea.KeyMsg{down, right, down, space, space, space} {
		key("tweaks", k, 4)
	}
	key("tweaks", runes("6"), 8)
	key("tweaks", right, 14)
	key("tweaks", runes("7"), 12)
	key("tweaks", runes("8"), 14)
	key("tweaks", runes("?"), 30)
}
