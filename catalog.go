package main

// Everything jumpsipidy tools can install, tweak or run lives in this file.
// Order inside a category = popularity (most popular first).

// Tweak is a reversible change. Revert == "" makes it a one-shot action.
// Windows commands are PowerShell (with winPrelude), Linux ones are bash with
// $SUDO $PM $PMI $PMR $PMUP $PMU $PMCLEAN set by the runner.
type Tweak struct {
	ID, Name, Desc, Cat, OS string
	Sub, Need               string // Need: tags this PC must have, see needOK
	Reboot                  bool
	Risk                    bool // warn like Experimental (used by aggressive cleanup tools)
	Apply, Revert           string
	Root                    bool // Linux: needs sudo
}

func (t Tweak) Toggle() bool { return t.Revert != "" }

const winPrelude = `$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'
function S($p,$n,$v,$t='DWord'){ if(!(Test-Path $p)){ New-Item $p -Force | Out-Null }; New-ItemProperty -Path $p -Name $n -Value $v -PropertyType $t -Force | Out-Null }
function D($p,$n){ Remove-ItemProperty -Path $p -Name $n -ErrorAction SilentlyContinue }
function RestartExplorer { Stop-Process -Name explorer -Force -ErrorAction SilentlyContinue }
$adv='HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'
$pers='HKCU:\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize'
$cdm='HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'
`

var tweakCats = []string{"Performance", "Privacy", "Comfort", "System", "Tools"}

var tweaks = append(append(baseTweaks, moreTweaks...), v101Tweaks...)

var baseTweaks = []Tweak{
	// ---------------- Windows: Performance
	{ID: "w-powerplan", OS: "windows", Cat: "Performance", Name: "Ultimate Performance power plan", Desc: "CPU never parks or down-clocks",
		Apply:  `$g = powercfg -list | Select-String 'Ultimate Performance' | Select-Object -First 1; if(!$g){ $g = powercfg -duplicatescheme e9a42b02-d5df-448d-aa00-03f14749eb61 }; if("$g" -match '([0-9a-fA-F-]{36})'){ powercfg -setactive $matches[1] } else { throw 'could not create plan' }`,
		Revert: `powercfg -setactive 381b4222-f694-41f0-9685-ff5bb260df2e`},
	{ID: "w-gamedvr", OS: "windows", Cat: "Performance", Name: "Turn off Game DVR / Game Bar capture", Desc: "Background recording costs FPS",
		Apply:  `S 'HKCU:\System\GameConfigStore' GameDVR_Enabled 0; S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\GameDVR' AppCaptureEnabled 0; S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\GameDVR' AllowGameDVR 0`,
		Revert: `S 'HKCU:\System\GameConfigStore' GameDVR_Enabled 1; S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\GameDVR' AppCaptureEnabled 1; D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\GameDVR' AllowGameDVR`},
	{ID: "w-mouseaccel", Reboot: true, OS: "windows", Cat: "Performance", Name: "Turn off mouse acceleration", Desc: "1:1 aim (\"Enhance pointer precision\" off), after sign-out",
		Apply:  `$m='HKCU:\Control Panel\Mouse'; S $m MouseSpeed '0' String; S $m MouseThreshold1 '0' String; S $m MouseThreshold2 '0' String`,
		Revert: `$m='HKCU:\Control Panel\Mouse'; S $m MouseSpeed '1' String; S $m MouseThreshold1 '6' String; S $m MouseThreshold2 '10' String`},
	{ID: "w-hags", Reboot: true, OS: "windows", Cat: "Performance", Name: "Hardware-accelerated GPU scheduling", Desc: "Lower latency on modern GPUs, after reboot",
		Apply:  `S 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers' HwSchMode 2`,
		Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers' HwSchMode 1`},
	{ID: "w-netthrottle", OS: "windows", Cat: "Performance", Name: "No network throttling for games", Desc: "Multimedia scheduler stops capping network",
		Apply:  `$k='HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; S $k NetworkThrottlingIndex -1; S $k SystemResponsiveness 0`,
		Revert: `$k='HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; S $k NetworkThrottlingIndex 10; S $k SystemResponsiveness 20`},
	{ID: "w-bgapps", OS: "windows", Cat: "Performance", Name: "Stop background apps", Desc: "Store apps can't run in the background",
		Apply:  `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\BackgroundAccessApplications' GlobalUserDisabled 1`,
		Revert: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\BackgroundAccessApplications' GlobalUserDisabled 0`},
	{ID: "w-visualfx", OS: "windows", Cat: "Performance", Name: "Visual effects: best performance", Desc: "Fewer animations and shadows",
		Apply:  `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\VisualEffects' VisualFXSetting 2`,
		Revert: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\VisualEffects' VisualFXSetting 0`},
	{ID: "w-transparency", OS: "windows", Cat: "Performance", Name: "Turn off transparency", Desc: "Solid taskbar and menus",
		Apply: `S $pers EnableTransparency 0`, Revert: `S $pers EnableTransparency 1`},
	{ID: "w-hibernate", OS: "windows", Cat: "Performance", Name: "Turn off hibernation", Desc: "Frees disk space equal to your RAM",
		Apply: `powercfg /h off`, Revert: `powercfg /h on`},

	// ---------------- Windows: Privacy
	{ID: "w-telemetry", OS: "windows", Cat: "Privacy", Name: "Turn off telemetry", Desc: "Stops the DiagTrack data service",
		Apply:  `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' AllowTelemetry 0; Stop-Service DiagTrack -Force -ErrorAction SilentlyContinue; Set-Service DiagTrack -StartupType Disabled`,
		Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' AllowTelemetry; Set-Service DiagTrack -StartupType Automatic; Start-Service DiagTrack -ErrorAction SilentlyContinue`},
	{ID: "w-copilot", Need: "win11", OS: "windows", Cat: "Privacy", Name: "Turn off Copilot", Desc: "Removes Copilot and its taskbar button",
		Apply:  `S 'HKCU:\Software\Policies\Microsoft\Windows\WindowsCopilot' TurnOffWindowsCopilot 1; S $adv ShowCopilotButton 0`,
		Revert: `D 'HKCU:\Software\Policies\Microsoft\Windows\WindowsCopilot' TurnOffWindowsCopilot; S $adv ShowCopilotButton 1`},
	{ID: "w-recall", Need: "win11", OS: "windows", Cat: "Privacy", Name: "Turn off Recall", Desc: "No AI screenshots of your screen",
		Apply:  `S 'HKCU:\Software\Policies\Microsoft\Windows\WindowsAI' DisableAIDataAnalysis 1`,
		Revert: `D 'HKCU:\Software\Policies\Microsoft\Windows\WindowsAI' DisableAIDataAnalysis`},
	{ID: "w-bing", OS: "windows", Cat: "Privacy", Name: "No Bing in Start search", Desc: "Start menu searches only your PC",
		Apply:  `S 'HKCU:\Software\Policies\Microsoft\Windows\Explorer' DisableSearchBoxSuggestions 1; RestartExplorer`,
		Revert: `D 'HKCU:\Software\Policies\Microsoft\Windows\Explorer' DisableSearchBoxSuggestions; RestartExplorer`},
	{ID: "w-ads", OS: "windows", Cat: "Privacy", Name: "Turn off ads and suggestions", Desc: "Start, lock screen, auto-installed apps",
		Apply:  `'SilentInstalledAppsEnabled','SystemPaneSuggestionsEnabled','SoftLandingEnabled','SubscribedContent-338388Enabled','SubscribedContent-338389Enabled','SubscribedContent-353694Enabled','SubscribedContent-353696Enabled' | ForEach-Object { S $cdm $_ 0 }; S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' Enabled 0; S $adv Start_IrisRecommendations 0`,
		Revert: `'SilentInstalledAppsEnabled','SystemPaneSuggestionsEnabled','SoftLandingEnabled','SubscribedContent-338388Enabled','SubscribedContent-338389Enabled','SubscribedContent-353694Enabled','SubscribedContent-353696Enabled' | ForEach-Object { S $cdm $_ 1 }; S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' Enabled 1; S $adv Start_IrisRecommendations 1`},
	{ID: "w-activity", OS: "windows", Cat: "Privacy", Name: "Turn off activity history", Desc: "Windows stops logging what you open",
		Apply:  `$k='HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; 'PublishUserActivities','EnableActivityFeed','UploadUserActivities' | ForEach-Object { S $k $_ 0 }`,
		Revert: `$k='HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; 'PublishUserActivities','EnableActivityFeed','UploadUserActivities' | ForEach-Object { D $k $_ }`},
	{ID: "w-debloat", OS: "windows", Cat: "Privacy", Name: "Remove preinstalled junk apps", Desc: "Candy Crush, News, Solitaire, Clipchamp... (one-way, reinstall from Store)",
		Apply: `'Microsoft.BingNews','Microsoft.BingWeather','Microsoft.GetHelp','Microsoft.MicrosoftSolitaireCollection','Microsoft.People','Microsoft.WindowsFeedbackHub','Microsoft.MicrosoftOfficeHub','Microsoft.Todos','Clipchamp.Clipchamp','Microsoft.PowerAutomateDesktop','Microsoft.549981C3F5F10','king.com.CandyCrushSaga','king.com.CandyCrushSodaSaga','Microsoft.MixedReality.Portal','Microsoft.SkypeApp','Microsoft.ZuneVideo' | ForEach-Object { $p = Get-AppxPackage -Name $_ -AllUsers -ErrorAction SilentlyContinue; if($p){ $p | Remove-AppxPackage -AllUsers -ErrorAction SilentlyContinue; Write-Output "removed $_" } }`},

	// ---------------- Windows: Comfort
	{ID: "w-ext", OS: "windows", Cat: "Comfort", Name: "Show file extensions", Desc: "See .exe .png .txt in Explorer",
		Apply: `S $adv HideFileExt 0; RestartExplorer`, Revert: `S $adv HideFileExt 1; RestartExplorer`},
	{ID: "w-hidden", OS: "windows", Cat: "Comfort", Name: "Show hidden files", Desc: "Explorer shows hidden folders",
		Apply: `S $adv Hidden 1; RestartExplorer`, Revert: `S $adv Hidden 2; RestartExplorer`},
	{ID: "w-classicmenu", Need: "win11", OS: "windows", Cat: "Comfort", Name: "Old right-click menu", Desc: "Windows 11: skip \"Show more options\"",
		Apply:  `New-Item -Path 'HKCU:\Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32' -Value '' -Force | Out-Null; RestartExplorer`,
		Revert: `Remove-Item 'HKCU:\Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}' -Recurse -Force -ErrorAction SilentlyContinue; RestartExplorer`},
	{ID: "w-dark", OS: "windows", Cat: "Comfort", Name: "Dark mode", Desc: "Apps and system go dark",
		Apply: `S $pers AppsUseLightTheme 0; S $pers SystemUsesLightTheme 0`, Revert: `S $pers AppsUseLightTheme 1; S $pers SystemUsesLightTheme 1`},
	{ID: "w-sticky", OS: "windows", Cat: "Comfort", Name: "No Sticky Keys popup", Desc: "Pressing Shift 5x in games stops nagging",
		Apply: `S 'HKCU:\Control Panel\Accessibility\StickyKeys' Flags '506' String`, Revert: `S 'HKCU:\Control Panel\Accessibility\StickyKeys' Flags '510' String`},
	{ID: "w-endtask", Need: "win11", OS: "windows", Cat: "Comfort", Name: "\"End task\" in taskbar right-click", Desc: "Kill frozen apps from the taskbar",
		Apply: `S "$adv\TaskbarDeveloperSettings" TaskbarEndTask 1`, Revert: `S "$adv\TaskbarDeveloperSettings" TaskbarEndTask 0`},
	{ID: "w-taskbarleft", Need: "win11", OS: "windows", Cat: "Comfort", Name: "Taskbar icons on the left", Desc: "Windows 10 style",
		Apply: `S $adv TaskbarAl 0`, Revert: `S $adv TaskbarAl 1`},
	{ID: "w-thispc", OS: "windows", Cat: "Comfort", Name: "Explorer opens \"This PC\"", Desc: "Instead of Home/Quick access",
		Apply: `S $adv LaunchTo 1`, Revert: `D $adv LaunchTo`},

	// ---------------- Windows: System
	{ID: "w-faststartup", Reboot: true, OS: "windows", Cat: "System", Name: "Turn off Fast Startup", Desc: "Needed for dual-boot; real shutdowns",
		Apply:  `S 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power' HiberbootEnabled 0`,
		Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power' HiberbootEnabled 1`},
	{ID: "w-utc", Reboot: true, OS: "windows", Cat: "System", Name: "Hardware clock in UTC", Desc: "Fixes the clock jumping when dual-booting Linux",
		Apply:  `S 'HKLM:\SYSTEM\CurrentControlSet\Control\TimeZoneInformation' RealTimeIsUniversal 1`,
		Revert: `D 'HKLM:\SYSTEM\CurrentControlSet\Control\TimeZoneInformation' RealTimeIsUniversal`},
	{ID: "w-longpaths", OS: "windows", Cat: "System", Name: "Allow long file paths", Desc: "Paths over 260 characters (dev tools need it)",
		Apply:  `S 'HKLM:\SYSTEM\CurrentControlSet\Control\FileSystem' LongPathsEnabled 1`,
		Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\FileSystem' LongPathsEnabled 0`},

	// ---------------- Windows: Tools (one-shot)
	{ID: "w-restore", Sub: "Maintenance", OS: "windows", Cat: "Tools", Name: "Create a restore point", Desc: "Snapshot to roll back to",
		Apply: `Enable-ComputerRestore -Drive "$env:SystemDrive\"; Checkpoint-Computer -Description 'jumpsipidy tools' -RestorePointType MODIFY_SETTINGS; Write-Output 'restore point created'`},
	{ID: "w-updateall", Sub: "Maintenance", OS: "windows", Cat: "Tools", Name: "Update every app", Desc: "winget upgrade --all",
		Apply: `winget upgrade --all --include-unknown --silent --accept-source-agreements --accept-package-agreements`},
	{ID: "w-temp", Sub: "Disk cleanup", OS: "windows", Cat: "Tools", Name: "Clean temp files", Desc: "Empties user and Windows temp folders",
		Apply: `Remove-Item "$env:TEMP\*" -Recurse -Force -ErrorAction SilentlyContinue; Remove-Item "$env:SystemRoot\Temp\*" -Recurse -Force -ErrorAction SilentlyContinue; Write-Output 'temp cleaned'`},
	{ID: "w-dns", Sub: "Network", OS: "windows", Cat: "Tools", Name: "Flush DNS", Desc: "Fixes some \"site won't load\" problems", Apply: `ipconfig /flushdns`},
	{ID: "w-netreset", Sub: "Network", OS: "windows", Cat: "Tools", Name: "Reset network stack", Desc: "Winsock + TCP/IP reset, reboot after", Apply: `netsh winsock reset; netsh int ip reset`},
	{ID: "w-sfc", Sub: "Repair", OS: "windows", Cat: "Tools", Name: "Repair system files (SFC)", Desc: "sfc /scannow, takes a while", Apply: `sfc /scannow`},
	{ID: "w-dism", Sub: "Repair", OS: "windows", Cat: "Tools", Name: "Repair Windows image (DISM)", Desc: "Fixes what SFC can't", Apply: `DISM /Online /Cleanup-Image /RestoreHealth`},
	{ID: "w-osk", Sub: "Other", OS: "windows", Cat: "Tools", Name: "Open on-screen keyboard", Desc: "Click keys with the mouse", Apply: `Start-Process osk`},
	{ID: "w-wu", Sub: "Maintenance", OS: "windows", Cat: "Tools", Name: "Open Windows Update", Desc: "Drivers and security updates", Apply: `Start-Process ms-settings:windowsupdate`},

	// ---------------- Linux: Performance
	{ID: "l-cpuperf", OS: "linux", Cat: "Performance", Root: true, Name: "CPU performance mode", Desc: "power-profiles / system76-power / tuned / governor",
		Apply: `if command -v powerprofilesctl >/dev/null; then powerprofilesctl set performance
elif command -v system76-power >/dev/null; then system76-power profile performance
elif command -v tuned-adm >/dev/null; then $SUDO tuned-adm profile throughput-performance
else for g in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do echo performance | $SUDO tee "$g" >/dev/null; done; fi`,
		Revert: `if command -v powerprofilesctl >/dev/null; then powerprofilesctl set balanced
elif command -v system76-power >/dev/null; then system76-power profile balanced
elif command -v tuned-adm >/dev/null; then $SUDO tuned-adm profile balanced
else a=$(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_available_governors); case "$a" in *schedutil*) g=schedutil;; *) g=powersave;; esac
for f in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do echo $g | $SUDO tee "$f" >/dev/null; done; fi`},
	// shortcut: GNOME-family only; KDE/COSMIC store this per device, add when someone needs it.
	{ID: "l-mouseflat", Need: "gnome|unity|budgie|pantheon", OS: "linux", Cat: "Performance", Name: "Turn off mouse acceleration", Desc: "Flat profile (GNOME-based desktops)",
		Apply: `case "$XDG_CURRENT_DESKTOP" in
*GNOME*|*Unity*|*Budgie*|*Pantheon*) gsettings set org.gnome.desktop.peripherals.mouse accel-profile flat;;
*) echo "not supported on $XDG_CURRENT_DESKTOP: set it in your desktop's mouse settings"; exit 1;; esac`,
		Revert: `gsettings set org.gnome.desktop.peripherals.mouse accel-profile default`},
	{ID: "l-gamemode", Need: "!rpm-ostree", OS: "linux", Cat: "Performance", Root: true, Name: "Feral GameMode", Desc: "Boosts CPU/GPU while a game runs",
		Apply: `$SUDO $PMI gamemode`, Revert: `$SUDO $PMR gamemode`},
	{ID: "l-swappiness", OS: "linux", Cat: "Performance", Root: true, Name: "Keep apps in RAM (swappiness 10)", Desc: "Less stutter from swapping",
		Apply:  `echo 'vm.swappiness=10' | $SUDO tee /etc/sysctl.d/99-jumpsipidy-swappiness.conf && $SUDO sysctl -w vm.swappiness=10`,
		Revert: `$SUDO rm -f /etc/sysctl.d/99-jumpsipidy-swappiness.conf && $SUDO sysctl -w vm.swappiness=60`},
	{ID: "l-maxmap", OS: "linux", Cat: "Performance", Root: true, Name: "Raise vm.max_map_count", Desc: "Steam Deck value, fixes crashes in some games",
		Apply:  `echo 'vm.max_map_count=2147483642' | $SUDO tee /etc/sysctl.d/99-jumpsipidy-maxmap.conf && $SUDO sysctl -w vm.max_map_count=2147483642`,
		Revert: `$SUDO rm -f /etc/sysctl.d/99-jumpsipidy-maxmap.conf && $SUDO sysctl --system >/dev/null`},
	{ID: "l-trim", OS: "linux", Cat: "Performance", Root: true, Name: "Weekly SSD TRIM", Desc: "Keeps SSDs fast",
		Apply: `$SUDO systemctl enable --now fstrim.timer`, Revert: `$SUDO systemctl disable --now fstrim.timer`},

	// ---------------- Linux: Privacy / cleanup
	{ID: "l-tracker", Need: "gnome", OS: "linux", Cat: "Privacy", Name: "Turn off GNOME file indexer", Desc: "Tracker/LocalSearch eats disk and CPU",
		Apply:  `for s in tracker-miner-fs-3 localsearch-3; do systemctl --user mask --now $s.service 2>/dev/null; done; true`,
		Revert: `for s in tracker-miner-fs-3 localsearch-3; do systemctl --user unmask $s.service 2>/dev/null; done; true`},
	{ID: "l-baloo", Need: "kde", OS: "linux", Cat: "Privacy", Name: "Turn off KDE file indexer", Desc: "Baloo eats disk and CPU",
		Apply: `(command -v balooctl6 >/dev/null && balooctl6 disable) || balooctl disable`, Revert: `(command -v balooctl6 >/dev/null && balooctl6 enable) || balooctl enable`},
	{ID: "l-apport", Need: "ubuntu", OS: "linux", Cat: "Privacy", Root: true, Name: "Turn off Ubuntu crash reporter", Desc: "Apport popups and uploads",
		Apply:  `$SUDO systemctl disable --now apport.service && $SUDO sed -i 's/^enabled=1/enabled=0/' /etc/default/apport`,
		Revert: `$SUDO sed -i 's/^enabled=0/enabled=1/' /etc/default/apport && $SUDO systemctl enable --now apport.service`},
	{ID: "l-ufw", Need: "!rpm-ostree", OS: "linux", Cat: "Privacy", Root: true, Name: "Firewall on (ufw)", Desc: "Blocks incoming connections",
		Apply: `command -v ufw >/dev/null || $SUDO $PMI ufw; $SUDO ufw --force enable`, Revert: `$SUDO ufw disable`},

	// ---------------- Linux: Comfort (GNOME)
	{ID: "l-dark", Need: "gnome|unity|budgie|pantheon", OS: "linux", Cat: "Comfort", Name: "Dark mode (GNOME)", Desc: "Apps prefer dark",
		Apply: `gsettings set org.gnome.desktop.interface color-scheme prefer-dark`, Revert: `gsettings set org.gnome.desktop.interface color-scheme default`},
	{ID: "l-minmax", Need: "gnome|unity|budgie|pantheon", OS: "linux", Cat: "Comfort", Name: "Minimize/maximize buttons (GNOME)", Desc: "Normal window buttons",
		Apply: `gsettings set org.gnome.desktop.wm.preferences button-layout 'appmenu:minimize,maximize,close'`, Revert: `gsettings reset org.gnome.desktop.wm.preferences button-layout`},
	{ID: "l-battery", Need: "gnome laptop", OS: "linux", Cat: "Comfort", Name: "Battery percentage (GNOME)", Desc: "Shows % in the top bar",
		Apply: `gsettings set org.gnome.desktop.interface show-battery-percentage true`, Revert: `gsettings set org.gnome.desktop.interface show-battery-percentage false`},

	// ---------------- Linux: System
	{ID: "l-flathub", OS: "linux", Cat: "System", Root: true, Name: "Enable Flathub", Desc: "The big Linux app store",
		Apply:  `command -v flatpak >/dev/null || $SUDO $PMI flatpak; flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo`,
		Revert: `flatpak remote-delete --user flathub`},

	// ---------------- Linux: Tools (one-shot)
	{ID: "l-update", Sub: "Maintenance", OS: "linux", Cat: "Tools", Root: true, Name: "Update everything", Desc: "System packages + Flatpaks",
		Apply: `$SUDO sh -c "$PMU" && if command -v flatpak >/dev/null; then flatpak update -y --noninteractive; fi`},
	{ID: "l-clean", Sub: "Disk cleanup", OS: "linux", Cat: "Tools", Root: true, Name: "Clean package caches", Desc: "Remove unused packages and caches",
		Apply: `$SUDO sh -c "$PMCLEAN" && if command -v flatpak >/dev/null; then flatpak uninstall --unused -y --noninteractive; fi`},
	{ID: "l-onboard", Sub: "Other", OS: "linux", Cat: "Tools", Name: "Open on-screen keyboard", Desc: "Onboard (install it from Apps first)", Apply: `setsid onboard >/dev/null 2>&1 &`},
}

type Preset struct {
	Name, Desc string
	Tweaks     []string
}

var presets = []Preset{
	{Name: "Gaming", Desc: "Max FPS, low latency, raw mouse",
		Tweaks: []string{"w-powerplan", "w-gamedvr", "w-mouseaccel", "w-hags", "w-netthrottle", "w-bgapps", "w-sticky", "w-mmcss", "w-powerthrottle",
			"l-cpuperf", "l-mouseflat", "l-gamemode", "l-swappiness", "l-maxmap", "l-inotify"}},
	{Name: "Clean install", Desc: "What everyone changes on a new PC",
		Tweaks: []string{"w-telemetry", "w-copilot", "w-recall", "w-bing", "w-ads", "w-activity", "w-ext", "w-hidden", "w-dark", "w-endtask", "w-thispc", "w-widgets", "w-startupdelay", "w-noautoreboot",
			"l-flathub", "l-tracker", "l-apport", "l-dark", "l-minmax", "l-trim"}},
	{Name: "Max privacy", Desc: "Telemetry, AI and ads all off",
		Tweaks: []string{"w-telemetry", "w-copilot", "w-recall", "w-bing", "w-ads", "w-activity", "w-debloat", "w-widgets", "w-tailored", "w-feedback", "w-location",
			"l-apport", "l-tracker", "l-ufw"}},
	{Name: "Low-end PC", Desc: "Fewer effects, less background work",
		Tweaks: []string{"w-visualfx", "w-transparency", "w-bgapps", "w-hibernate",
			"l-swappiness", "l-tracker", "l-baloo"}},
	{Name: "Dual-boot friendly", Desc: "Windows + Linux on one PC",
		Tweaks: []string{"w-faststartup", "w-utc", "w-hibernate"}},
}
