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

// Step is one way of doing a job; a job falls back to its next step when one fails.
type Step struct {
	Label, Script string
	Root          bool
}

type Job struct {
	Name, Script string
	Steps        []Step // when set, tried in order instead of Script
	Root         bool
	Risky        bool   // from the Experimental tab
	Via          string // step currently running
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
type jobViaMsg struct {
	i   int
	via string
}

// appCtx is cancelled on quit so running installers are killed with the UI.
var appCtx, cancelApp = context.WithCancel(context.Background())

var dryRun bool

// ---------- command building

const flathubURL = "https://dl.flathub.org/repo/flathub.flatpakrepo"

var pmEnv = map[string][]string{
	"apt": {"PMI=env DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=120 install -y", "PMR=apt-get remove -y",
		"PMUP=env DEBIAN_FRONTEND=noninteractive apt-get install -y",
		"PMU=apt-get update && DEBIAN_FRONTEND=noninteractive apt-get -y full-upgrade", "PMCLEAN=apt-get -y autoremove && apt-get clean"},
	"dnf": {"PMI=dnf install -y", "PMR=dnf remove -y", "PMUP=dnf upgrade -y",
		"PMU=dnf upgrade -y --refresh", "PMCLEAN=dnf -y autoremove && dnf clean all"},
	"pacman": {"PMI=pacman -S --needed --noconfirm", "PMR=pacman -Rns --noconfirm", "PMUP=pacman -S --needed --noconfirm",
		"PMU=pacman -Syu --noconfirm", "PMCLEAN=pacman -Sc --noconfirm"},
	// shortcut: Tumbleweed prefers "zypper dup" for full upgrades; "update" is safe on both TW and Leap.
	"zypper": {"PMI=zypper --non-interactive install --auto-agree-with-licenses", "PMR=zypper --non-interactive remove",
		"PMUP=zypper --non-interactive update", "PMU=zypper --non-interactive refresh && zypper --non-interactive update", "PMCLEAN=zypper clean --all"},
	"xbps":  {"PMI=xbps-install -Sy", "PMR=xbps-remove -Ry", "PMUP=xbps-install -Syu", "PMU=xbps-install -Syu", "PMCLEAN=xbps-remove -Oo"},
	"apk":   {"PMI=apk add", "PMR=apk del", "PMUP=apk add --upgrade", "PMU=apk update && apk upgrade", "PMCLEAN=apk cache clean"},
	"eopkg": {"PMI=eopkg install -y", "PMR=eopkg remove -y", "PMUP=eopkg upgrade -y", "PMU=eopkg upgrade -y", "PMCLEAN=eopkg delete-cache"},
	"rpm-ostree": {"PMI=rpm-ostree install --idempotent --allow-inactive", "PMR=rpm-ostree uninstall",
		"PMUP=rpm-ostree install --idempotent --allow-inactive", "PMU=rpm-ostree upgrade", "PMCLEAN=rpm-ostree cleanup -bm"},
}

// appJob builds every way to install (or update, when installed) an app, best first.
func appJob(a App, s SysInfo, installed bool) (Job, bool) {
	j := Job{Name: "Installing " + a.Name, Kind: "app", Key: a.Name, Pct: -1, Risky: a.Beta}
	if installed {
		j.Name = "Updating " + a.Name
	}
	add := func(label, script string, root bool) {
		j.Steps = append(j.Steps, Step{label, script, root})
		j.Root = j.Root || root
	}
	if runtime.GOOS == "windows" {
		if a.WinCmd != "" {
			add("built-in", a.WinCmd, false)
		}
		if a.Win != "" {
			add("winget", wingetCmd(a.Win, installed), false)
			add("winget after source reset", "winget source reset --force | Out-Null; winget source update | Out-Null; "+wingetCmd(a.Win, installed), false)
		}
		if a.Choco != "" && !cfg.NoChoco {
			add("chocolatey", `if(!(Get-Command choco -ErrorAction SilentlyContinue)){ Set-ExecutionPolicy Bypass -Scope Process -Force; iex ((New-Object Net.WebClient).DownloadString('https://community.chocolatey.org/install.ps1')); $env:Path += ";$env:ProgramData\chocolatey\bin" }; choco upgrade `+a.Choco+` -y --no-progress; exit $LASTEXITCODE`, false)
		}
		return j, len(j.Steps) > 0
	}
	native := a.Native
	if v, ok := a.NativeBy[s.PM]; ok {
		native = v
	}
	var fp, nat, rest []Step
	if a.Flatpak != "" {
		script := fmt.Sprintf(`command -v flatpak >/dev/null || $SUDO $PMI flatpak
flatpak remote-add --user --if-not-exists flathub %s && flatpak install --user -y --noninteractive flathub %s`, flathubURL, a.Flatpak)
		if installed {
			script = "flatpak update -y --noninteractive " + a.Flatpak + " || " + script
		}
		fp = append(fp, Step{"flatpak", script, !s.HasFlatpak})
	}
	if native != "" && s.PM != "" {
		verb := "$PMI"
		if installed {
			verb = "$PMUP"
		}
		label := s.PM
		if s.PM == "rpm-ostree" {
			label = "rpm-ostree (active after reboot)"
		}
		nat = append(nat, Step{label, "$SUDO " + verb + " " + native, true})
	}
	if a.AUR != "" && s.AUR != "" {
		rest = append(rest, Step{"AUR (" + s.AUR + ")", "$AURH -S --needed --noconfirm " + a.AUR, true})
	}
	if a.AppImage != "" {
		rest = append(rest, Step{"AppImage", appImageScript(a), false})
	}
	order := [][]Step{fp, nat, rest}
	switch {
	case s.PM == "rpm-ostree": // immutable: layering packages is the last resort
		order = [][]Step{fp, rest, nat}
	case cfg.PreferNative:
		order = [][]Step{nat, fp, rest}
	}
	for _, group := range order {
		for _, st := range group {
			add(st.Label, st.Script, st.Root)
		}
	}
	return j, len(j.Steps) > 0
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
	j := Job{Kind: "apply", Key: t.ID, Script: t.Apply, Root: t.Root, Pct: -1, Name: t.Name, Risky: t.Cat == "Experimental" || t.Risk}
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
		if out, err := exec.Command("choco", "list", "-r").Output(); err == nil {
			for _, l := range strings.Fields(string(out)) {
				id, _, _ := strings.Cut(l, "|")
				ids["choco:"+strings.ToLower(id)] = true
			}
		}
		for _, a := range apps {
			if (a.Win != "" && ids[strings.ToLower(a.Win)]) || (a.Choco != "" && ids["choco:"+strings.ToLower(a.Choco)]) {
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
	case "dnf", "zypper", "rpm-ostree":
		listCmd = []string{"rpm", "-qa", "--qf", "%{NAME}\n"}
	case "pacman":
		listCmd = []string{"pacman", "-Qq"}
	case "xbps":
		listCmd = []string{"sh", "-c", "xbps-query -l | awk '{print $2}' | sed 's/-[^-]*$//'"}
	case "apk":
		listCmd = []string{"apk", "info"}
	case "eopkg":
		listCmd = []string{"sh", "-c", "eopkg li | awk '{print $1}'"}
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
		_, err := os.Stat(filepath.Join(home, ".local/opt", slug(a.Name), "AppRun"))
		aur := a.AUR != "" && pkgs[a.AUR]
		have[a.Name] = (a.Flatpak != "" && fp[a.Flatpak]) || (native != "" && pkgs[strings.Fields(native)[0]]) || aur || (a.AppImage != "" && err == nil)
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

func command(script string, s SysInfo) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(appCtx, "powershell", psArgs("[Console]::OutputEncoding=[Text.Encoding]::UTF8\n"+winPrelude+script)...)
	}
	c := exec.CommandContext(appCtx, "bash", "-c", linuxPrelude+script)
	sudo := "sudo -n"
	if s.Admin {
		sudo = ""
	}
	c.Env = append(os.Environ(), "SUDO="+sudo, "PM="+s.PM, "AURH="+s.AUR)
	c.Env = append(c.Env, pmEnv[s.PM]...)
	return c
}

// runJobs runs jobs one by one (package managers hold locks anyway). Each job tries its
// steps in order, retrying each cfg.Retries times, and streams progress to ch.
func runJobs(jobs []Job, s SysInfo, ch chan<- any) {
	for i, j := range jobs {
		ch <- jobStartMsg{i}
		steps := j.Steps
		if len(steps) == 0 {
			steps = []Step{{"", j.Script, j.Root}}
		}
		var err error
		for k, st := range steps {
			if k > 0 {
				ch <- jobLineMsg{i, fmt.Sprintf("↪ %s failed, trying %s", steps[k-1].Label, st.Label)}
			}
			ch <- jobViaMsg{i, st.Label}
			for try := 0; try <= cfg.Retries; try++ {
				if try > 0 {
					ch <- jobLineMsg{i, fmt.Sprintf("↻ retry %d/%d", try, cfg.Retries)}
					time.Sleep(3 * time.Second)
				}
				if err = runStep(i, k == 0 && len(steps) > 1, st.Script, s, ch); err == nil || appCtx.Err() != nil {
					break
				}
			}
			if err == nil || appCtx.Err() != nil {
				break
			}
		}
		ch <- jobDoneMsg{i, err}
	}
	ch <- allDoneMsg{}
}

func runStep(i int, hasFallback bool, script string, s SysInfo, ch chan<- any) error {
	if dryRun {
		ch <- jobLineMsg{i, "dry run: " + firstLine(script)}
		for p := 0; p <= 100; p += 4 + i%5 {
			ch <- jobLineMsg{i, fmt.Sprintf("working... %d%%", p)}
			time.Sleep(60 * time.Millisecond)
			if p > 40 && hasFallback && i%3 == 1 {
				return fmt.Errorf("dry run: pretend this method failed") // shows the fallback in demos
			}
		}
		return nil
	}
	c := command(script, s)
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	c.Stdout, c.Stderr, c.Stdin = w, w, nil
	err = c.Start()
	w.Close()
	if err != nil {
		r.Close()
		return err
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
	return c.Wait()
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
