# Installs new-nitrosense and points the NitroSense key at it. Run elevated, from the folder holding the exes.
# Undo with uninstall.ps1 (puts Acer's launcher back).
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$src  = $PSScriptRoot
$dest = 'C:\Program Files\new-nitrosense'
$acer = 'C:\Program Files\NitroSense\Prerequisites\NitroSenseLauncher.exe'

Get-Process nitro-tray, nitro-app -ErrorAction SilentlyContinue | Stop-Process -Force -PassThru | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force $dest | Out-Null
# An exe can stay locked for a moment after its process dies (WebView2, Defender scans), but a locked file
# can still be renamed: move the old ones aside, copy, then drop the leftovers (next install if still locked).
Get-ChildItem $dest -Filter '*.old' -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
Get-ChildItem $src -Filter '*.exe' | ForEach-Object {
    $t = Join-Path $dest $_.Name
    if (Test-Path $t) { Move-Item $t "$t.$([guid]::NewGuid().ToString('N')).old" -Force }
    Copy-Item $_.FullName $t -Force
}
Get-ChildItem $dest -Filter '*.old' | Remove-Item -Force -ErrorAction SilentlyContinue
Copy-Item "$src\uninstall.ps1" $dest -Force

# PawnIO (signed driver, https://pawnio.eu) lets the app read the real CPU temperature from MSRs: every
# Windows-visible CPU sensor on this laptop is a frozen 25 C. The IntelMSR module is embedded in nitro-app,
# so only the driver is needed. Pinned to one release; skipped if PawnIO is already installed.
$pawnVersion = '2.2.0'
$pawnSha256  = '1F519A22E47187F70A1379A48CA604981C4FCF694F4E65B734AAA74A9FBA3032'
$pawnUrl     = "https://github.com/namazso/PawnIO.Setup/releases/download/$pawnVersion/PawnIO_setup.exe"
$pawnKey     = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO'
$pawnHave    = (Get-ItemProperty $pawnKey -ErrorAction SilentlyContinue).DisplayVersion
if ($pawnHave) {
    Write-Host "PawnIO $pawnHave already installed"
} else {
    try {
        $tmp = Join-Path $env:TEMP "new-nitrosense-pawnio-$([guid]::NewGuid().ToString('N'))"
        New-Item -ItemType Directory $tmp | Out-Null
        $setup = Join-Path $tmp 'PawnIO_setup.exe'
        Invoke-WebRequest $pawnUrl -OutFile $setup -UseBasicParsing
        $got = (Get-FileHash $setup -Algorithm SHA256).Hash
        if ($got -ne $pawnSha256) { throw "PawnIO_setup.exe hash $got does not match the pinned $pawnSha256" }
        $sig = Get-AuthenticodeSignature $setup
        if ($sig.Status -ne 'Valid') { throw "PawnIO_setup.exe signature is $($sig.Status)" }
        $p = Start-Process $setup -ArgumentList '-install', '-silent' -Wait -PassThru
        # 3010 = installed, restart needed before the driver loads
        if ($p.ExitCode -eq 3010) { Write-Warning 'PawnIO installed; restart Windows before the CPU temperature works.' }
        elseif ($p.ExitCode -ne 0) { throw "PawnIO installer exited with $($p.ExitCode)" }
        else { Write-Host "PawnIO $pawnVersion installed" }
    } catch {
        Write-Warning "PawnIO not installed ($_). The app still works, but without a real CPU temperature."
    } finally {
        if ($tmp) { Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue }
    }
}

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
