package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCatalog(t *testing.T) {
	names := map[string]bool{}
	for _, a := range apps {
		if names[a.Name] {
			t.Errorf("duplicate app %q", a.Name)
		}
		names[a.Name] = true
		if !slices.Contains(appCats, a.Cat) {
			t.Errorf("%s: unknown category %q", a.Name, a.Cat)
		}
		if a.Win == "" && a.Choco == "" && a.WinCmd == "" && a.Flatpak == "" && a.AppImage == "" && a.Native == "" && a.NativeBy == nil && a.AUR == "" {
			t.Errorf("%s: no way to install it anywhere", a.Name)
		}
	}
	ids := map[string]bool{}
	for _, tw := range tweaks {
		if ids[tw.ID] {
			t.Errorf("duplicate tweak %q", tw.ID)
		}
		ids[tw.ID] = true
		if !slices.Contains(append(tweakCats, "Drivers", "Experimental"), tw.Cat) || (tw.OS != "windows" && tw.OS != "linux") || tw.Apply == "" {
			t.Errorf("bad tweak %+v", tw.ID)
		}
		if tw.Cat == "Tools" && tw.Toggle() {
			t.Errorf("%s: tools are one-shot, drop Revert", tw.ID)
		}
		if tw.OS == "linux" && bareSudo.MatchString(tw.Apply+"\n"+tw.Revert) {
			t.Errorf("%s: use $SUDO, not sudo", tw.ID)
		}
	}
	for _, p := range presets {
		for _, id := range p.Tweaks {
			if !ids[id] {
				t.Errorf("preset %s: unknown tweak %s", p.Name, id)
			}
		}
	}
}

func TestNeedOK(t *testing.T) {
	tags := map[string]bool{"linux": true, "gnome": true, "nvidia": true, "apt": true}
	for need, want := range map[string]bool{
		"": true, "gnome": true, "kde": false, "gnome|kde": true, "!kde": true, "!apt": false,
		"apt nvidia": true, "apt amd|intel": false, "nvidia !rpm-ostree": true,
	} {
		if got := needOK(need, tags); got != want {
			t.Errorf("needOK(%q) = %v, want %v", need, got, want)
		}
	}
}

// Every app job lists its fallbacks in the right order for the platform.
func TestAppFallbackOrder(t *testing.T) {
	s := SysInfo{PM: "pacman", AUR: "paru", HasFlatpak: true, Tags: map[string]bool{}}
	app := App{Name: "X", Flatpak: "org.x.X", Native: "x", AUR: "x-bin", AppImage: "o/x"}
	j, _ := appJob(app, s, false)
	var got []string
	for _, st := range j.Steps {
		got = append(got, st.Label)
	}
	if strings.Join(got, ",") != "flatpak,pacman,AUR (paru),AppImage" {
		t.Errorf("linux order: %v", got)
	}
	s.PM = "rpm-ostree"
	j, _ = appJob(app, s, false)
	if j.Steps[len(j.Steps)-1].Label != "rpm-ostree (active after reboot)" {
		t.Errorf("ostree must layer last: %v", j.Steps)
	}
}

func TestParseProgress(t *testing.T) {
	for line, want := range map[string]float64{
		"Installing 1/2… ████ 45%":        45,
		"######## 12.5%":                  12.5,
		"  ██████▒▒▒▒  40.0 MB / 80.0 MB": 50,
		"512 KB / 1.00 MB":                50,
		"[==========    61,3%      ]":     61.3,
	} {
		got, ok := parseProgress(line)
		if !ok || got != want {
			t.Errorf("%q: got %v %v, want %v", line, got, ok, want)
		}
	}
	if _, ok := parseProgress("Reading package lists..."); ok {
		t.Error("false positive")
	}
	if got := cleanLine("\x1b[32mok\x1b[0m\x00 done "); got != "ok done" {
		t.Errorf("cleanLine: %q", got)
	}
}

func TestLogoRowsSameWidth(t *testing.T) {
	rows, owner := logoCells()
	for _, r := range rows {
		if len(r) != len(owner) {
			t.Fatalf("logo row width %d != %d", len(r), len(owner))
		}
	}
}

// Drives the UI through every tab and phase to catch panics and broken layouts.
func TestUISmoke(t *testing.T) {
	dryRun = true
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(sysMsg(SysInfo{OS: "Test OS 1", PM: "apt", Cores: 8}))
	m.Update(scanMsg{"VLC": true})
	for i := 0; i < m.bootEnd+1; i++ {
		m.Update(tickMsg{})
		_ = m.View()
	}
	if m.phase != phaseMain {
		t.Fatal("boot never finished")
	}
	keys := []tea.KeyMsg{{Type: tea.KeyDown}, {Type: tea.KeySpace}, {Type: tea.KeyLeft}, {Type: tea.KeyRight},
		{Type: tea.KeyRunes, Runes: []rune("/")}, {Type: tea.KeyRunes, Runes: []rune("vl")}, {Type: tea.KeyEnter},
		{Type: tea.KeyRunes, Runes: []rune("?")}, {Type: tea.KeyEsc}, {Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune("a")}}
	for tab := 0; tab < len(tabNames); tab++ {
		m.tab = tab
		for _, k := range keys {
			m.Update(k)
			for _, line := range strings.Split(m.View(), "\n") {
				if w := len([]rune(stripANSI(line))); w > 100 {
					t.Fatalf("tab %d: line wider than screen (%d)", tab, w)
				}
			}
		}
		m.help = false
	}
	m.tab = tabApps
	m.search = ""
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.phase != phaseConfirm || len(m.pending) == 0 {
		t.Fatalf("enter should open confirm, phase=%v pending=%d", m.phase, len(m.pending))
	}
	if m.pending[0].Name != "Refresh package lists" && !strings.Contains(m.pending[0].Script, "flatpak") {
		t.Logf("first job: %s", m.pending[0].Name)
	}
	_ = m.View()
}

// sudo in command position (not inside an echo message)
var bareSudo = regexp.MustCompile(`(?m)(^|[;&|(]\s*|\b(then|else|do)\s+)sudo\s`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// Ticks survive closed groups, and an app shown twice (Essentials) installs once.
func TestPickedClosedAndDeduped(t *testing.T) {
	m := newModel()
	m.sys = SysInfo{PM: "apt", HasFlatpak: true, Tags: map[string]bool{"linux": true}}
	m.selApps["Google Chrome"] = true
	m.open["Browsers"], m.open["★ Essentials"] = true, true
	if n := len(m.picked()); n != 1 {
		t.Fatalf("open groups: picked %d, want 1", n)
	}
	m.open = map[string]bool{}
	if n := len(m.picked()); n != 1 {
		t.Fatalf("closed groups: picked %d, want 1", n)
	}
	if js := m.buildJobs(); len(js) != 1 || js[0].Key != "Google Chrome" {
		t.Fatalf("jobs: %+v", js)
	}
}
