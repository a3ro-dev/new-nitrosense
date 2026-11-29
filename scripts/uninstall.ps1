# Removes new-nitrosense and gives the NitroSense key back to Acer. Run elevated.
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$dest = 'C:\Program Files\new-nitrosense'
$acer = 'C:\Program Files\NitroSense\Prerequisites\NitroSenseLauncher.exe'

Get-Process nitro-tray, nitro-app -ErrorAction SilentlyContinue | Stop-Process -Force -PassThru | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue
if (Test-Path "$acer.orig") { Move-Item "$acer.orig" $acer -Force; Write-Host 'NitroSense key restored' }
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'new-nitrosense' -ErrorAction SilentlyContinue
Unregister-ScheduledTask -TaskName 'new-nitrosense', 'new-nitrosense-open' -Confirm:$false -ErrorAction SilentlyContinue
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
[Environment]::SetEnvironmentVariable('Path', (($userPath -split ';' | Where-Object { $_ -and $_ -ne $dest }) -join ';'), 'User')
# The tray hands the fans back to EC auto when it quits; Stop-Process skips that, so do it here.
if (Test-Path "$dest\nitro.exe") { & "$dest\nitro.exe" fan auto }
Set-Location $env:TEMP
Remove-Item $dest -Recurse -Force
Write-Host 'Uninstalled'
