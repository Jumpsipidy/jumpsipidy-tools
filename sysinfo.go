package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

type SysInfo struct {
	OS, Kernel, CPU, GPU, RAM, Disk, Desktop, Host, Arch string
	Cores                                                int
	PM                                                   string // winget | apt | dnf | pacman | zypper | rpm-ostree | ""
	AUR                                                  string // paru | yay | ""
	HasFlatpak, Admin                                    bool
	Tags                                                 map[string]bool // see needOK
	Type                                                 string          // Desktop | Laptop | Virtual machine
	FreeGB                                               float64         // free space on the system disk, 0 = unknown
	Driver                                               string          // GPU driver in use, with a warning when it looks old
}

func detect() SysInfo {
	s := SysInfo{Cores: runtime.NumCPU(), Arch: runtime.GOARCH, Tags: map[string]bool{runtime.GOOS: true}, Type: "Desktop"}
	s.Host, _ = os.Hostname()
	if runtime.GOOS == "windows" {
		detectWindows(&s)
	} else {
		detectLinux(&s)
	}
	for _, t := range []string{s.PM, s.AUR} {
		s.Tags[t] = t != ""
	}
	if s.AUR != "" {
		s.Tags["aur"] = true
	}
	if s.Tags["laptop"] {
		s.Type = "Laptop"
	}
	if s.Tags["vm"] {
		s.Type = "Virtual machine"
	}
	var gpus []string
	for _, v := range []string{"nvidia", "amd", "intel"} {
		if s.Tags[v] {
			gpus = append(gpus, map[string]string{"nvidia": "NVIDIA", "amd": "AMD", "intel": "Intel"}[v])
		}
	}
	if len(gpus) > 0 {
		s.Type += " · " + strings.Join(gpus, " + ") + " graphics"
	}
	return s
}

// needOK reports whether this PC matches a Need string: space-separated terms that must
// all hold; a term is "a|b" (any of them) and "!x" means "not x". Empty = always.
func needOK(need string, tags map[string]bool) bool {
	for _, term := range strings.Fields(need) {
		if neg := strings.HasPrefix(term, "!"); neg {
			if tags[term[1:]] {
				return false
			}
			continue
		}
		any := false
		for _, alt := range strings.Split(term, "|") {
			any = any || tags[alt]
		}
		if !any {
			return false
		}
	}
	return true
}

// psArgs runs PowerShell with an encoded command so quotes never get mangled.
func psArgs(script string) []string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, r := range u {
		b[i*2], b[i*2+1] = byte(r), byte(r>>8)
	}
	return []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(b)}
}

func detectWindows(s *SysInfo) {
	out, _ := exec.Command("powershell", psArgs(`$o=Get-CimInstance Win32_OperatingSystem; $c=Get-CimInstance Win32_Processor | Select-Object -First 1
$g=(Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name }) -join ', '
$d=Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='$env:SystemDrive'"
$ven=(Get-CimInstance Win32_VideoController | ForEach-Object { $_.PNPDeviceID }) -join ','
$drv=(Get-CimInstance Win32_VideoController | Where-Object { $_.PNPDeviceID -like 'PCI*' } | ForEach-Object { "{0} ({1:yyyy-MM-dd}){2}" -f $_.DriverVersion,$_.DriverDate,$(if(((Get-Date)-$_.DriverDate).Days -gt 365){' - over a year old, check Drivers tab'}else{''}) }) -join ', '
$cs=Get-CimInstance Win32_ComputerSystem; $bat=[bool](Get-CimInstance Win32_Battery)
[pscustomobject]@{os="$($o.Caption) ($($o.Version))"; build=[int]$o.BuildNumber; drv=$drv; ven=$ven; model="$($cs.Manufacturer) $($cs.Model)"; bat=$bat; cpu=$c.Name.Trim(); gpu=$g; ram=[math]::Round($o.TotalVisibleMemorySize/1MB,1); free=[math]::Round($d.FreeSpace/1GB,1); size=[math]::Round($d.Size/1GB)} | ConvertTo-Json -Compress`)...).Output()
	var j struct {
		OS, CPU, GPU, Ven, Model, Drv string
		RAM, Free, Size               float64
		Build                         int
		Bat                           bool
	}
	if json.Unmarshal(out, &j) == nil {
		s.OS, s.CPU, s.GPU = j.OS, j.CPU, j.GPU
		s.RAM = fmt.Sprintf("%.1f GB", j.RAM)
		s.Disk, s.FreeGB = diskText(j.Free, j.Size), j.Free
		ven := strings.ToUpper(j.Ven)
		s.Tags["nvidia"], s.Tags["amd"], s.Tags["intel"] = strings.Contains(ven, "VEN_10DE"), strings.Contains(ven, "VEN_1002"), strings.Contains(ven, "VEN_8086")
		s.Tags["win11"], s.Tags["win10"] = j.Build >= 22000, j.Build > 0 && j.Build < 22000
		s.Tags["laptop"], s.Driver = j.Bat, j.Drv
		s.Tags["vm"] = containsAny(strings.ToLower(j.Model), "virtual", "vmware", "kvm", "qemu", "hyper-v")
		s.Tags["cpu-intel"], s.Tags["cpu-amd"] = strings.Contains(j.CPU, "Intel"), strings.Contains(j.CPU, "AMD")
	}
	if _, err := exec.LookPath("choco"); err == nil {
		s.Tags["choco"] = true
	}
	s.Kernel, s.Desktop = "NT", "Windows shell"
	if _, err := exec.LookPath("winget"); err == nil {
		s.PM = "winget"
	}
	s.Admin = exec.Command("net", "session").Run() == nil
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func detectLinux(s *SysInfo) {
	rel := osRelease()
	s.OS = rel["PRETTY_NAME"]
	for _, t := range append(strings.Fields(rel["ID"]+" "+rel["ID_LIKE"]+" "+rel["VARIANT_ID"]), strings.FieldsFunc(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")+":"+os.Getenv("XDG_SESSION_TYPE")), func(r rune) bool { return r == ':' })...) {
		s.Tags[t] = true
	}
	vendors := map[string]string{"0x10de": "nvidia", "0x1002": "amd", "0x8086": "intel"}
	cards, _ := filepath.Glob("/sys/class/drm/card*/device/vendor")
	var drivers []string
	for _, c := range cards {
		if b, err := os.ReadFile(c); err == nil {
			s.Tags[vendors[strings.TrimSpace(string(b))]] = true
		}
		if d, err := os.Readlink(filepath.Join(filepath.Dir(c), "driver")); err == nil && !slices.Contains(drivers, filepath.Base(d)) {
			drivers = append(drivers, filepath.Base(d))
			s.Tags[filepath.Base(d)] = true // nvidia, nouveau, amdgpu, i915, xe...
		}
	}
	if b, err := os.ReadFile("/proc/driver/nvidia/version"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 7 {
			drivers = append(drivers, "NVIDIA "+f[7])
		}
	}
	s.Driver = strings.Join(drivers, ", ")
	if s.Tags["nouveau"] {
		s.Driver += " - open nouveau driver, install NVIDIA's in the Drivers tab for gaming"
	}
	if bats, _ := filepath.Glob("/sys/class/power_supply/BAT*"); len(bats) > 0 {
		s.Tags["laptop"] = true
	}
	s.Tags["vm"] = exec.Command("systemd-detect-virt", "--vm", "-q").Run() == nil
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		s.Kernel = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(l, ":")
			switch k = strings.TrimSpace(k); {
			case ok && k == "vendor_id":
				s.Tags[map[string]string{"GenuineIntel": "cpu-intel", "AuthenticAMD": "cpu-amd"}[strings.TrimSpace(v)]] = true
			case ok && k == "model name" && s.CPU == "":
				s.CPU = strings.TrimSpace(v)
			}
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		f := strings.Fields(string(b)) // "MemTotal: 32768000 kB ..."
		if len(f) > 1 {
			kb, _ := strconv.ParseFloat(f[1], 64)
			s.RAM = fmt.Sprintf("%.1f GB", kb/1048576)
		}
	}
	if out, err := exec.Command("lspci").Output(); err == nil {
		var gpus []string
		for _, l := range strings.Split(string(out), "\n") {
			if strings.Contains(l, "VGA") || strings.Contains(l, "3D controller") || strings.Contains(l, "Display controller") {
				if _, v, ok := strings.Cut(l, ": "); ok {
					gpus = append(gpus, v)
				}
			}
		}
		s.GPU = strings.Join(gpus, ", ")
	}
	if out, err := exec.Command("df", "-Pk", "/").Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if f := strings.Fields(lines[len(lines)-1]); len(f) >= 4 {
			total, _ := strconv.ParseFloat(f[1], 64)
			free, _ := strconv.ParseFloat(f[3], 64)
			s.Disk, s.FreeGB = diskText(free/1048576, total/1048576), free/1048576
		}
	}
	s.Desktop = strings.TrimSpace(os.Getenv("XDG_CURRENT_DESKTOP") + " " + os.Getenv("XDG_SESSION_TYPE"))
	for _, pm := range []string{"apt-get", "dnf", "pacman", "zypper", "xbps-install", "apk", "eopkg"} {
		if _, err := exec.LookPath(pm); err == nil {
			s.PM = strings.TrimSuffix(strings.TrimSuffix(pm, "-get"), "-install")
			break
		}
	}
	if _, err := os.Stat("/run/ostree-booted"); err == nil {
		s.PM = "rpm-ostree" // immutable Fedora (Silverblue, Bazzite...)
	}
	for _, h := range []string{"paru", "yay"} {
		if _, err := exec.LookPath(h); err == nil && s.AUR == "" {
			s.AUR = h
		}
	}
	_, err := exec.LookPath("flatpak")
	s.HasFlatpak = err == nil
	s.Tags["flatpak"] = s.HasFlatpak
	s.Admin = os.Geteuid() == 0
}

func osRelease() map[string]string {
	m := map[string]string{}
	b, _ := os.ReadFile("/etc/os-release")
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[k] = strings.Trim(v, `"`)
		}
	}
	return m
}

func orUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

// diskText warns when the system disk is nearly full (installs will fail).
func diskText(free, total float64) string {
	t := fmt.Sprintf("%.0f GB free of %.0f GB", free, total)
	if free < 10 {
		t = fmt.Sprintf("%.1f GB free of %.0f GB  ⚠ almost full", free, total)
	}
	return t
}
