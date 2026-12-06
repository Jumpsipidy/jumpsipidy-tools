<div align="center">

<img src="docs/boot.gif" alt="jumpsipidy tools booting: animated logo, system detection, progress bar" width="800">

# jumpsipidy tools

**One command on a fresh PC → every app you need, the latest versions, and the tweaks you always forget.**
Windows and Linux. Keyboard or mouse. Everything animated.

[![release](https://img.shields.io/github/v/release/Jumpsipidy/jumpsipidy-tools?style=for-the-badge&color=a855f7)](https://github.com/Jumpsipidy/jumpsipidy-tools/releases/latest)
[![case study](https://img.shields.io/badge/Case_Study-jumpsipidy.online-1748d8?style=for-the-badge&logo=googlechrome&logoColor=white)](https://jumpsipidy.online/en/projects/jumpsipidy-tools/)
![windows](https://img.shields.io/badge/Windows-10%20%7C%2011-22d3ee?style=for-the-badge&logo=windows)
![linux](https://img.shields.io/badge/Linux-Ubuntu%20%7C%20Fedora%20%7C%20Arch-ff4fd8?style=for-the-badge&logo=linux&logoColor=white)
![go](https://img.shields.io/badge/made%20with-Go-5b8cff?style=for-the-badge&logo=go&logoColor=white)

</div>

---

## ⚡ Run it

**Windows** — open PowerShell and paste:

```powershell
irm https://raw.githubusercontent.com/Jumpsipidy/jumpsipidy-tools/main/install.ps1 | iex
```

**Linux** — open a terminal and paste:

```bash
curl -fsSL https://raw.githubusercontent.com/Jumpsipidy/jumpsipidy-tools/main/install.sh | bash
```

It downloads the newest release, detects your OS and hardware, and opens. Nothing to install first.
Want to look around without changing anything? Add `--dry-run`.

---

## 📦 Apps: 240 of them, always the latest version

<img src="docs/apps.gif" alt="Ticking apps in subgroups, searching, installing with live progress and an automatic fallback" width="800">

Starts with **★ Essentials** (what almost every new PC needs), then categories **and subgroups**, all closed so it's easy to scan:
Browsers, Media, **Creative** (drawing, pixel art, photo, 3D / CAD / 3D printing, music production, game dev), Communication, Gaming,
Dev tools, Utilities (disk space, productivity, security, hardware/RGB/fans, local AI, downloads…), Office, Accessibility. Most popular first.

**If one install method fails, it tries the next one automatically:**

| On | Tries, in order |
|----|-----------------|
| Windows | `winget` → `winget` after a source reset → Chocolatey (installed for you if missing) |
| Linux | Flathub → your distro's package (`apt` / `dnf` / `pacman` / `zypper`) → AUR → AppImage |
| Fedora Atomic / Bazzite | Flathub → AppImage → `rpm-ostree` layering (last, needs a reboot) |

Each method is retried before it falls back (adjustable in Settings). Already installed? It shows `✓ installed`, and Enter **updates** it.
A failed batch? Press `r` on the results screen to retry only the failed ones.

---

## 🛠 Tweaks, drivers, tools & experimental

<img src="docs/tweaks.gif" alt="Tweaks, presets, drivers, experimental, settings and debug tabs" width="800">

| Tab | What's inside |
|-----|---------------|
| **Tweaks** | 45 Windows + 23 Linux tweaks with live **ON / OFF**. Tick an ON tweak to **undo** it. `⟳` = needs a reboot. Windows makes a restore point first. |
| **Presets** | 🎮 Gaming · 🧹 Clean install · 🔒 Max privacy · 🐢 Low-end PC · 🐧 Dual-boot friendly |
| **Drivers** | Detects your GPU **and the driver in use** (warns when it's over a year old or on nouveau). **"Check if my drivers are up to date"** lists versions and every pending driver update. Then only what fits: NVIDIA driver for your distro, Vulkan + 32-bit for Steam, CPU microcode, firmware, codecs, game runtimes (VC++ / DirectX / .NET), Wine |
| **Tools** | **Disk cleanup** (29 cleaners: update caches, shader caches, crash dumps, browser/dev caches, old kernels, logs, orphans, plus ⚠ aggressive ones: WinSxS reset, Windows.old, restore points, CompactOS, wipe ~/.cache…, each prints how much it freed), Maintenance, Repair, Network |
| **Experimental** | 28 Windows + 19 Linux: ⚠ risky FPS tweaks (mitigations, HVCI, core parking, timer resolution, Nagle, kernel args, zram, swap off…), **remove AI & bloat** (Copilot, Recall, Click to Do, OneDrive, Xbox, Teams, Edge, telemetry tasks, snap, Akonadi…), update control, **beta & nightly apps**. Extra red warning before running. |
| **Settings** | Prefer distro packages over Flatpak · Chocolatey fallback · retries · skip the boot animation |
| **Debug** | Full system info and a live log of every command and its output (also saved to a file) |

**Smart detection:** OS and version (Windows 10/11 build), distro family, desktop (GNOME / KDE / …), Wayland/X11, GPU and CPU vendor,
laptop vs desktop vs VM, AUR helper, Chocolatey, free disk space. Tweaks and drivers that don't fit your PC are hidden.

**Linux support:** Ubuntu, Pop!_OS, Mint, Debian · Fedora · Arch, CachyOS, EndeavourOS, Manjaro (+ AUR via paru/yay) ·
openSUSE Tumbleweed / Leap · Bazzite, Silverblue and other Fedora Atomic systems · Void · Alpine · Solus.

Every command is readable in [`catalog.go`](catalog.go) and [`extras.go`](extras.go); apps are in [`apps.go`](apps.go).

---

## ⌨️ Keys (the mouse works everywhere too)

| Key | Does |
|-----|------|
| `↑` `↓` / `j` `k` / wheel | move |
| `Space` / click | tick (on a group header: the whole group) |
| `Enter` / click ▶ | install · apply · run |
| `←` `→` | fold / unfold a group |
| `Tab` / `1`–`8` / click | switch tabs |
| `/` | search |
| `a` / `n` | tick all / none |
| `u` | update everything |
| `r` | rescan installed apps (on the results screen: retry failed) |
| `?` | all keybinds |
| `q` | quit |

---

## 🧪 Build it yourself

```bash
git clone https://github.com/Jumpsipidy/jumpsipidy-tools && cd jumpsipidy-tools
go run . --dry-run
go test ./...
```

- **Add apps:** [`apps.go`](apps.go). **Tweaks / drivers / presets:** [`catalog.go`](catalog.go) and [`extras.go`](extras.go).
- **Release:** `git tag v0.2.0 && git push --tags`. GitHub Actions builds Windows + Linux (x64 and ARM)
  and the one-line commands pick it up automatically.
- **Regenerate the GIFs:** `JUMPSIPIDY_RECORD=frames go test -run TestRecord . && python3 tools/gif.py frames docs`

Tweak state and the log live in `~/.config/jumpsipidy/` (Windows: `%APPDATA%\jumpsipidy\`).

> ⚠️ Tweaks change system settings. Each one shows exactly what it does, most can be undone, and
> one-way ones are marked `⚠ one-way`. Use `--dry-run` first if you're unsure.

---

Built by **Elijas Damarodas** ([jumpsipidy.online](https://jumpsipidy.online)) · [Read the full case study](https://jumpsipidy.online/en/projects/jumpsipidy-tools/) · [More projects](https://jumpsipidy.online/en/projects/)

