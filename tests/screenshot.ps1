# Capture only the new console of our own isolated CI build. The fixture has no personal data.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated Windows CI only'}
Add-Type -AssemblyName System.Drawing
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class ConsoleCapture {
  [DllImport("kernel32.dll")] public static extern bool FreeConsole();
  [DllImport("kernel32.dll")] public static extern bool AttachConsole(uint id);
  [DllImport("kernel32.dll")] public static extern IntPtr GetConsoleWindow();
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr graphics, int flags);
  public struct RECT {public int left,top,right,bottom;}
}
'@
go build -trimpath -buildvcs=false -ldflags '-s -w -X main.flavor=offline' -o Menu.exe .
if ($LASTEXITCODE) {throw 'Build failed'}
python -c "import zipfile; f=zipfile.ZipFile('Menu.exe','a'); f.comment=b'Windows-VPN-Setup/1'; f.writestr('Profiles.dat',bytes(64)); f.close()"
$p = Start-Process -FilePath "$PWD\Menu.exe" -WindowStyle Normal -PassThru
try {
    Start-Sleep 3
    $p.Refresh()
    $h = $p.MainWindowHandle
    if ($h -eq 0) {
        [ConsoleCapture]::FreeConsole() | Out-Null
        if (![ConsoleCapture]::AttachConsole($p.Id)) {throw 'No console for setup process'}
        $h = [ConsoleCapture]::GetConsoleWindow()
    }
    $r = New-Object ConsoleCapture+RECT
    if (!$h -or ![ConsoleCapture]::GetWindowRect($h, [ref]$r)) {throw 'No window'}
    $bmp = [Drawing.Bitmap]::new($r.right-$r.left,$r.bottom-$r.top)
    $g = [Drawing.Graphics]::FromImage($bmp)
    $dc = $g.GetHdc()
    $ok = [ConsoleCapture]::PrintWindow($h,$dc,2)
    $g.ReleaseHdc($dc)
    if (!$ok) {throw 'PrintWindow failed'}
    $bmp.Save("$PWD\console.png",[Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose()
    $bmp.Dispose()
} finally {
    if (!$p.HasExited) { $p.Kill() }
}
