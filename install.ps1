# jumpsipidy tools launcher for Windows:  irm <raw url>/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$repo = if ($env:JUMPSIPIDY_REPO) { $env:JUMPSIPIDY_REPO } else { 'Jumpsipidy/jumpsipidy-tools' }
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$dir  = Join-Path $env:LOCALAPPDATA 'jumpsipidy'
$exe  = Join-Path $dir 'jumpsipidy.exe'
New-Item -ItemType Directory -Force -Path $dir | Out-Null

Write-Host '  jumpsipidy tools  downloading latest build...' -ForegroundColor Cyan
$ProgressPreference = 'SilentlyContinue'   # the PS progress bar makes downloads 10x slower
Invoke-WebRequest "https://github.com/$repo/releases/latest/download/jumpsipidy-windows-$arch.exe" -OutFile "$exe.new" -UseBasicParsing
Move-Item "$exe.new" $exe -Force

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if ($admin) {
    & $exe
} else {
    Write-Host '  asking for admin rights (tweaks need them)...' -ForegroundColor Cyan
    Start-Process $exe -Verb RunAs
}
