package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf16"
)

type SysInfo struct {
	OS, Kernel, CPU, GPU, RAM, Disk, Desktop, Host, Arch string
	Cores                                                int
	PM                                                   string // winget | apt | dnf | pacman | ""
	HasFlatpak, Admin                                    bool
}

func detect() SysInfo {
	s := SysInfo{Cores: runtime.NumCPU(), Arch: runtime.GOARCH}
	s.Host, _ = os.Hostname()
	if runtime.GOOS == "windows" {
		detectWindows(&s)
	} else {
		detectLinux(&s)
	}
	return s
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
[pscustomobject]@{os="$($o.Caption) ($($o.Version))"; cpu=$c.Name.Trim(); gpu=$g; ram=[math]::Round($o.TotalVisibleMemorySize/1MB,1); free=[math]::Round($d.FreeSpace/1GB,1); size=[math]::Round($d.Size/1GB)} | ConvertTo-Json -Compress`)...).Output()
	var j struct {
		OS, CPU, GPU    string
		RAM, Free, Size float64
	}
	if json.Unmarshal(out, &j) == nil {
		s.OS, s.CPU, s.GPU = j.OS, j.CPU, j.GPU
		s.RAM = fmt.Sprintf("%.1f GB", j.RAM)
		s.Disk = diskText(j.Free, j.Size)
	}
	s.Kernel, s.Desktop = "NT", "Windows shell"
	if _, err := exec.LookPath("winget"); err == nil {
		s.PM = "winget"
	}
	s.Admin = exec.Command("net", "session").Run() == nil
}

func detectLinux(s *SysInfo) {
	s.OS = osRelease()["PRETTY_NAME"]
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		s.Kernel = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "model name" {
				s.CPU = strings.TrimSpace(v)
				break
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
			s.Disk = diskText(free/1048576, total/1048576)
		}
	}
	s.Desktop = strings.TrimSpace(os.Getenv("XDG_CURRENT_DESKTOP") + " " + os.Getenv("XDG_SESSION_TYPE"))
	for _, pm := range []string{"apt-get", "dnf", "pacman"} {
		if _, err := exec.LookPath(pm); err == nil {
			s.PM = strings.TrimSuffix(pm, "-get")
			break
		}
	}
	_, err := exec.LookPath("flatpak")
	s.HasFlatpak = err == nil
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
