if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated CI only'}
Add-Type -AssemblyName System.Drawing,UIAutomationClient,UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class Snapshot {
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
 [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr graphics, int flags);
 [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
 public struct RECT {public int left,top,right,bottom;}
}
'@
mkdir shots | Out-Null
function State($name) {
 $p=Get-Process $name -EA SilentlyContinue | Where-Object {$_.MainWindowHandle} | Select-Object -First 1
 if (!$p) {Write-Host "No window for $name";return}
 $h=$p.MainWindowHandle
 Write-Host "App $name $h"
 $a=[Windows.Automation.AutomationElement]::FromHandle($h)
 foreach ($n in 1..3) {
  $all=$a.FindAll([Windows.Automation.TreeScope]::Subtree,[Windows.Automation.Condition]::TrueCondition)
  Start-Sleep -Seconds 1
 }
 $all | Select-Object -First 70 | ForEach-Object {
  $c=$_.Current
  Write-Host "$($c.ControlType.ProgrammaticName) | $($c.Name) | $($c.ClassName) | $($c.AutomationId) | $($c.BoundingRectangle) | $(($_.GetSupportedPatterns() | ForEach-Object { $_.ProgrammaticName }) -join ',')"
 }
 $r=New-Object Snapshot+RECT
 [Snapshot]::GetWindowRect($h,[ref]$r) | Out-Null
 if ($r.right -le $r.left -or $r.bottom -le $r.top) {return}
 $bmp=[Drawing.Bitmap]::new([int]($r.right-$r.left),[int]($r.bottom-$r.top))
 $g=[Drawing.Graphics]::FromImage($bmp); $dc=$g.GetHdc()
 [Snapshot]::PrintWindow($h,$dc,2) | Out-Null
 $g.ReleaseHdc($dc);$bmp.Save("$PWD\shots\$name.png",[Drawing.Imaging.ImageFormat]::Png)
 $g.Dispose();$bmp.Dispose()
}
Get-ChildItem Registry::HKEY_CLASSES_ROOT | Where-Object {$_.PSChildName -match 'sota|catconnect|happ'} | ForEach-Object {Write-Host $_.PSChildName}
Start-Process "$env:ProgramFiles\SotaConnect\SotaVPN.exe"
Start-Process "$env:ProgramFiles\FlyFrogLLC\Happ\Happ.exe"
Start-Sleep 9
State SotaVPN
State Happ
Get-Process | Where-Object {$_.Name -match '^Happ|^Sota|^kitten'} | Format-Table Name,MainWindowTitle,MainWindowHandle
