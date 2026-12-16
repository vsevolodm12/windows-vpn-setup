# Capture only the new console of our own isolated CI build. The fixture has no personal data.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated Windows CI only'}
Add-Type -AssemblyName System.Drawing
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class ConsoleCapture {
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr graphics, int flags);
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr prev, int x, int y, int w, int height, int flags);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
  [DllImport("user32.dll")] public static extern bool UpdateWindow(IntPtr h);
  public struct RECT {public int left,top,right,bottom;}
}
'@
go build -trimpath -buildvcs=false -ldflags '-s -w -X main.flavor=offline' -o Menu.exe .
if ($LASTEXITCODE) {throw 'Build failed'}
python -c "import zipfile; f=zipfile.ZipFile('Menu.exe','a'); f.comment=b'Windows-VPN-Setup/1'; f.writestr('Profiles.dat',bytes(64)); f.close()"
$tty = "$env:ProgramFiles\Git\usr\bin\mintty.exe"
if (!(Test-Path $tty)) { throw 'Terminal emulator unavailable' }
$p = Start-Process -FilePath $tty -ArgumentList '-o Charset=UTF-8 -o Locale=en_US -o Font=Consolas -o FontHeight=13 -s 86,19 -t "Happ + Sota + ChatGPT" -e ./Menu.exe' -WindowStyle Normal -PassThru
try {
    Start-Sleep 4
    $p.Refresh()
    $h = $p.MainWindowHandle
    Write-Host "Terminal handle $h"
    if ($h -eq 0) {throw 'No terminal window'}
    $r = New-Object ConsoleCapture+RECT
    if (!$h -or ![ConsoleCapture]::GetWindowRect($h, [ref]$r)) {throw 'No window'}
    Write-Host "Initial rectangle $($r.left), $($r.top), $($r.right), $($r.bottom)"
    [ConsoleCapture]::ShowWindow($h,5) | Out-Null
    [ConsoleCapture]::SetWindowPos($h,[IntPtr]::Zero,0,0,0,0,69) | Out-Null
    [ConsoleCapture]::UpdateWindow($h) | Out-Null
    Start-Sleep 1
    [ConsoleCapture]::GetWindowRect($h,[ref]$r) | Out-Null
    Write-Host "Console rectangle $($r.left), $($r.top), $($r.right), $($r.bottom)"
    if ($r.right -le $r.left -or $r.bottom -le $r.top) {Write-Warning 'Windows runner has no interactive desktop';return}
    $bmp = [Drawing.Bitmap]::new([int]($r.right-$r.left),[int]($r.bottom-$r.top))
    $g = [Drawing.Graphics]::FromImage($bmp)
    $dc = $g.GetHdc()
    $ok = [ConsoleCapture]::PrintWindow($h,$dc,2)
    $g.ReleaseHdc($dc)
    if (!$ok) {throw 'PrintWindow failed'}
    $bmp.Save("$PWD\console.png",[Drawing.Imaging.ImageFormat]::Png)
    if ((Get-Item "$PWD\console.png").Length -lt 5000) {throw 'Terminal not rendered by the runner'}
    $g.Dispose()
    $bmp.Dispose()
} finally {
    if (!$p.HasExited) { $p.Kill() }
}
