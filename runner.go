package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	jobQueued = iota
	jobRunning
	jobOK
	jobFailed
)

type Job struct {
	Name, Script string
	Root         bool
	Kind, Key    string // kind: app | apply | revert | tool | prep
	State        int
	Pct          float64 // < 0 = unknown
	Last         string
	Started      time.Time
	Took         time.Duration
}

type jobLineMsg struct {
	i    int
	line string
}
type jobDoneMsg struct {
	i   int
	err error
}
type allDoneMsg struct{}
type jobStartMsg struct{ i int }

// appCtx is cancelled on quit so running installers are killed with the UI.
var appCtx, cancelApp = context.WithCancel(context.Background())

var dryRun bool

// ---------- command building

const flathubURL = "https://dl.flathub.org/repo/flathub.flatpakrepo"

var pmEnv = map[string][]string{
	"apt": {"PMI=env DEBIAN_FRONTEND=noninteractive apt-get install -y", "PMR=apt-get remove -y",
		"PMUP=env DEBIAN_FRONTEND=noninteractive apt-get install -y",
		"PMU=apt-get update && DEBIAN_FRONTEND=noninteractive apt-get -y full-upgrade", "PMCLEAN=apt-get -y autoremove && apt-get clean"},
	"dnf": {"PMI=dnf install -y", "PMR=dnf remove -y", "PMUP=dnf upgrade -y",
		"PMU=dnf upgrade -y --refresh", "PMCLEAN=dnf -y autoremove && dnf clean all"},
	"pacman": {"PMI=pacman -S --needed --noconfirm", "PMR=pacman -Rns --noconfirm", "PMUP=pacman -S --needed --noconfirm",
		"PMU=pacman -Syu --noconfirm", "PMCLEAN=pacman -Sc --noconfirm"},
}

// appJob returns how to install (or update, when already installed) an app on this OS.
func appJob(a App, s SysInfo, installed bool) (Job, bool) {
	j := Job{Name: a.Name, Kind: "app", Key: a.Name, Pct: -1}
	verb := "Installing "
	if installed {
		verb = "Updating "
	}
	j.Name = verb + a.Name
	if runtime.GOOS == "windows" {
		switch {
		case a.WinCmd != "":
			j.Script = a.WinCmd
		case a.Win != "":
			cmd := "install"
			if installed {
				cmd = "upgrade"
			}
			// -1978335189 = already up to date, -1978334879 = already installed
			j.Script = fmt.Sprintf(`winget %s --id %s -e --silent --disable-interactivity --accept-source-agreements --accept-package-agreements; $c=$LASTEXITCODE; if($c -eq -1978335189 -or $c -eq -1978334879){ 'already up to date'; exit 0 }; exit $c`, cmd, a.Win)
		default:
			return j, false
		}
		return j, true
	}
	native := a.Native
	if v, ok := a.NativeBy[s.PM]; ok {
		native = v
	}
	switch {
	case a.Flatpak != "":
		if installed {
			j.Script = "flatpak update -y --noninteractive " + a.Flatpak
		} else {
			j.Script = fmt.Sprintf(`command -v flatpak >/dev/null || $SUDO $PMI flatpak
flatpak remote-add --user --if-not-exists flathub %s && flatpak install --user -y --noninteractive flathub %s`, flathubURL, a.Flatpak)
			j.Root = !s.HasFlatpak
		}
	case a.AppImage != "":
		j.Script = appImageScript(a)
	case native != "" && s.PM != "":
		if installed {
			j.Script = "$SUDO $PMUP " + native
		} else {
			j.Script = "$SUDO $PMI " + native
		}
		j.Root = true
	default:
		return j, false
	}
	return j, true
}

func slug(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), "-"))
}

// Extracts the AppImage instead of running it, so FUSE is not needed.
func appImageScript(a App) string {
	s := slug(a.Name)
	return fmt.Sprintf(`set -e
a=$(uname -m); [ "$a" = aarch64 ] && a=arm64
url=$(curl -fsSL https://api.github.com/repos/%[1]s/releases/latest | grep -oE "https://[^\"]+-$a\.AppImage" | head -n1)
[ -n "$url" ] || { echo "no AppImage for $a"; exit 1; }
echo "downloading $url"
d="$HOME/.local/opt/%[2]s"; tmp=$(mktemp -d)
curl -fL --progress-bar "$url" -o "$tmp/app.AppImage"
chmod +x "$tmp/app.AppImage"; (cd "$tmp" && ./app.AppImage --appimage-extract >/dev/null)
rm -rf "$d"; mkdir -p "$HOME/.local/opt" "$HOME/.local/share/applications" "$HOME/.local/bin"
mv "$tmp/squashfs-root" "$d"; rm -rf "$tmp"
ln -sf "$d/AppRun" "$HOME/.local/bin/%[2]s"
icon=$(ls "$d"/*.png 2>/dev/null | head -n1)
printf '[Desktop Entry]\nType=Application\nName=%[3]s\nExec=%%s %%%%U\nIcon=%%s\n' "$d/AppRun" "$icon" > "$HOME/.local/share/applications/jumpsipidy-%[2]s.desktop"
echo "installed to $d"`, a.AppImage, s, a.Name)
}

func tweakJob(t Tweak, revert bool) Job {
	j := Job{Kind: "apply", Key: t.ID, Script: t.Apply, Root: t.Root, Pct: -1, Name: t.Name}
	if !t.Toggle() {
		j.Kind = "tool"
	} else if revert {
		j.Kind, j.Script, j.Name = "revert", t.Revert, "Undo: "+t.Name
	}
	return j
}

// ---------- installed-app scan

func scanInstalled(s SysInfo) map[string]bool {
	have := map[string]bool{}
	if runtime.GOOS == "windows" {
		f := filepath.Join(os.TempDir(), "jumpsipidy-export.json")
		exec.Command("powershell", psArgs(fmt.Sprintf(`winget export -o '%s' --accept-source-agreements | Out-Null`, f))...).Run()
		b, _ := os.ReadFile(f)
		os.Remove(f)
		var ex struct {
			Sources []struct {
				Packages []struct{ PackageIdentifier string }
			}
		}
		json.Unmarshal(b, &ex)
		ids := map[string]bool{}
		for _, src := range ex.Sources {
			for _, p := range src.Packages {
				ids[strings.ToLower(p.PackageIdentifier)] = true
			}
		}
		for _, a := range apps {
			if a.Win != "" && ids[strings.ToLower(a.Win)] {
				have[a.Name] = true
			}
		}
		return have
	}
	fp := map[string]bool{}
	if out, err := exec.Command("flatpak", "list", "--app", "--columns=application").Output(); err == nil {
		for _, l := range strings.Fields(string(out)) {
			fp[l] = true
		}
	}
	var listCmd []string
	switch s.PM {
	case "apt":
		listCmd = []string{"dpkg-query", "-W", "-f=${Package}\n"}
	case "dnf":
		listCmd = []string{"rpm", "-qa", "--qf", "%{NAME}\n"}
	case "pacman":
		listCmd = []string{"pacman", "-Qq"}
	}
	pkgs := map[string]bool{}
	if listCmd != nil {
		if out, err := exec.Command(listCmd[0], listCmd[1:]...).Output(); err == nil {
			for _, l := range strings.Fields(string(out)) {
				pkgs[l] = true
			}
		}
	}
	home, _ := os.UserHomeDir()
	for _, a := range apps {
		native := a.Native
		if v, ok := a.NativeBy[s.PM]; ok {
			native = v
		}
		switch {
		case a.Flatpak != "":
			have[a.Name] = fp[a.Flatpak]
		case a.AppImage != "":
			_, err := os.Stat(filepath.Join(home, ".local/opt", slug(a.Name), "AppRun"))
			have[a.Name] = err == nil
		case native != "":
			have[a.Name] = pkgs[strings.Fields(native)[0]]
		}
	}
	return have
}

// ---------- running

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	pctRe  = regexp.MustCompile(`(\d{1,3}(?:[.,]\d+)?)\s?%`)
	sizeRe = regexp.MustCompile(`([\d.]+)\s*(KB|MB|GB)\s*/\s*([\d.]+)\s*(KB|MB|GB)`)
)

func cleanLine(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 0xfffd {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// parseProgress finds "45%", "45.2 %" or "12.5 MB / 80 MB" in a line of output.
func parseProgress(line string) (float64, bool) {
	if m := sizeRe.FindAllStringSubmatch(line, -1); m != nil {
		x := m[len(m)-1]
		unit := map[string]float64{"KB": 1, "MB": 1024, "GB": 1048576}
		a, _ := strconv.ParseFloat(x[1], 64)
		b, _ := strconv.ParseFloat(x[3], 64)
		if b > 0 {
			return clamp(a*unit[x[2]]/(b*unit[x[4]])*100, 0, 100), true
		}
	}
	if m := pctRe.FindAllStringSubmatch(line, -1); m != nil {
		v, err := strconv.ParseFloat(strings.Replace(m[len(m)-1][1], ",", ".", 1), 64)
		if err == nil && v <= 100 {
			return v, true
		}
	}
	return 0, false
}

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// splitCRLF splits on \n and \r so progress bars that redraw with \r become lines.
func splitCRLF(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func command(j Job, s SysInfo) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(appCtx, "powershell", psArgs("[Console]::OutputEncoding=[Text.Encoding]::UTF8\n"+winPrelude+j.Script)...)
	}
	c := exec.CommandContext(appCtx, "bash", "-c", j.Script)
	sudo := "sudo -n"
	if s.Admin {
		sudo = ""
	}
	c.Env = append(os.Environ(), "SUDO="+sudo, "PM="+s.PM)
	c.Env = append(c.Env, pmEnv[s.PM]...)
	return c
}

// runJobs runs jobs one by one (package managers hold locks anyway) and streams progress to ch.
func runJobs(jobs []Job, s SysInfo, ch chan<- any) {
	for i, j := range jobs {
		ch <- jobStartMsg{i}
		if dryRun {
			ch <- jobLineMsg{i, "dry run: " + firstLine(j.Script)}
			for p := 0; p <= 100; p += 4 + i%5 {
				ch <- jobLineMsg{i, fmt.Sprintf("working... %d%%", p)}
				time.Sleep(60 * time.Millisecond)
			}
			ch <- jobDoneMsg{i, nil}
			continue
		}
		c := command(j, s)
		r, w, err := os.Pipe()
		if err != nil {
			ch <- jobDoneMsg{i, err}
			continue
		}
		c.Stdout, c.Stderr, c.Stdin = w, w, nil
		err = c.Start()
		w.Close()
		if err != nil {
			r.Close()
			ch <- jobDoneMsg{i, err}
			continue
		}
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		sc.Split(splitCRLF)
		for sc.Scan() {
			if l := cleanLine(sc.Text()); len(l) > 1 {
				ch <- jobLineMsg{i, l}
			}
		}
		r.Close()
		ch <- jobDoneMsg{i, c.Wait()}
	}
	ch <- allDoneMsg{}
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// ---------- tweak state + log file

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "jumpsipidy")
	os.MkdirAll(d, 0o755)
	return d
}

// shortcut: remembers what *this tool* applied; tweaks changed by hand elsewhere aren't detected.
func loadState() map[string]bool {
	st := map[string]bool{}
	b, err := os.ReadFile(filepath.Join(configDir(), "state.json"))
	if err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

func saveState(st map[string]bool) error {
	b, _ := json.MarshalIndent(st, "", "  ")
	p := filepath.Join(configDir(), "state.json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

var logFile *os.File

func logf(format string, a ...any) string {
	l := time.Now().Format("15:04:05 ") + fmt.Sprintf(format, a...)
	if logFile != nil {
		fmt.Fprintln(logFile, l)
	}
	return l
}
