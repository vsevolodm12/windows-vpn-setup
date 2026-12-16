$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:PSModulePath = $PSHOME + '\Modules'
$session = (Get-Process -Id $PID).SessionId
$start = (Get-Date).AddSeconds(-15)
function Get-Client {
    Get-AppxPackage -Name 'OpenAI.Codex' | Where-Object {
        $_.Publisher -eq 'CN=50BDFD77-8903-4850-9FFE-6E8522F64D5B' -and $_.SignatureKind -eq 'Store'
    } | Sort-Object Version -Descending | Select-Object -First 1
}
function Get-ClientProcess {
    Get-Process -Name ChatGPT -ErrorAction SilentlyContinue | Where-Object {
        $_.SessionId -eq $session -and $_.Path -eq $exe
    }
}
function Find-Window {
    Get-ClientProcess | Where-Object {
        $_.MainWindowHandle -ne [IntPtr]::Zero -and $_.MainWindowTitle.Trim().Length -gt 0 -and $_.Responding
    } | Select-Object -First 1
}
function Wait-Window([int]$seconds) {
    $end = (Get-Date).AddSeconds($seconds)
    do {
        $p = Find-Window
        if ($p) {
            Start-Sleep -Seconds 3
            $q = Find-Window
            if ($q -and $p.Id -eq $q.Id) {
                try {
                    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ChatWindow {
 [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
 [DllImport("user32.dll")] public static extern bool ShowWindowAsync(IntPtr h, int cmd);
 [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
 [DllImport("user32.dll")] public static extern IntPtr MonitorFromWindow(IntPtr h, uint flags);
 [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h,IntPtr after,int x,int y,int width,int height,uint flags);
}
'@
                    $h = $q.MainWindowHandle
                    if ([ChatWindow]::IsIconic($h)) { [void][ChatWindow]::ShowWindowAsync($h,9) }
                    if ([ChatWindow]::MonitorFromWindow($h,0) -eq [IntPtr]::Zero) {
                        [void][ChatWindow]::SetWindowPos($h,[IntPtr]::Zero,40,40,0,0,0x45)
                    }
                    [void][ChatWindow]::SetForegroundWindow($h)
                } catch {}
                return $true
            }
        }
        Start-Sleep -Milliseconds 500
    } while ((Get-Date) -lt $end)
    return $false
}
function Start-Client([string]$target) {
    $info = New-Object System.Diagnostics.ProcessStartInfo
    $info.UseShellExecute = $true
    $info.FileName = $target
    if ($target -eq $exe) { $info.WorkingDirectory = Split-Path -Parent $exe }
    [void][System.Diagnostics.Process]::Start($info)
}
function Error-Code($problem) {
    $ex = $problem.Exception.GetBaseException()
    if ($ex -is [ComponentModel.Win32Exception]) { return ('win32-' + $ex.NativeErrorCode) }
    if ($ex.Message -match '0x[0-9a-f]{8}') {return $Matches[0]}
    return ('0x{0:X8}' -f $ex.HResult)
}
function Open-Client {
    $pkg = Get-Client
    if (!$pkg -or !$pkg.InstallLocation) {
        try {
            Add-AppxPackage -RegisterByFamilyName -MainPackage 'OpenAI.Codex_2p2nqsd0c76g0' -ErrorAction Stop
            $pkg = Get-Client
            'registered'
        } catch { 'register=' + (Error-Code $_) }
    }
    if (!$pkg) { 'missing'; return }
    'version=' + $pkg.Version
    if (!$pkg.InstallLocation) { 'no-path'; return }
    $exe = Join-Path $pkg.InstallLocation 'app\ChatGPT.exe'
    $manifest = Join-Path $pkg.InstallLocation 'AppxManifest.xml'
    $aumid = 'shell:AppsFolder\' + $pkg.PackageFamilyName + '!App'
    if ((Find-Window) -and (Wait-Window 1)) { 'open=existing'; return }
    try {
        Start-Client $aumid
        if (Wait-Window 18) { 'open=start'; return }
    } catch { 'start=' + (Error-Code $_) }
    if (!(Get-ClientProcess)) {
        try {
            Add-AppxPackage -Register $manifest -DisableDevelopmentMode -ErrorAction Stop
            'registered'
            Start-Client $aumid
            if (Wait-Window 14) { 'open=register'; return }
        } catch { 'register=' + (Error-Code $_) }
    }
    if (!(Test-Path -LiteralPath $exe -PathType Leaf -ErrorAction SilentlyContinue)) { 'missing-exe'; return }
    try {
        Start-Client $exe
        if (Wait-Window 20) { 'open=direct'; return }
    } catch { 'direct=' + (Error-Code $_) }
    if (Get-ClientProcess) { 'background' } else { 'stopped' }
    foreach ($log in @('Application','Microsoft-Windows-AppModel-Runtime/Admin','Microsoft-Windows-TWinUI/Operational')) {
        $items = Get-WinEvent -FilterHashtable @{LogName=$log;StartTime=$start;Level=1,2,3} -MaxEvents 150 -ErrorAction SilentlyContinue
        foreach ($item in $items) {
            if ($item.Message -notmatch 'OpenAI\.Codex|ChatGPT\.exe') {continue}
            'event=' + $item.Id
            foreach ($value in [regex]::Matches($item.Message,'(?i)\b0x[0-9a-f]{8}\b') | Select-Object -First 3) {
                'error=' + $value.Value
            }
            break
        }
    }
}
try { Open-Client } catch { 'failure=' + (Error-Code $_) }
