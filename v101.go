package main

// v1.0.1 additions: driver checks, disk cleanup, more tweaks and experimental options.

func psDelete(paths ...string) string {
	s := ""
	for _, p := range paths {
		s += `Remove-Item "` + p + `" -Recurse -Force -ErrorAction SilentlyContinue; `
	}
	return s
}

// freed wraps a cleanup so it prints how much space it gave back.
const winFreed = `$f0=(Get-PSDrive $env:SystemDrive[0]).Free; `
const winFreedEnd = `; $f1=(Get-PSDrive $env:SystemDrive[0]).Free; Write-Output ("freed {0:N2} GB" -f (($f1-$f0)/1GB))`
const lnxFreed = `f0=$(df -Pk / | awk 'NR==2{print $4}'); `
const lnxFreedEnd = `; f1=$(df -Pk / | awk 'NR==2{print $4}'); echo "freed $(( (f1-f0)/1024 )) MB"`

func winClean(script string) string { return winFreed + script + winFreedEnd }
func lnxClean(script string) string { return lnxFreed + "{ " + script + "; } || true" + lnxFreedEnd }

func lnxSvcOff(user bool, names ...string) (string, string) {
	off, on := "", ""
	for _, n := range names {
		if user {
			off += "systemctl --user disable --now " + n + " 2>/dev/null; "
			on += "systemctl --user enable --now " + n + " 2>/dev/null; "
		} else {
			off += "$SUDO systemctl disable --now " + n + " 2>/dev/null; "
			on += "$SUDO systemctl enable --now " + n + " 2>/dev/null; "
		}
	}
	return off + "true", on + "true"
}

var svcOff, svcOn = lnxSvcOff(false, "cups.service", "cups-browsed.service", "avahi-daemon.service", "avahi-daemon.socket", "ModemManager.service")
var btOff, btOn = lnxSvcOff(false, "bluetooth.service")

var v101Tweaks = []Tweak{
	// ─────────────── Drivers: check status
	{ID: "d-w-check", OS: "windows", Cat: "Drivers", Sub: "Check", Name: "Check if my drivers are up to date", Desc: "Lists GPU driver versions/dates and every pending driver update",
		Apply: `Get-CimInstance Win32_VideoController | ForEach-Object { $age=((Get-Date)-$_.DriverDate).Days; "{0}: driver {1} from {2:yyyy-MM-dd} ({3} days old){4}" -f $_.Name,$_.DriverVersion,$_.DriverDate,$age,$(if($age -gt 365){' -> probably outdated'}else{''}) }
Install-PackageProvider -Name NuGet -Force | Out-Null; Install-Module PSWindowsUpdate -Force -Repository PSGallery; Import-Module PSWindowsUpdate
$u = Get-WindowsUpdate -MicrosoftUpdate -Category Drivers
if($u){ $u | ForEach-Object { "update available: " + $_.Title }; "-> run 'All driver updates from Windows Update' to install them" } else { 'Windows Update has no newer drivers for this PC' }`},
	{ID: "d-l-check", OS: "linux", Cat: "Drivers", Sub: "Check", Name: "Check if my drivers are up to date", Desc: "GPU driver in use, NVIDIA/Mesa version, firmware and driver updates",
		Apply: `for c in /sys/class/drm/card[0-9]; do [ -e $c/device/driver ] && echo "$(basename $c): kernel driver $(basename $(readlink $c/device/driver))"; done
[ -r /proc/driver/nvidia/version ] && head -1 /proc/driver/nvidia/version
grep -qs nouveau /proc/modules && echo '-> NVIDIA card is on the open nouveau driver: install the NVIDIA driver for gaming'
command -v glxinfo >/dev/null && glxinfo -B 2>/dev/null | grep -E 'OpenGL version|Device'
command -v ubuntu-drivers >/dev/null && ubuntu-drivers devices 2>/dev/null | grep -E 'driver|vendor'
case "$PM" in apt) apt list --upgradable 2>/dev/null | grep -Ei 'nvidia|mesa|firmware|microcode' ;; dnf) dnf -q check-update 2>/dev/null | grep -Ei 'nvidia|mesa|firmware|microcode' ;; esac
command -v fwupdmgr >/dev/null && fwupdmgr get-updates 2>/dev/null | head -20
echo 'check done'`},

	// ─────────────── Tools → Disk cleanup (Windows)
	{ID: "c-w-wucache", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Windows Update download cache", Desc: "Old update files (often several GB)",
		Apply: winClean(`Stop-Service wuauserv,bits -Force -ErrorAction SilentlyContinue; ` + psDelete(`$env:SystemRoot\SoftwareDistribution\Download\*`) + `Start-Service wuauserv,bits -ErrorAction SilentlyContinue`)},
	{ID: "c-w-recycle", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Empty Recycle Bin", Desc: "All drives", Apply: winClean(`Clear-RecycleBin -Force -ErrorAction SilentlyContinue`)},
	{ID: "c-w-do", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Delivery Optimization cache", Desc: "Update pieces shared with other PCs", Apply: winClean(`Delete-DeliveryOptimizationCache -Force -ErrorAction SilentlyContinue`)},
	{ID: "c-w-dumps", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Crash dumps and error reports", Desc: "Minidumps, MEMORY.DMP, Windows Error Reporting",
		Apply: winClean(psDelete(`$env:SystemRoot\Minidump\*`, `$env:SystemRoot\MEMORY.DMP`, `$env:LOCALAPPDATA\CrashDumps\*`, `$env:ProgramData\Microsoft\Windows\WER\*`, `$env:LOCALAPPDATA\Microsoft\Windows\WER\*`))},
	{ID: "c-w-shaders", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "GPU shader caches", Desc: "NVIDIA/AMD/DirectX caches; games rebuild them (first launch stutters)",
		Apply: winClean(psDelete(`$env:LOCALAPPDATA\NVIDIA\DXCache\*`, `$env:LOCALAPPDATA\NVIDIA\GLCache\*`, `$env:LOCALAPPDATA\AMD\DxCache\*`, `$env:LOCALAPPDATA\AMD\DxcCache\*`, `$env:LOCALAPPDATA\D3DSCache\*`))},
	{ID: "c-w-thumbs", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Thumbnail and icon cache", Desc: "Fixes wrong icons too (Explorer restarts)",
		Apply: winClean(`Stop-Process -Name explorer -Force; Start-Sleep 1; ` + psDelete(`$env:LOCALAPPDATA\Microsoft\Windows\Explorer\thumbcache_*.db`, `$env:LOCALAPPDATA\Microsoft\Windows\Explorer\iconcache_*.db`) + `Start-Process explorer`)},
	{ID: "c-w-browsers", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Browser caches", Desc: "Chrome, Edge, Brave, Firefox cache (not passwords or history). Close browsers first",
		Apply: winClean(psDelete(`$env:LOCALAPPDATA\Google\Chrome\User Data\*\Cache\*`, `$env:LOCALAPPDATA\Microsoft\Edge\User Data\*\Cache\*`, `$env:LOCALAPPDATA\BraveSoftware\Brave-Browser\User Data\*\Cache\*`, `$env:LOCALAPPDATA\Mozilla\Firefox\Profiles\*\cache2\*`))},
	{ID: "c-w-devcaches", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Developer caches", Desc: "npm, pip, NuGet, Go, Gradle caches",
		Apply: winClean(psDelete(`$env:LOCALAPPDATA\npm-cache\*`, `$env:APPDATA\npm-cache\*`, `$env:LOCALAPPDATA\pip\Cache\*`, `$env:USERPROFILE\.nuget\packages\*`, `$env:LOCALAPPDATA\go-build\*`, `$env:USERPROFILE\.gradle\caches\*`))},
	{ID: "c-w-component", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Shrink WinSxS (reset base)", Desc: "Frees GBs; installed updates can't be uninstalled anymore",
		Apply: `DISM /Online /Cleanup-Image /StartComponentCleanup /ResetBase`},
	{ID: "c-w-old", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Delete Windows.old", Desc: "Previous Windows install (10-30 GB). You can't roll back after",
		Apply: winClean(`if(Test-Path "$env:SystemDrive\Windows.old"){ takeown /F "$env:SystemDrive\Windows.old" /R /A /D Y | Out-Null; icacls "$env:SystemDrive\Windows.old" /grant Administrators:F /T /C /Q | Out-Null; Remove-Item "$env:SystemDrive\Windows.old" -Recurse -Force } else { 'no Windows.old found' }`)},
	{ID: "c-w-reserved", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Turn off reserved storage", Desc: "Gives back ~7 GB Windows keeps for updates",
		Apply: `DISM /Online /Set-ReservedStorageState /State:Disabled`},
	{ID: "c-w-shadows", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Delete all restore points", Desc: "Frees shadow-copy space; you lose every restore point",
		Apply: winClean(`vssadmin delete shadows /all /quiet`)},
	{ID: "c-w-compact", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ CompactOS", Desc: "Compresses Windows files (~2-4 GB), slightly more CPU",
		Apply: `compact /CompactOS:always`},
	{ID: "c-w-logs", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Clear all event logs", Desc: "Empties Event Viewer (no history for troubleshooting)",
		Apply: `wevtutil el | ForEach-Object { wevtutil cl "$_" 2>$null }; 'event logs cleared'`},
	{ID: "c-w-big", OS: "windows", Cat: "Tools", Sub: "Disk cleanup", Name: "Show the 20 biggest folders", Desc: "Find what eats your disk (read-only)",
		Apply: `Get-ChildItem "$env:SystemDrive\" -Directory -Force -ErrorAction SilentlyContinue | ForEach-Object { [pscustomobject]@{GB=[math]::Round((Get-ChildItem $_.FullName -Recurse -Force -File -ErrorAction SilentlyContinue | Measure-Object Length -Sum).Sum/1GB,2); Path=$_.FullName} } | Sort-Object GB -Descending | Select-Object -First 20 | ForEach-Object { "{0,8} GB  {1}" -f $_.GB,$_.Path }`},

	// ─────────────── Tools → Disk cleanup (Linux)
	{ID: "c-l-journal", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Root: true, Name: "Shrink system logs", Desc: "Keep only 100 MB of journal logs", Apply: lnxClean(`$SUDO journalctl --vacuum-size=100M`)},
	{ID: "c-l-kernels", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Root: true, Name: "Remove old kernels", Desc: "Keeps the running one and the newest",
		Apply: lnxClean(`case "$PM" in apt) $SUDO apt-get -y autoremove --purge;; dnf) o=$(dnf repoquery --installonly --latest-limit=-2 -q); [ -n "$o" ] && $SUDO dnf remove -y $o;; zypper) $SUDO zypper --non-interactive purge-kernels;; *) echo 'nothing to do on this distro';; esac`)},
	{ID: "c-l-thumbs", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Name: "Thumbnail cache + trash", Desc: "~/.cache/thumbnails and the trash can",
		Apply: lnxClean(`rm -rf ~/.cache/thumbnails/* ~/.local/share/Trash/files/* ~/.local/share/Trash/info/*`)},
	{ID: "c-l-shaders", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Name: "GPU shader caches", Desc: "Mesa/NVIDIA caches (games rebuild them, first launch stutters)",
		Apply: lnxClean(`rm -rf ~/.cache/mesa_shader_cache ~/.cache/mesa_shader_cache_db ~/.cache/nvidia/GLCache ~/.nv/GLCache`)},
	{ID: "c-l-coredumps", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Root: true, Name: "Crash dumps", Desc: "systemd coredumps", Apply: lnxClean(`$SUDO rm -rf /var/lib/systemd/coredump/*`)},
	{ID: "c-l-devcaches", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Name: "Developer caches", Desc: "npm, pip, Go, cargo registry, yarn",
		Apply: lnxClean(`rm -rf ~/.npm/_cacache ~/.cache/pip ~/.cache/go-build ~/.cargo/registry/cache ~/.cache/yarn`)},
	{ID: "c-l-orphans", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Root: true, Name: "Remove orphaned packages", Desc: "Dependencies nothing needs anymore",
		Apply: lnxClean(`case "$PM" in apt) $SUDO apt-get -y autoremove --purge;; dnf) $SUDO dnf -y autoremove;; pacman) o=$(pacman -Qtdq); [ -n "$o" ] && $SUDO pacman -Rns --noconfirm $o;; zypper) $SUDO zypper --non-interactive rm -u $(zypper -q pa --orphaned | awk -F'|' 'NR>2{print $3}');; esac`)},
	{ID: "c-l-snaps", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Need: "ubuntu !pop", Root: true, Name: "Old snap revisions", Desc: "Snap keeps 2-3 old copies of every app",
		Apply: lnxClean(`snap list --all | awk '/disabled/{print $1, $3}' | while read n r; do $SUDO snap remove "$n" --revision="$r"; done`)},
	{ID: "c-l-docker", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Docker prune everything", Desc: "Deletes stopped containers, unused images, volumes",
		Apply: lnxClean(`docker system prune -af --volumes`)},
	{ID: "c-l-cache", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Risk: true, Name: "⚠ Wipe all of ~/.cache", Desc: "Every app's cache; apps may log out or rebuild data",
		Apply: lnxClean(`rm -rf ~/.cache/*`)},
	{ID: "c-l-pkgall", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Root: true, Risk: true, Name: "⚠ Delete every cached package", Desc: "Can't downgrade from cache afterwards",
		Apply: lnxClean(`case "$PM" in apt) $SUDO apt-get clean;; pacman) $SUDO pacman -Scc --noconfirm;; dnf) $SUDO dnf clean all;; zypper) $SUDO zypper clean --all;; esac`)},
	{ID: "c-l-big", OS: "linux", Cat: "Tools", Sub: "Disk cleanup", Name: "Show the 20 biggest folders", Desc: "Find what eats your disk (read-only)",
		Apply: `$SUDO du -xh --max-depth=3 / 2>/dev/null | sort -rh | head -20`, Root: true},

	// ─────────────── More normal tweaks
	{ID: "w-printscreen", OS: "windows", Cat: "Comfort", Name: "Print Screen opens Snipping Tool", Desc: "Select an area to screenshot",
		Apply: `S 'HKCU:\Control Panel\Keyboard' PrintScreenKeyForSnippingEnabled 1`, Revert: `S 'HKCU:\Control Panel\Keyboard' PrintScreenKeyForSnippingEnabled 0`},
	{ID: "w-autoplay", OS: "windows", Cat: "Comfort", Name: "Turn off AutoPlay", Desc: "No popup when you plug in a USB",
		Apply: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\AutoplayHandlers' DisableAutoplay 1`, Revert: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\AutoplayHandlers' DisableAutoplay 0`},
	{ID: "w-recent", OS: "windows", Cat: "Privacy", Name: "Hide recent files in Explorer", Desc: "Home/Quick access stops listing what you opened",
		Apply: `$k='HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer'; S $k ShowRecent 0; S $k ShowFrequent 0`, Revert: `$k='HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer'; S $k ShowRecent 1; S $k ShowFrequent 1`},
	{ID: "w-storeauto", OS: "windows", Cat: "System", Name: "No automatic Store app updates", Desc: "Store apps update only when you say",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\WindowsStore' AutoDownload 2`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\WindowsStore' AutoDownload`},
	{ID: "w-bitlocker", OS: "windows", Cat: "System", Name: "Stop automatic BitLocker encryption", Desc: "Fresh installs won't silently encrypt the disk",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\BitLocker' PreventDeviceEncryption 1`, Revert: `D 'HKLM:\SYSTEM\CurrentControlSet\Control\BitLocker' PreventDeviceEncryption`},
	{ID: "l-earlyoom", OS: "linux", Cat: "Performance", Need: "!rpm-ostree", Root: true, Name: "earlyoom: no more full-RAM freezes", Desc: "Kills the biggest app before the PC locks up",
		Apply: `$SUDO $PMI earlyoom && $SUDO systemctl enable --now earlyoom`, Revert: `$SUDO systemctl disable --now earlyoom`},
	{ID: "l-sysrq", OS: "linux", Cat: "System", Root: true, Name: "Enable Magic SysRq keys", Desc: "Alt+SysRq+REISUB safely reboots a frozen PC",
		Apply:  `echo 'kernel.sysrq=1' | $SUDO tee /etc/sysctl.d/99-jumpsipidy-sysrq.conf && $SUDO sysctl -w kernel.sysrq=1`,
		Revert: `$SUDO rm -f /etc/sysctl.d/99-jumpsipidy-sysrq.conf && $SUDO sysctl --system >/dev/null`},

	// ─────────────── Experimental: Windows (squeeze more out of it)
	{ID: "x-w-uac", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "UAC: never ask (admins)", Desc: "No \"allow changes?\" popups; malware gets admin silently",
		Apply: `S 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System' ConsentPromptBehaviorAdmin 0`, Revert: `S 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System' ConsentPromptBehaviorAdmin 5`},
	{ID: "x-w-tasks", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Turn off telemetry scheduled tasks", Desc: "Compatibility Appraiser, CEIP, data uploads",
		Apply:  `'\Microsoft\Windows\Application Experience\Microsoft Compatibility Appraiser','\Microsoft\Windows\Application Experience\ProgramDataUpdater','\Microsoft\Windows\Customer Experience Improvement Program\Consolidator','\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip','\Microsoft\Windows\Feedback\Siuf\DmClient' | ForEach-Object { $n=Split-Path $_ -Leaf; $p=(Split-Path $_)+'\'; Disable-ScheduledTask -TaskPath $p -TaskName $n -ErrorAction SilentlyContinue | Out-Null; "off: $n" }`,
		Revert: `'\Microsoft\Windows\Application Experience\Microsoft Compatibility Appraiser','\Microsoft\Windows\Application Experience\ProgramDataUpdater','\Microsoft\Windows\Customer Experience Improvement Program\Consolidator','\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip','\Microsoft\Windows\Feedback\Siuf\DmClient' | ForEach-Object { $n=Split-Path $_ -Leaf; $p=(Split-Path $_)+'\'; Enable-ScheduledTask -TaskPath $p -TaskName $n -ErrorAction SilentlyContinue | Out-Null }`},
	{ID: "x-w-ndu", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Turn off NDU network monitor", Desc: "Known for slow memory leaks; Task Manager loses per-app network usage",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Services\Ndu' Start 4`, Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Services\Ndu' Start 2`},
	{ID: "x-w-timer", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "win11", Reboot: true, Name: "Global timer resolution", Desc: "Old-style 1 ms timers for every app: smoother input, more power use",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel' GlobalTimerResolutionRequests 1`, Revert: `D 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel' GlobalTimerResolutionRequests`},
	// shortcut: revert sets 10% (the usual Balanced default) instead of restoring the exact old value.
	{ID: "x-w-parking", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off CPU core parking", Desc: "All cores stay awake: fewer stutters, more heat",
		Apply: `powercfg -setacvalueindex scheme_current sub_processor CPMINCORES 100; powercfg -setactive scheme_current`, Revert: `powercfg -setacvalueindex scheme_current sub_processor CPMINCORES 10; powercfg -setactive scheme_current`},
	{ID: "x-w-nagle", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Turn off Nagle's algorithm", Desc: "Lower ping in some older online games",
		Apply:  `Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces' | ForEach-Object { S $_.PSPath TcpAckFrequency 1; S $_.PSPath TCPNoDelay 1 }`,
		Revert: `Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces' | ForEach-Object { D $_.PSPath TcpAckFrequency; D $_.PSPath TCPNoDelay }`},
	{ID: "x-w-ipv6", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Turn off IPv6", Desc: "Fixes some slow-DNS setups; can break Xbox Live / some VPNs",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters' DisabledComponents 255`, Revert: `D 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters' DisabledComponents`},
	{ID: "x-w-spooler", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Turn off printing (Print Spooler)", Desc: "Saves RAM, closes a common attack path. Printers stop working",
		Apply: winSvc("Spooler", "", true), Revert: winSvc("Spooler", "Automatic", false)},
	{ID: "x-w-xboxsvc", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Turn off Xbox services", Desc: "Xbox Live auth, saves, networking. Game Pass games break",
		Apply:  winSvc("XblAuthManager", "", true) + "; " + winSvc("XblGameSave", "", true) + "; " + winSvc("XboxNetApiSvc", "", true) + "; " + winSvc("XboxGipSvc", "", true),
		Revert: winSvc("XblAuthManager", "Manual", false) + "; " + winSvc("XblGameSave", "Manual", false) + "; " + winSvc("XboxNetApiSvc", "Manual", false) + "; " + winSvc("XboxGipSvc", "Manual", false)},
	{ID: "x-w-defer", OS: "windows", Cat: "Experimental", Sub: "Updates", Name: "Delay big Windows upgrades 1 year", Desc: "Security updates still install",
		Apply:  `$k='HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; S $k DeferFeatureUpdates 1; S $k DeferFeatureUpdatesPeriodInDays 365`,
		Revert: `$k='HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; D $k DeferFeatureUpdates; D $k DeferFeatureUpdatesPeriodInDays`},
	{ID: "x-w-wuoff", OS: "windows", Cat: "Experimental", Sub: "Updates", Name: "Turn off automatic updates", Desc: "Windows only updates when you click. You must update yourself!",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' NoAutoUpdate 1`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' NoAutoUpdate`},
	{ID: "x-w-lock", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Skip the lock screen", Desc: "Straight to the password box",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Personalization' NoLockScreen 1`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Personalization' NoLockScreen`},
	{ID: "x-w-smartscreen", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off SmartScreen", Desc: "No \"Windows protected your PC\" on downloads. Less safe",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System' EnableSmartScreen 0`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System' EnableSmartScreen`},
	{ID: "x-w-clicktodo", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Need: "win11", Name: "Turn off Click to Do (AI)", Desc: "Copilot+ screen-reading actions",
		Apply: `S 'HKCU:\Software\Policies\Microsoft\Windows\WindowsAI' DisableClickToDo 1`, Revert: `D 'HKCU:\Software\Policies\Microsoft\Windows\WindowsAI' DisableClickToDo`},
	{ID: "x-w-hibernateoff-fs", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off background game recording services", Desc: "Removes GameDVR broadcast user service (Game Bar recording stops)",
		Apply: winSvc("BcastDVRUserService", "", true), Revert: winSvc("BcastDVRUserService", "Manual", false)},

	// ─────────────── Experimental: Linux
	{ID: "x-l-preempt", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: preempt=full", Desc: "Lower input/audio latency on dynamic-preempt kernels",
		Apply: `karg add preempt=full`, Revert: `karg del preempt=full`},
	{ID: "x-l-cstate", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: no deep CPU sleep", Desc: "processor.max_cstate=1: lower latency, much more heat/power",
		Apply: `karg add processor.max_cstate=1`, Revert: `karg del processor.max_cstate=1`},
	{ID: "x-l-aspm", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: pcie_aspm=off", Desc: "No PCIe power saving: fixes some GPU/NVMe hiccups, more power",
		Apply: `karg add pcie_aspm=off`, Revert: `karg del pcie_aspm=off`},
	{ID: "x-l-thp", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: transparent hugepages always", Desc: "Can help big games/emulators, can hurt others",
		Apply: `karg add transparent_hugepage=always`, Revert: `karg del transparent_hugepage=always`},
	{ID: "x-l-amdoc", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "amd", Root: true, Reboot: true, Name: "Unlock AMD GPU overclocking", Desc: "amdgpu.ppfeaturemask=0xffffffff (use with LACT/CoreCtrl)",
		Apply: `karg add amdgpu.ppfeaturemask=0xffffffff`, Revert: `karg del amdgpu.ppfeaturemask=0xffffffff`},
	{ID: "x-l-nvdrm", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "nvidia", Root: true, Reboot: true, Name: "NVIDIA: DRM modeset + fbdev", Desc: "Fixes Wayland flicker/black screens on the NVIDIA driver",
		Apply: `karg add nvidia-drm.modeset=1 && karg add nvidia-drm.fbdev=1`, Revert: `karg del nvidia-drm.modeset=1; karg del nvidia-drm.fbdev=1`},
	{ID: "x-l-zram", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "!rpm-ostree", Root: true, Reboot: true, Name: "Big zram (RAM-sized, zstd)", Desc: "Compressed swap in RAM: fits much more in memory",
		Apply:  `$SUDO $PMI systemd-zram-generator 2>/dev/null || $SUDO $PMI zram-generator 2>/dev/null; printf '[zram0]\nzram-size = ram\ncompression-algorithm = zstd\n' | $SUDO tee /etc/systemd/zram-generator.conf`,
		Revert: `$SUDO rm -f /etc/systemd/zram-generator.conf`},
	{ID: "x-l-swapoff", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Name: "Turn off disk swap", Desc: "No swapping to disk; if RAM fills up apps get killed",
		Apply: `$SUDO swapoff -a; $SUDO sed -i '/^[^#].*\sswap\s/s/^/#jumpsipidy#/' /etc/fstab`, Revert: `$SUDO sed -i 's/^#jumpsipidy#//' /etc/fstab; $SUDO swapon -a`},
	{ID: "x-l-journalram", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Name: "Logs in RAM only", Desc: "Less disk writes; logs vanish on reboot",
		Apply:  `$SUDO mkdir -p /etc/systemd/journald.conf.d && printf '[Journal]\nStorage=volatile\nRuntimeMaxUse=64M\n' | $SUDO tee /etc/systemd/journald.conf.d/jumpsipidy.conf && $SUDO systemctl restart systemd-journald`,
		Revert: `$SUDO rm -f /etc/systemd/journald.conf.d/jumpsipidy.conf && $SUDO systemctl restart systemd-journald`},
	{ID: "x-l-services", OS: "linux", Cat: "Experimental", Sub: "Remove AI & bloat", Root: true, Name: "Turn off printing, network discovery, modem", Desc: "cups, avahi, ModemManager: less RAM and boot time. Printers stop",
		Apply: svcOff, Revert: svcOn},
	{ID: "x-l-bt", OS: "linux", Cat: "Experimental", Sub: "Remove AI & bloat", Root: true, Name: "Turn off Bluetooth", Desc: "Saves power; BT headphones/controllers stop", Apply: btOff, Revert: btOn},
	{ID: "x-l-gnomesw", OS: "linux", Cat: "Experimental", Sub: "Remove AI & bloat", Need: "gnome", Name: "Stop GNOME Software in background", Desc: "It uses 200+ MB RAM checking updates all day",
		Apply:  `mkdir -p ~/.config/autostart && printf '[Desktop Entry]\nType=Application\nName=GNOME Software\nHidden=true\n' > ~/.config/autostart/org.gnome.Software.desktop; pkill -f 'gnome-software --gapplication-service'; true`,
		Revert: `rm -f ~/.config/autostart/org.gnome.Software.desktop`},
	{ID: "x-l-akonadi", OS: "linux", Cat: "Experimental", Sub: "Remove AI & bloat", Need: "kde", Name: "Stop KDE Akonadi (PIM)", Desc: "Mail/calendar backend most people never use. KMail/Kontact stop",
		Apply: `akonadictl stop 2>/dev/null; mkdir -p ~/.config/akonadi && printf '[%%General]\nStartServer=false\n' > ~/.config/akonadi/akonadiserverrc`, Revert: `rm -f ~/.config/akonadi/akonadiserverrc`},
}
