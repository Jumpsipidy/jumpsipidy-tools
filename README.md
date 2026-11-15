<div align="center">

<img src="docs/boot.gif" alt="jumpsipidy tools booting: animated logo, system detection, progress bar" width="800">

# jumpsipidy tools

**One command on a fresh PC → every app you need, the latest versions, and the tweaks you always forget.**
Windows and Linux. Keyboard or mouse. Everything animated.

[![release](https://img.shields.io/github/v/release/Jumpsipidy/jumpsipidy-tools?style=for-the-badge&color=a855f7)](https://github.com/Jumpsipidy/jumpsipidy-tools/releases/latest)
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

## 📦 Apps — always the latest version

<img src="docs/apps.gif" alt="Ticking apps, searching, installing with live progress bars" width="800">

61 apps in 8 groups, **most popular first**: browsers (Chrome, Firefox, Brave, Helium, Zen…), media (VLC, Spotify, OBS…),
chat, gaming launchers, dev tools, utilities, office, and accessibility (on-screen keyboard included).

| On | Installs with | Why |
|----|---------------|-----|
| Windows | `winget` | official packages, always the newest version |
| Linux | Flathub → AppImage → `apt` / `dnf` / `pacman` | the same app on every distro, always up to date |

Already have an app? It shows `✓ installed`, and pressing Enter **updates it** instead.

---

## 🛠 Tweaks, presets & tools

<img src="docs/tweaks.gif" alt="Tweaks with ON/OFF state, presets, tools, debug log and keybind help" width="800">

- **Tweaks** — 40+ performance, privacy, comfort and system tweaks with live **ON / OFF**. Tick an ON tweak to **undo** it.
  On Windows, a restore point is created before the first change.
- **Presets** — 🎮 Gaming · 🧹 Clean install · 🔒 Max privacy · 🐢 Low-end PC · 🐧 Dual-boot friendly
- **Tools** — update everything, clean caches, firmware updates, NVIDIA driver, media codecs, SFC / DISM repair, DNS flush, network reset
- **Debug** — full system info plus a live log of every command and its output (also saved to a file)

<details>
<summary><b>Everything the tweaks change</b></summary>

**Windows**: Ultimate Performance power plan · Game DVR off · mouse acceleration off · HW GPU scheduling ·
no network throttling · background apps off · visual effects for performance · transparency off · hibernation off ·
telemetry off · Copilot off · Recall off · Bing in Start off · ads & suggestions off · activity history off ·
remove preinstalled junk · show file extensions · show hidden files · old right-click menu · dark mode ·
no Sticky Keys popup · "End task" in taskbar · left taskbar · Explorer opens This PC · Fast Startup off ·
UTC clock for dual-boot · long paths

**Linux**: CPU performance mode · flat mouse acceleration (GNOME) · GameMode · swappiness 10 · vm.max_map_count ·
weekly SSD TRIM · GNOME/KDE indexer off · Ubuntu crash reporter off · ufw firewall · dark mode · min/max buttons ·
battery % · Flathub

Every command is readable in [`catalog.go`](catalog.go).
</details>

---

## ⌨️ Keys (the mouse works everywhere too)

| Key | Does |
|-----|------|
| `↑` `↓` / `j` `k` / wheel | move |
| `Space` / click | tick (on a group header: the whole group) |
| `Enter` / click ▶ | install · apply · run |
| `←` `→` | fold / unfold a group |
| `Tab` / `1`–`5` / click | switch tabs |
| `/` | search |
| `a` / `n` | tick all / none |
| `u` | update everything |
| `r` | rescan installed apps |
| `?` | all keybinds |
| `q` | quit |

---

## 🧪 Build it yourself

```bash
git clone https://github.com/Jumpsipidy/jumpsipidy-tools && cd jumpsipidy-tools
go run . --dry-run
go test ./...
```

- **Add apps / tweaks / presets:** edit [`catalog.go`](catalog.go). That's the only file you touch.
- **Release:** `git tag v0.2.0 && git push --tags`. GitHub Actions builds Windows + Linux (x64 and ARM)
  and the one-line commands pick it up automatically.
- **Regenerate the GIFs:** `JUMPSIPIDY_RECORD=frames go test -run TestRecord . && python3 tools/gif.py frames docs`

Tweak state and the log live in `~/.config/jumpsipidy/` (Windows: `%APPDATA%\jumpsipidy\`).

> ⚠️ Tweaks change system settings. Each one shows exactly what it does, most can be undone, and
> one-way ones are marked `⚠ one-way`. Use `--dry-run` first if you're unsure.
