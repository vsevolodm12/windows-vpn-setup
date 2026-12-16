if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated CI only'}
Add-Type -AssemblyName System.Drawing,UIAutomationClient,UIAutomationTypes
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class Snapshot {
 [DllImport("user32.dll")] public static extern IntPtr FindWindowEx(IntPtr root,IntPtr other,string cls,string name);
 [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr h,int m,IntPtr w,IntPtr l);
 [DllImport("oleacc.dll")] public static extern int AccessibleObjectFromWindow(IntPtr h, uint obj, ref Guid iid, [MarshalAs(UnmanagedType.Interface)] out object a);
 public static void Access(IntPtr h){object a;var guid=new Guid("618736e0-3c3d-11cf-810c-00aa00389b71");Console.WriteLine(AccessibleObjectFromWindow(h,0xfffffffc,ref guid,out a));}
 public static void Click(IntPtr h,int x,int y){IntPtr l=(IntPtr)(x+(y<<16));SendMessage(h,512,IntPtr.Zero,l);SendMessage(h,513,(IntPtr)1,l);SendMessage(h,514,IntPtr.Zero,l);}
 public static void TypeText(IntPtr h,string text){foreach(char c in text)SendMessage(h,258,(IntPtr)c,(IntPtr)1);}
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
(Get-Item 'Registry::HKEY_CLASSES_ROOT\sota\shell\open\command').GetValue('')
Start-Process python.exe -ArgumentList 'tests/local_fixture.py'
Start-Process "$env:ProgramFiles\SotaConnect\SotaVPN.exe"
Start-Process "$env:ProgramFiles\FlyFrogLLC\Happ\Happ.exe"
Start-Sleep 8
$h=(Get-Process SotaVPN | Where-Object MainWindowHandle | Select-Object -First 1).MainWindowHandle
$root=[Windows.Automation.AutomationElement]::FromHandle($h)
$v=[IntPtr]$root.FindFirst([Windows.Automation.TreeScope]::Children,[Windows.Automation.Condition]::TrueCondition).Current.NativeWindowHandle
Write-Host "flutter child $v"
[Snapshot]::Access($v)
$main=[Windows.Automation.AutomationElement]::FromHandle((Get-Process Happ | Where-Object MainWindowHandle | Select-Object -First 1).MainWindowHandle)
$all=$main.FindAll([Windows.Automation.TreeScope]::Subtree,[Windows.Automation.Condition]::TrueCondition)
$edit=$all | Where-Object {$_.Current.AutomationId -like '*.StartDialog.TextField*'} | Select-Object -First 1
$button=$all | Where-Object {$_.Current.AutomationId -like '*.StartDialog.Button*'} | Select-Object -First 1
$value=$edit.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern)
$value.SetValue('http://127.0.0.1:39733/demo')
Start-Sleep 1
Write-Host "testresult set $($value.Current.Value) enabled $($button.Current.IsEnabled)"
if ($button.Current.IsEnabled) {$button.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()}
Start-Sleep 1
if ($v) {
 [Snapshot]::Click($v,80,219)
 Start-Sleep 1
 [Snapshot]::TypeText($v,'11111111-2222-4333-8444-555555555555')
}
State SotaVPN
State Happ
$hh="$env:ProgramFiles\FlyFrogLLC\Happ\Happ.exe"
function Report {
 Get-NetAdapter | Where-Object {$_.Name -match 'Happ|Tun|vpn|xray'} | ForEach-Object { Write-Host "testresult adapter $($_.Name) $($_.Status)" }
 Write-Host "testresult processes: $((Get-Process happ*,xray*,sing-box* -EA SilentlyContinue).Name -join ',')"
 Get-Content "$env:LOCALAPPDATA\Happ\logs\subscription_log.txt" -Tail 10 -EA SilentlyContinue | ForEach-Object { Write-Host "testresult log $_" }
}
Report
Start-Process $hh -ArgumentList 'happ://connect'
Start-Sleep 8
Report
Move-Item shots/Happ.png shots/Happ1.png
State Happ
Start-Process $hh -ArgumentList 'happ://disconnect'
Start-Sleep 3
Write-Host "Imported $(Test-Path imported.ok)"
Get-ChildItem "$env:APPDATA","$env:LOCALAPPDATA" -Filter '*Happ*' | Select-Object FullName
Get-ChildItem "$env:APPDATA","$env:LOCALAPPDATA" -Recurse -Filter '*subscription*' -ErrorAction SilentlyContinue | Where-Object {$_.FullName -match 'Happ'} | ForEach-Object {Write-Host $_.FullName}
Write-Host "testresult Sota signed: $((Get-AuthenticodeSignature "$env:ProgramFiles\SotaConnect\SotaVPN.exe").Status) Happ signed: $((Get-AuthenticodeSignature "$env:ProgramFiles\FlyFrogLLC\Happ\Happ.exe").Status)"
foreach($f in $hh,"$env:ProgramFiles\SotaConnect\SotaVPN.exe"){Write-Host "testresult signer $((Get-AuthenticodeSignature $f).SignerCertificate.GetNameInfo('SimpleName',$false))"}
exit 0
