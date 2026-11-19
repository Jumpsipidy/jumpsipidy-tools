package main

import "fmt"

// v1 additions: more tweaks, Drivers tab, Experimental tab, Linux helpers.

// linuxPrelude is prepended to every Linux script.
const linuxPrelude = `rpmfusion() { rpm -q rpmfusion-free-release >/dev/null 2>&1 || $SUDO dnf install -y "https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-$(rpm -E %fedora).noarch.rpm" "https://mirrors.rpmfusion.org/nonfree/fedora/rpmfusion-nonfree-release-$(rpm -E %fedora).noarch.rpm"; }
multilib() { grep -q '^\[multilib\]' /etc/pacman.conf || { $SUDO sed -i '/^#\[multilib\]/,/^#Include/ s/^#//' /etc/pacman.conf && $SUDO pacman -Sy; }; }
regen_grub() { if command -v update-grub >/dev/null; then $SUDO update-grub; elif command -v update-bootloader >/dev/null; then $SUDO update-bootloader --refresh; elif [ -d /boot/grub2 ]; then $SUDO grub2-mkconfig -o /boot/grub2/grub.cfg; else $SUDO grub-mkconfig -o /boot/grub/grub.cfg; fi; }
# karg add|del ARG: kernel command line on whatever bootloader this distro uses
karg() {
  if [ -e /run/ostree-booted ]; then if [ "$1" = add ]; then $SUDO rpm-ostree kargs --append-if-missing="$2"; else $SUDO rpm-ostree kargs --delete-if-present="$2"; fi
  elif command -v kernelstub >/dev/null; then if [ "$1" = add ]; then $SUDO kernelstub -a "$2"; else $SUDO kernelstub -d "$2"; fi
  elif command -v grubby >/dev/null; then if [ "$1" = add ]; then $SUDO grubby --update-kernel=ALL --args="$2"; else $SUDO grubby --update-kernel=ALL --remove-args="$2"; fi
  elif [ -f /etc/default/grub ]; then
    if [ "$1" = add ]; then grep -q "^GRUB_CMDLINE_LINUX_DEFAULT=.*$2" /etc/default/grub || $SUDO sed -i "s|^GRUB_CMDLINE_LINUX_DEFAULT=\"\(.*\)\"|GRUB_CMDLINE_LINUX_DEFAULT=\"\1 $2\"|" /etc/default/grub
    else $SUDO sed -i "/^GRUB_CMDLINE_LINUX_DEFAULT=/s| *$2||" /etc/default/grub; fi
    regen_grub
  else echo "unknown bootloader: add '$2' to your kernel command line by hand"; return 1; fi
}
`

func wingetCmd(id string, upgrade bool) string {
	cmd := "install"
	if upgrade {
		cmd = "upgrade"
	}
	// -1978335189 = already up to date, -1978334879 = already installed
	return fmt.Sprintf(`winget %s --id %s -e --silent --disable-interactivity --accept-source-agreements --accept-package-agreements; $c=$LASTEXITCODE; if($c -eq -1978335189 -or $c -eq -1978334879){ 'already up to date'; exit 0 }; exit $c`, cmd, id)
}

func wingetAll(ids ...string) string {
	s := ""
	for _, id := range ids {
		s += fmt.Sprintf("winget install --id %s -e --silent --disable-interactivity --accept-source-agreements --accept-package-agreements; ", id)
	}
	return s + "exit 0"
}

func removeAppx(names string) string {
	return names + ` | ForEach-Object { $p = Get-AppxPackage -Name $_ -AllUsers -ErrorAction SilentlyContinue; if($p){ $p | Remove-AppxPackage -AllUsers -ErrorAction SilentlyContinue; Write-Output "removed $_" } else { Write-Output "not installed: $_" } }`
}

func winSvc(name, start string, disable bool) string {
	if disable {
		return fmt.Sprintf(`Stop-Service %s -Force -ErrorAction SilentlyContinue; Set-Service %s -StartupType Disabled`, name, name)
	}
	return fmt.Sprintf(`Set-Service %s -StartupType %s; Start-Service %s -ErrorAction SilentlyContinue`, name, start, name)
}

var moreTweaks = []Tweak{
	// ─────────────── Windows: more safe tweaks
	{ID: "w-powerthrottle", OS: "windows", Cat: "Performance", Name: "Turn off power throttling", Desc: "Background apps keep full CPU speed",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\PowerThrottling' PowerThrottlingOff 1`, Revert: `D 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\PowerThrottling' PowerThrottlingOff`},
	{ID: "w-mmcss", OS: "windows", Cat: "Performance", Name: "Games get high CPU/GPU priority", Desc: "Multimedia scheduler favors games",
		Apply:  `$k='HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games'; S $k 'GPU Priority' 8; S $k Priority 6; S $k 'Scheduling Category' 'High' String; S $k 'SFIO Priority' 'High' String`,
		Revert: `$k='HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games'; S $k 'GPU Priority' 8; S $k Priority 2; S $k 'Scheduling Category' 'Medium' String; S $k 'SFIO Priority' 'Normal' String`},
	{ID: "w-startupdelay", OS: "windows", Cat: "Performance", Name: "No startup app delay", Desc: "Startup apps launch right away after login",
		Apply: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Serialize' StartupDelayInMSec 0`, Revert: `D 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Serialize' StartupDelayInMSec`},
	{ID: "w-menudelay", OS: "windows", Cat: "Performance", Name: "Instant menus", Desc: "Menus open with no 400 ms delay",
		Apply: `S 'HKCU:\Control Panel\Desktop' MenuShowDelay '0' String`, Revert: `S 'HKCU:\Control Panel\Desktop' MenuShowDelay '400' String`},
	{ID: "w-widgets", OS: "windows", Cat: "Privacy", Name: "Turn off Widgets / news feed", Desc: "No news and weather panel",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh' AllowNewsAndInterests 0`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh' AllowNewsAndInterests`},
	{ID: "w-location", OS: "windows", Cat: "Privacy", Name: "Turn off location access", Desc: "Apps can't read your location",
		Apply:  `S 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location' Value 'Deny' String`,
		Revert: `S 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\location' Value 'Allow' String`},
	{ID: "w-tailored", OS: "windows", Cat: "Privacy", Name: "No \"tailored experiences\"", Desc: "Microsoft stops using diagnostics for tips and ads",
		Apply: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Privacy' TailoredExperiencesWithDiagnosticDataEnabled 0`, Revert: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Privacy' TailoredExperiencesWithDiagnosticDataEnabled 1`},
	{ID: "w-feedback", OS: "windows", Cat: "Privacy", Name: "No feedback popups", Desc: "Windows stops asking for feedback",
		Apply: `S 'HKCU:\Software\Microsoft\Siuf\Rules' NumberOfSIUFInPeriod 0`, Revert: `D 'HKCU:\Software\Microsoft\Siuf\Rules' NumberOfSIUFInPeriod`},
	{ID: "w-taskview", OS: "windows", Cat: "Comfort", Name: "Hide Task View button", Desc: "Cleaner taskbar",
		Apply: `S $adv ShowTaskViewButton 0`, Revert: `S $adv ShowTaskViewButton 1`},
	{ID: "w-searchicon", OS: "windows", Cat: "Comfort", Name: "Search as an icon", Desc: "Small search icon instead of the big box",
		Apply: `S 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search' SearchboxTaskbarMode 1`, Revert: `D 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search' SearchboxTaskbarMode`},
	{ID: "w-seconds", OS: "windows", Cat: "Comfort", Name: "Seconds in the taskbar clock", Desc: "12:34:56", Need: "win11",
		Apply: `S $adv ShowSecondsInSystemClock 1; RestartExplorer`, Revert: `S $adv ShowSecondsInSystemClock 0; RestartExplorer`},
	{ID: "w-wudrivers", OS: "windows", Cat: "System", Name: "Windows Update won't replace drivers", Desc: "Keeps the GPU driver you installed",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate' ExcludeWUDriversInQualityUpdate 1`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate' ExcludeWUDriversInQualityUpdate`},
	{ID: "w-noautoreboot", OS: "windows", Cat: "System", Name: "No surprise update reboots", Desc: "Won't restart while you're logged in",
		Apply: `S 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' NoAutoRebootWithLoggedOnUsers 1`, Revert: `D 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' NoAutoRebootWithLoggedOnUsers`},

	// ─────────────── Linux: more safe tweaks
	{ID: "l-waitonline", OS: "linux", Cat: "Performance", Root: true, Name: "Faster boot (skip wait-online)", Desc: "Boot doesn't wait for the network",
		Apply: `$SUDO systemctl disable NetworkManager-wait-online.service`, Revert: `$SUDO systemctl enable NetworkManager-wait-online.service`},
	{ID: "l-inotify", OS: "linux", Cat: "Performance", Root: true, Name: "More file watchers", Desc: "Fixes \"too many open files\" in IDEs and Steam",
		Apply:  `printf 'fs.inotify.max_user_watches=524288\nfs.file-max=2097152\n' | $SUDO tee /etc/sysctl.d/99-jumpsipidy-inotify.conf && $SUDO sysctl --system >/dev/null`,
		Revert: `$SUDO rm -f /etc/sysctl.d/99-jumpsipidy-inotify.conf && $SUDO sysctl --system >/dev/null`},
	{ID: "l-pacman-parallel", OS: "linux", Cat: "System", Need: "pacman", Root: true, Name: "Parallel pacman downloads", Desc: "Downloads 10 packages at once, with color",
		Apply:  `$SUDO sed -i 's/^#\?ParallelDownloads.*/ParallelDownloads = 10/; s/^#Color/Color/' /etc/pacman.conf`,
		Revert: `$SUDO sed -i 's/^ParallelDownloads.*/ParallelDownloads = 5/' /etc/pacman.conf`},
	{ID: "l-dnf-fast", OS: "linux", Cat: "System", Need: "dnf", Root: true, Name: "Faster dnf", Desc: "10 parallel downloads",
		Apply:  `grep -q '^max_parallel_downloads' /etc/dnf/dnf.conf || echo 'max_parallel_downloads=10' | $SUDO tee -a /etc/dnf/dnf.conf`,
		Revert: `$SUDO sed -i '/^max_parallel_downloads=10/d' /etc/dnf/dnf.conf`},
	{ID: "l-hidden", OS: "linux", Cat: "Comfort", Need: "gnome", Name: "Show hidden files (GNOME)", Desc: "Files app shows dotfiles",
		Apply: `gsettings set org.gnome.nautilus.preferences show-hidden-files true 2>/dev/null || gsettings set org.gtk.gtk4.Settings.FileChooser show-hidden true`, Revert: `gsettings set org.gtk.gtk4.Settings.FileChooser show-hidden false; gsettings reset org.gnome.nautilus.preferences show-hidden-files 2>/dev/null; true`},
	{ID: "l-kde-dark", OS: "linux", Cat: "Comfort", Need: "kde", Name: "Breeze Dark (KDE)", Desc: "Dark theme",
		Apply: `plasma-apply-lookandfeel -a org.kde.breezedark.desktop`, Revert: `plasma-apply-lookandfeel -a org.kde.breeze.desktop`},
	{ID: "l-snapless", OS: "linux", Cat: "System", Need: "ubuntu !pop", Root: true, Name: "No Ubuntu Pro ads in apt", Desc: "Hides \"Ubuntu Pro\" messages",
		Apply: `$SUDO pro config set apt_news=false`, Revert: `$SUDO pro config set apt_news=true`},

	// ─────────────── Tools
	{ID: "w-winget", Sub: "Repair", OS: "windows", Cat: "Tools", Name: "Install / repair winget", Desc: "Microsoft's official repair (WinGet.Client module)",
		Apply: `Install-PackageProvider -Name NuGet -Force | Out-Null; Install-Module Microsoft.WinGet.Client -Force -Repository PSGallery; Repair-WinGetPackageManager -AllUsers -Latest -Force; Write-Output 'winget repaired'`},
	{ID: "w-wingetreset", Sub: "Repair", OS: "windows", Cat: "Tools", Name: "Reset winget sources", Desc: "Fixes most \"winget failed\" errors",
		Apply: `winget source reset --force; winget source update`},
	{ID: "w-wsl", Sub: "Other", OS: "windows", Cat: "Tools", Name: "Enable WSL", Desc: "Run Linux inside Windows (reboot after)", Apply: `wsl --install --no-distribution`},
	{ID: "w-report", Sub: "Other", OS: "windows", Cat: "Tools", Name: "Save a system report", Desc: "Specs + installed apps to your Desktop",
		Apply: `$f="$([Environment]::GetFolderPath('Desktop'))\jumpsipidy-report.txt"; Get-ComputerInfo | Out-File $f; winget list --accept-source-agreements | Out-File $f -Append; Write-Output "saved $f"`},
	{ID: "l-repair", Sub: "Repair", OS: "linux", Cat: "Tools", Root: true, Name: "Repair package manager", Desc: "Fix broken installs and stuck locks",
		Apply: `case "$PM" in
apt) $SUDO dpkg --configure -a && $SUDO apt-get -f install -y;;
pacman) pgrep -x pacman >/dev/null || $SUDO rm -f /var/lib/pacman/db.lck; $SUDO pacman -Syy;;
dnf) $SUDO dnf clean all && $SUDO dnf makecache;;
zypper) $SUDO zypper --non-interactive refresh && $SUDO zypper --non-interactive verify;;
rpm-ostree) $SUDO rpm-ostree cleanup -p;;
esac; flatpak repair --user 2>/dev/null; true`},
	{ID: "l-dns", Sub: "Network", OS: "linux", Cat: "Tools", Name: "Flush DNS", Desc: "Fixes some \"site won't load\" problems", Apply: `resolvectl flush-caches && echo flushed`},
	{ID: "l-paru", Sub: "Other", OS: "linux", Cat: "Tools", Need: "pacman !aur", Root: true, Name: "Install paru (AUR helper)", Desc: "Unlocks thousands of AUR apps",
		Apply: `$SUDO pacman -S --needed --noconfirm base-devel git && d=$(mktemp -d) && git clone --depth 1 https://aur.archlinux.org/paru-bin.git "$d" && cd "$d" && makepkg -si --noconfirm`},
	{ID: "l-report", Sub: "Other", OS: "linux", Cat: "Tools", Name: "Save a system report", Desc: "Specs + packages to ~/jumpsipidy-report.txt",
		Apply: `f=~/jumpsipidy-report.txt; { cat /etc/os-release; uname -a; lscpu 2>/dev/null; lspci 2>/dev/null; free -h; df -h; flatpak list 2>/dev/null; } > $f; echo "saved $f"`},

	// ─────────────── Drivers (Windows)
	{ID: "d-w-nvidia", OS: "windows", Cat: "Drivers", Sub: "Graphics", Need: "nvidia", Name: "NVIDIA driver (NVIDIA App)", Desc: "Opens NVIDIA's download page (no official winget package)",
		Apply: `Start-Process 'https://www.nvidia.com/en-us/software/nvidia-app/'`},
	{ID: "d-w-amd", OS: "windows", Cat: "Drivers", Sub: "Graphics", Need: "amd", Name: "AMD Adrenalin driver", Desc: "Opens AMD's auto-detect download page",
		Apply: `Start-Process 'https://www.amd.com/en/support/download/drivers.html'`},
	{ID: "d-w-intel", OS: "windows", Cat: "Drivers", Sub: "Graphics", Need: "intel|cpu-intel", Name: "Intel Driver & Support Assistant", Desc: "Finds every Intel driver for you",
		Apply: wingetCmd("Intel.IntelDriverAndSupportAssistant", false)},
	{ID: "d-w-wu", OS: "windows", Cat: "Drivers", Sub: "Graphics", Name: "All driver updates from Windows Update", Desc: "Installs every pending driver (PSWindowsUpdate)",
		Apply: `Install-PackageProvider -Name NuGet -Force | Out-Null; Install-Module PSWindowsUpdate -Force -Repository PSGallery; Import-Module PSWindowsUpdate; Get-WindowsUpdate -MicrosoftUpdate -Category Drivers -AcceptAll -Install -IgnoreReboot`},
	{ID: "d-w-runtimes", OS: "windows", Cat: "Drivers", Sub: "Runtimes & codecs", Name: "Game runtimes (VC++ / DirectX / .NET)", Desc: "Fixes \"missing DLL\" errors in games",
		Apply: wingetAll("Microsoft.VCRedist.2015+.x64", "Microsoft.VCRedist.2015+.x86", "Microsoft.DirectX", "Microsoft.DotNet.DesktopRuntime.8", "Microsoft.DotNet.DesktopRuntime.10")},
	{ID: "d-w-java", OS: "windows", Cat: "Drivers", Sub: "Runtimes & codecs", Name: "Java runtime (Temurin 21)", Desc: "For Minecraft mods and Java apps", Apply: wingetCmd("EclipseAdoptium.Temurin.21.JRE", false)},
	{ID: "d-w-klite", OS: "windows", Cat: "Drivers", Sub: "Runtimes & codecs", Name: "K-Lite codec pack", Desc: "Every video format in every player", Apply: wingetCmd("CodecGuide.K-LiteCodecPack.Standard", false)},

	// ─────────────── Drivers (Linux)
	{ID: "d-l-nvidia", OS: "linux", Cat: "Drivers", Sub: "Graphics", Need: "nvidia", Root: true, Reboot: true, Name: "NVIDIA proprietary driver", Desc: "Right package for your distro (Secure Boot may ask to enroll a key)",
		Apply: `. /etc/os-release
case "$PM" in
apt) if [ "$ID" = pop ]; then $SUDO $PMI system76-driver-nvidia; elif command -v ubuntu-drivers >/dev/null; then $SUDO ubuntu-drivers install; else $SUDO $PMI nvidia-driver firmware-misc-nonfree; fi;;
dnf) rpmfusion && $SUDO dnf install -y akmod-nvidia xorg-x11-drv-nvidia-cuda && echo 'wait ~5 minutes for the module to build before rebooting';;
pacman) multilib; h=$(pacman -Qq | grep -E '^linux(-zen|-lts|-hardened|-cachyos)?$' | sed 's/$/-headers/'); $SUDO $PMI nvidia-open-dkms nvidia-utils lib32-nvidia-utils $h;;
zypper) case "$ID" in *tumbleweed*) r=openSUSE-repos-Tumbleweed-NVIDIA;; *) r=openSUSE-repos-Leap-NVIDIA;; esac; $SUDO $PMI $r && $SUDO zypper --non-interactive install-new-recommends --repo repo-non-free;;
rpm-ostree) echo 'Immutable system: switch to the NVIDIA image instead (Bazzite: "ujust" / rebase to a -nvidia image)'; exit 1;;
esac`},
	{ID: "d-l-vulkan", OS: "linux", Cat: "Drivers", Sub: "Graphics", Need: "amd|intel !rpm-ostree", Root: true, Name: "Vulkan + 32-bit drivers for Steam", Desc: "AMD/Intel Mesa Vulkan incl. 32-bit for older games",
		Apply: `case "$PM" in
apt) $SUDO dpkg --add-architecture i386 && $SUDO apt-get update && $SUDO $PMI mesa-vulkan-drivers mesa-vulkan-drivers:i386 libgl1-mesa-dri:i386;;
dnf) $SUDO $PMI mesa-vulkan-drivers mesa-vulkan-drivers.i686;;
pacman) multilib; $SUDO $PMI lib32-mesa vulkan-radeon lib32-vulkan-radeon vulkan-intel lib32-vulkan-intel;;
zypper) $SUDO $PMI libvulkan_radeon libvulkan_radeon-32bit libvulkan_intel libvulkan_intel-32bit;;
esac`},
	{ID: "d-l-microcode", OS: "linux", Cat: "Drivers", Sub: "CPU & firmware", Need: "!rpm-ostree", Root: true, Reboot: true, Name: "CPU microcode", Desc: "Security and stability fixes from Intel/AMD",
		Apply: `v=$(grep -m1 vendor_id /proc/cpuinfo | awk '{print $3}')
case "$PM:$v" in
apt:GenuineIntel) $SUDO $PMI intel-microcode;; apt:AuthenticAMD) $SUDO $PMI amd64-microcode;;
pacman:GenuineIntel) $SUDO $PMI intel-ucode && regen_grub;; pacman:AuthenticAMD) $SUDO $PMI amd-ucode && regen_grub;;
zypper:GenuineIntel) $SUDO $PMI ucode-intel;; zypper:AuthenticAMD) $SUDO $PMI ucode-amd;;
*) echo 'already included on this distro';; esac`},
	{ID: "d-l-firmware", OS: "linux", Cat: "Drivers", Sub: "CPU & firmware", Root: true, Name: "Firmware updates", Desc: "BIOS, SSD, dock firmware via fwupd",
		Apply: `command -v fwupdmgr >/dev/null || $SUDO $PMI fwupd; fwupdmgr refresh --force; fwupdmgr update -y --no-reboot-check; c=$?; if [ $c -eq 2 ]; then echo 'no firmware updates'; exit 0; fi; exit $c`},
	{ID: "d-l-codecs", OS: "linux", Cat: "Drivers", Sub: "Runtimes & codecs", Need: "!rpm-ostree", Root: true, Name: "Media codecs", Desc: "Play H.264, HEVC, MP3 everywhere",
		Apply: `case "$PM" in
apt) $SUDO $PMI gstreamer1.0-plugins-good gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly gstreamer1.0-libav;;
pacman) $SUDO $PMI gst-plugins-good gst-plugins-bad gst-plugins-ugly gst-libav;;
dnf) rpmfusion && $SUDO dnf swap -y ffmpeg-free ffmpeg --allowerasing && $SUDO dnf install -y gstreamer1-plugins-ugly gstreamer1-plugin-libav;;
zypper) $SUDO zypper --non-interactive addrepo -cfp 90 "https://ftp.gwdg.de/pub/linux/misc/packman/suse/$( . /etc/os-release; case $ID in *tumbleweed*) echo openSUSE_Tumbleweed;; *) echo openSUSE_Leap_$VERSION_ID;; esac)/" packman; $SUDO zypper --non-interactive --gpg-auto-import-keys refresh && $SUDO zypper --non-interactive dist-upgrade --from packman --allow-vendor-change;;
esac`},
	{ID: "d-l-rpmfusion", OS: "linux", Cat: "Drivers", Sub: "Runtimes & codecs", Need: "dnf", Root: true, Name: "Enable RPM Fusion", Desc: "Fedora's extra repo for drivers and codecs", Apply: `rpmfusion && echo enabled`},
	{ID: "d-l-wine", OS: "linux", Cat: "Drivers", Sub: "Runtimes & codecs", Need: "!rpm-ostree", Root: true, Name: "Wine + winetricks", Desc: "Run Windows programs",
		Apply: `[ "$PM" = pacman ] && multilib; $SUDO $PMI wine winetricks`},

	// ─────────────── Experimental: risky FPS tweaks (Windows)
	{ID: "x-w-mitigations", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Turn off Spectre/Meltdown mitigations", Desc: "Few % more FPS on old CPUs, less secure",
		Apply:  `$k='HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management'; S $k FeatureSettingsOverride 3; S $k FeatureSettingsOverrideMask 3`,
		Revert: `$k='HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management'; D $k FeatureSettingsOverride; D $k FeatureSettingsOverrideMask`},
	{ID: "x-w-vbs", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Turn off Memory Integrity (HVCI)", Desc: "Up to 5-10% FPS, weaker kernel protection; some anti-cheats need it ON",
		Apply:  `S 'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity' Enabled 0`,
		Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity' Enabled 1`},
	{ID: "x-w-dyntick", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Reboot: true, Name: "Disable dynamic tick", Desc: "Steadier frame times, more power use",
		Apply: `bcdedit /set disabledynamictick yes`, Revert: `bcdedit /deletevalue disabledynamictick`},
	{ID: "x-w-prio", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Foreground priority boost", Desc: "Win32PrioritySeparation 0x26: the active game gets more CPU",
		Apply: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\PriorityControl' Win32PrioritySeparation 38`, Revert: `S 'HKLM:\SYSTEM\CurrentControlSet\Control\PriorityControl' Win32PrioritySeparation 2`},
	{ID: "x-w-fso", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off fullscreen optimizations", Desc: "True exclusive fullscreen; can break alt-tab/HDR",
		Apply:  `$k='HKCU:\System\GameConfigStore'; S $k GameDVR_FSEBehaviorMode 2; S $k GameDVR_HonorUserFSEBehaviorMode 1; S $k GameDVR_DXGIHonorFSEWindowsCompatible 1`,
		Revert: `$k='HKCU:\System\GameConfigStore'; S $k GameDVR_FSEBehaviorMode 0; S $k GameDVR_HonorUserFSEBehaviorMode 0; S $k GameDVR_DXGIHonorFSEWindowsCompatible 0`},
	{ID: "x-w-sysmain", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off SysMain (Superfetch)", Desc: "Less disk use on HDDs; slower app starts on SSDs",
		Apply: winSvc("SysMain", "", true), Revert: winSvc("SysMain", "Automatic", false)},
	{ID: "x-w-search", OS: "windows", Cat: "Experimental", Sub: "Risky FPS tweaks", Name: "Turn off Windows Search indexing", Desc: "No background indexing; Start search gets slower",
		Apply: winSvc("WSearch", "", true), Revert: winSvc("WSearch", "Automatic", false)},

	// ─────────────── Experimental: remove AI & bloat (Windows)
	{ID: "x-w-copilotapp", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Uninstall Copilot app", Desc: "One-way (reinstall from Store)",
		Apply: removeAppx(`'Microsoft.Copilot','Microsoft.Windows.Ai.Copilot.Provider'`)},
	{ID: "x-w-recallfeat", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Need: "win11", Reboot: true, Name: "Remove the Recall feature", Desc: "Deletes the Windows feature itself",
		Apply: `Disable-WindowsOptionalFeature -Online -FeatureName Recall -NoRestart`, Revert: `Enable-WindowsOptionalFeature -Online -FeatureName Recall -NoRestart`},
	{ID: "x-w-onedrive", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Uninstall OneDrive", Desc: "Back up your OneDrive files first! One-way (reinstall with winget)",
		Apply: `winget uninstall --id Microsoft.OneDrive -e --silent --accept-source-agreements`},
	{ID: "x-w-xbox", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Remove Xbox apps", Desc: "Breaks Game Pass and Game Bar. One-way",
		Apply: removeAppx(`'Microsoft.XboxApp','Microsoft.GamingApp','Microsoft.XboxGamingOverlay','Microsoft.Xbox.TCUI','Microsoft.XboxSpeechToTextOverlay'`)},
	{ID: "x-w-teams", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Remove Teams + new Outlook", Desc: "The preinstalled consumer apps. One-way",
		Apply: removeAppx(`'MSTeams','MicrosoftTeams','Microsoft.OutlookForWindows'`)},
	{ID: "x-w-edge", OS: "windows", Cat: "Experimental", Sub: "Remove AI & bloat", Name: "Try to uninstall Edge", Desc: "Usually only works in the EU; WebView2 stays. One-way",
		Apply: `winget uninstall --id Microsoft.Edge -e --silent --accept-source-agreements`},

	// ─────────────── Experimental (Linux)
	{ID: "x-l-mitigations", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: mitigations=off", Desc: "Few % more CPU speed, less secure",
		Apply: `karg add mitigations=off`, Revert: `karg del mitigations=off`},
	{ID: "x-l-splitlock", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: split_lock_detect=off", Desc: "Fixes stutter in some Windows games under Proton",
		Apply: `karg add split_lock_detect=off`, Revert: `karg del split_lock_detect=off`},
	{ID: "x-l-watchdog", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Root: true, Reboot: true, Name: "Kernel: nowatchdog", Desc: "Fewer interrupts; no auto-reboot on hard freeze",
		Apply: `karg add nowatchdog`, Revert: `karg del nowatchdog`},
	{ID: "x-l-kisak", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "ubuntu amd|intel", Root: true, Name: "Newest Mesa (kisak PPA)", Desc: "Latest AMD/Intel graphics drivers for Ubuntu",
		Apply: `$SUDO add-apt-repository -y ppa:kisak/kisak-mesa && $SUDO apt-get update && $SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y full-upgrade`, Revert: `$SUDO $PMI ppa-purge && $SUDO ppa-purge -y ppa:kisak/kisak-mesa`},
	{ID: "x-l-mesagit", OS: "linux", Cat: "Experimental", Sub: "Risky FPS tweaks", Need: "aur amd|intel", Root: true, Name: "mesa-git from AUR", Desc: "Bleeding-edge Mesa; long compile, can break graphics",
		Apply: `$AURH -S --noconfirm mesa-git`},
	{ID: "x-l-snap", OS: "linux", Cat: "Experimental", Sub: "Remove AI & bloat", Need: "ubuntu !pop", Root: true, Name: "Remove snap completely", Desc: "Deletes all snaps (incl. Firefox: reinstall it from Apps). One-way",
		Apply: `$SUDO apt-get purge -y snapd && printf 'Package: snapd\nPin: release a=*\nPin-Priority: -10\n' | $SUDO tee /etc/apt/preferences.d/nosnap.pref`},
}
