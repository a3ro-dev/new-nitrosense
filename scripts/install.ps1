# Installs new-nitrosense and points the NitroSense key at it. Run elevated, from the folder holding the exes.
# Undo with uninstall.ps1 (puts Acer's launcher back).
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$src  = $PSScriptRoot
$dest = 'C:\Program Files\new-nitrosense'
$acer = 'C:\Program Files\NitroSense\Prerequisites\NitroSenseLauncher.exe'

Get-Process nitro-tray, nitro-app -ErrorAction SilentlyContinue | Stop-Process -Force -PassThru | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue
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

# nitro on PATH for this user.
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dest) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$dest"), 'User')
}

# The app runs elevated (GPU power/clocks, CPU sensors via PawnIO, full diagnostics) without a UAC prompt
# each time, through two scheduled tasks with highest privileges:
#   new-nitrosense       at logon, starts hidden so the fan mode runs
#   new-nitrosense-open  no trigger; the NitroSense key runs it to show the window
# Both are elevated, so the second instance can reach the first one's window.
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'new-nitrosense' -ErrorAction SilentlyContinue
$exe = if (Test-Path "$dest\nitro-app.exe") { 'nitro-app.exe' } else { 'nitro-tray.exe' }
$user = [Security.Principal.WindowsIdentity]::GetCurrent().Name
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Highest
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances Parallel
$bg = if ($exe -eq 'nitro-app.exe') { '--background' } else { $null }
$runAction = if ($bg) { New-ScheduledTaskAction -Execute "$dest\$exe" -Argument $bg -WorkingDirectory $dest } else { New-ScheduledTaskAction -Execute "$dest\$exe" -WorkingDirectory $dest }
Register-ScheduledTask -TaskName 'new-nitrosense' -Action $runAction -Trigger (New-ScheduledTaskTrigger -AtLogOn -User $user) -Principal $principal -Settings $settings -Force | Out-Null
Register-ScheduledTask -TaskName 'new-nitrosense-open' -Action (New-ScheduledTaskAction -Execute "$dest\$exe" -WorkingDirectory $dest) -Principal $principal -Settings $settings -Force | Out-Null

Start-ScheduledTask -TaskName 'new-nitrosense-open'
Write-Host "Installed to $dest"
