# The parent supplies one credential via the private stdin pipe. Never echo it.
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
# Desktop PowerShell must not inherit same-named PowerShell 7 modules.
$env:PSModulePath=$PSHOME+'\Modules'
Import-Module ($PSHOME+'\Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1') -ErrorAction Stop
$secret=[Console]::ReadLine()
$mode=$env:VPN_APP_KIND
$path=$env:VPN_APP_PATH
$expected = if ($mode -eq 'happ') {'Flyfrog LLC'} else {'Cat Connect Oy'}
$sig=Get-AuthenticodeSignature -LiteralPath $path
if ($sig.Status -ne 'Valid' -or $sig.SignerCertificate.GetNameInfo('SimpleName',$false) -ne $expected) {return 'untrusted'}
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
$name=[IO.Path]::GetFileNameWithoutExtension($path)
function OwnWindow {
 $p=Get-Process -Name $name -EA SilentlyContinue | Where-Object { $_.MainWindowHandle -ne [IntPtr]::Zero -and $_.Path -eq $path } | Select-Object -First 1
 if ($p) {return $p}
}
$p=OwnWindow
if (!$p) {
 Start-Process -FilePath $path -WorkingDirectory ([IO.Path]::GetDirectoryName($path))
 for ($i=0;$i -lt 80;$i++) {
  Start-Sleep -Milliseconds 400
  $p=OwnWindow
  if ($p -and $p.MainWindowHandle -ne [IntPtr]::Zero) {break}
 }
}
if (!$p -or $p.MainWindowHandle -eq [IntPtr]::Zero) {return 'no-window'}
Start-Sleep -Milliseconds 1800
$p=OwnWindow
if (!$p -or $p.MainWindowHandle -eq [IntPtr]::Zero) {return 'no-window'}
$h=$p.MainWindowHandle
$root=[Windows.Automation.AutomationElement]::FromHandle($h)
function SameWindow {
 $p.Refresh()
 return (!$p.HasExited -and $p.MainWindowHandle -eq $h -and $p.Path -eq $path -and $root.Current.ProcessId -eq $p.Id)
}
if (!(SameWindow)) {return 'no-window'}
