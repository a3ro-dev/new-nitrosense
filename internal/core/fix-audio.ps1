# Brings back the built-in microphone and DTS:X Ultra on the Acer Nitro ANV15-51, from Acer's own driver
# packages. Run elevated.
#
# The laptop's microphone array is a digital mic on Intel Smart Sound Technology's DSP, not on the Realtek codec.
# Windows only creates the "Digital Microphones" device once the DSP's OED driver starts; with the OED failing
# (code 10) there is no built-in mic at all, whatever the hardware's state.
#
# Why it breaks: the DTS:X Ultra extension that carries this laptop's license (dts-postprocessing_1025171E.lic)
# targets the Realtek codec as INTELAUDIO\FUNC_01&VEN_10EC&DEV_0245&SUBSYS_1025171E, which is how it shows up while
# Intel Smart Sound Technology's DSP is running. After a reset, Windows Update pairs a newer SST bus driver with an
# older OED (DSP) driver, the OED fails with code 10, the codec falls back to HDAUDIO\..., and the extension never
# matches. This puts Acer's matching SST bus + OED back (10.29.0.9467), stages the rest of Acer's SST package
# (the digital-mic driver among it), then installs Acer's DTS package.
#
# -SkipSST  only (re)install the DTS package.   -Check  report and change nothing.
param([switch]$SkipSST, [switch]$Check)
$ErrorActionPreference = 'Stop'

$dtsUrl  = 'https://global-download.acer.com/GDFiles/Driver/XPERI%20DTS/XPERI%20DTS_XPERI_1.14.18.0_W11x64_A.zip?acerid=638627379873223070&Step1=&Step2=&Step3=NITRO%20ANV15-51&OS=ALL&LC=en&BC=ACER&SC=PA_6'
$isstUrl = 'https://global-download.acer.com/GDFiles/Driver/ISST/ISST_Intel_10.29.00.9467_W11x64_A.zip?acerid=639053374747276810&Step1=&Step2=&Step3=NITRO%20ANV15-51&OS=ALL&LC=en&BC=ACER&SC=PA_6'

function Codec { Get-PnpDevice -PresentOnly | Where-Object { $_.FriendlyName -eq 'Realtek(R) Audio' } | Select-Object -First 1 }
function Report {
    $c = Codec
    $oed = Get-PnpDevice -PresentOnly | Where-Object FriendlyName -match 'Smart Sound Technology OED' | Select-Object -First 1
    $apo = Get-PnpDevice -PresentOnly -Class SoftwareComponent | Where-Object FriendlyName -match 'DTS'
    $mic = Get-PnpDevice -PresentOnly | Where-Object FriendlyName -match 'Digital Microphone' | Select-Object -First 1
    Write-Host "codec : $($c.InstanceId)"
    Write-Host "OED   : $($oed.Status)"
    Write-Host "DTS components: $(@($apo).Count) $((@($apo) | ForEach-Object FriendlyName) -join ', ')"
    Write-Host "built-in mic  : $(if ($mic) { "$($mic.FriendlyName) ($($mic.Status))" } else { 'not present' })"
    if ($c.InstanceId -like 'INTELAUDIO*') { Write-Host 'codec is on the SST DSP: the DTS:X Ultra extension can match' }
}
if ($Check) { Report; return }

if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this from an elevated PowerShell (or press Restore in the Nitro app, which asks for elevation).'
}

$work = Join-Path $env:TEMP "nitro-audio-$([guid]::NewGuid().ToString('N'))"
New-Item -ItemType Directory $work | Out-Null
Start-Transcript (Join-Path $env:TEMP 'nitro-fix-audio.log') -Append | Out-Null
try {
    function Fetch($url, $name) {
        $zip = Join-Path $work "$name.zip"
        Write-Host "downloading $name from acer.com"
        Invoke-WebRequest $url -OutFile $zip -UseBasicParsing
        $dir = Join-Path $work $name
        Expand-Archive $zip $dir   # Expand-Archive keeps the zip's backslash folders; unzip tools flatten them
        Get-ChildItem $dir -Recurse -Filter *.cat | ForEach-Object {
            $s = Get-AuthenticodeSignature $_.FullName
            if ($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch 'Microsoft') { throw "$($_.Name): signature $($s.Status), refusing to install" }
        }
        $dir
    }

    if (-not $SkipSST) {
        $isst = Fetch $isstUrl 'isst'
        $drv = (Get-ChildItem $isst -Recurse -Directory -Filter Drivers | Where-Object { Test-Path (Join-Path $_.FullName 'IntcAudioBus.inf') } | Select-Object -First 1).FullName
        Add-Type -Namespace Nitro -Name NewDev -MemberDefinition @'
[DllImport("newdev.dll", CharSet = CharSet.Unicode, SetLastError = true)]
public static extern bool UpdateDriverForPlugAndPlayDevicesW(System.IntPtr hwnd, string hardwareId, string infPath, uint flags, out bool reboot);
'@
        # Force one INF onto the device it matches, even if Windows ranks a newer one higher (INSTALLFLAG_FORCE = 1).
        function Force($inf, $friendly) {
            $dev = Get-PnpDevice -PresentOnly | Where-Object FriendlyName -match $friendly | Select-Object -First 1
            if (-not $dev) { Write-Warning "no '$friendly' device"; return }
            $ids = @((Get-PnpDeviceProperty -InstanceId $dev.InstanceId DEVPKEY_Device_HardwareIds).Data) + @((Get-PnpDeviceProperty -InstanceId $dev.InstanceId DEVPKEY_Device_CompatibleIds -ErrorAction SilentlyContinue).Data)
            $text = Get-Content $inf -Raw
            $id = $ids | Where-Object { $_ -and $text.ToUpper().Contains($_.ToUpper()) } | Select-Object -First 1
            if (-not $id) { Write-Warning "$([IO.Path]::GetFileName($inf)) does not list $($dev.InstanceId)"; return }
            $reboot = $false
            if (-not [Nitro.NewDev]::UpdateDriverForPlugAndPlayDevicesW([IntPtr]::Zero, $id, $inf, 1, [ref]$reboot)) {
                throw "installing $([IO.Path]::GetFileName($inf)) on $id failed: error $([Runtime.InteropServices.Marshal]::GetLastWin32Error())"
            }
            Write-Host "installed $([IO.Path]::GetFileName($inf)) on $id$(if ($reboot) { ' (reboot needed)' })"
        }
        Force (Join-Path $drv 'IntcAudioBus.inf') 'Smart Sound Technology BUS'
        Start-Sleep 5
        Force (Join-Path $drv 'IntcOED.inf') 'Smart Sound Technology OED'
        Start-Sleep 5
        # the rest of Acer's SST package, as its own Setup_Driver.cmd installs it: the digital mic (IntcDMic) and
        # the SST endpoint drivers bind once the DSP enumerates them
        $sst = (Get-ChildItem $isst -Recurse -Filter InfFiles.txt | Select-Object -First 1).DirectoryName
        Get-Content (Join-Path $sst 'InfFiles.txt') | Where-Object { $_.Trim() } | ForEach-Object {
            & pnputil.exe /add-driver (Join-Path $sst $_.Trim()) /install | Out-Null
        }
    }

    $dts = Fetch $dtsUrl 'dts'
    $root = (Get-ChildItem $dts -Recurse -Filter InfFiles.txt | Select-Object -First 1).DirectoryName
    Get-Content (Join-Path $root 'InfFiles.txt') | Where-Object { $_.Trim() } | ForEach-Object {
        $inf = Join-Path $root $_.Trim()
        Write-Host "pnputil /add-driver $($_.Trim()) /install"
        & pnputil.exe /add-driver $inf /install | Out-Host
    }
    & pnputil.exe /scan-devices | Out-Null
    Report
    Write-Host 'Done. Restart Windows; the built-in mic and DTS:X Ultra come back after the restart.'
} finally {
    Stop-Transcript | Out-Null
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
