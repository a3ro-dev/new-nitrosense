# Installs new-nitrosense and points the NitroSense key at it. Run elevated, from the folder holding the exes.
# Undo with uninstall.ps1 (puts Acer's launcher back).
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$src  = $PSScriptRoot
$dest = 'C:\Program Files\new-nitrosense'
$acer = 'C:\Program Files\NitroSense\Prerequisites\NitroSenseLauncher.exe'

Get-Process nitro-tray, nitro-app -ErrorAction SilentlyContinue | Stop-Process -Force
New-Item -ItemType Directory -Force $dest | Out-Null
Get-ChildItem $src -Filter '*.exe' | Copy-Item -Destination $dest -Force
Copy-Item "$src\uninstall.ps1" $dest -Force

# The NitroSense key: AcerHardwareService runs $acer on every press. Keep Acer's copy once, then swap ours in.
if (Test-Path $acer) {
    if (-not (Test-Path "$acer.orig")) { Copy-Item $acer "$acer.orig" }
    Copy-Item "$dest\nitro-launch.exe" $acer -Force
    Write-Host "NitroSense key -> new-nitrosense (Acer's launcher saved as $acer.orig)"
} else {
    Write-Warning "Acer launcher not found at $acer; the key is not remapped."
}

# nitro on PATH for this user, tray at login.
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dest) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$dest"), 'User')
}
# Only one process may drive the fans: the app if it shipped (starts hidden; the key shows it), else the tray.
if (Test-Path "$dest\nitro-app.exe") {
    Set-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'new-nitrosense' -Value "`"$dest\nitro-app.exe`" --background"
} else {
    Set-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'new-nitrosense' -Value "`"$dest\nitro-tray.exe`""
}
# Start it through explorer so it runs as the normal user, not elevated like this script: the NitroSense
# key launcher runs un-elevated and Windows blocks it from reaching an elevated window.
$exe = if (Test-Path "$dest\nitro-app.exe") { 'nitro-app.exe' } else { 'nitro-tray.exe' }
Start-Process explorer.exe "`"$dest\$exe`""
Write-Host "Installed to $dest"
