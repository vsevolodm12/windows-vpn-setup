# Only public vendor downloads on an ephemeral runner. No account data or VPN connections.
$ErrorActionPreference = 'Stop'
$root = Join-Path $env:RUNNER_TEMP 'vendor'
New-Item $root -ItemType Directory -Force | Out-Null
function Get-VerifiedInstaller($name, $url, $hash, $signer) {
    $out = Join-Path $root "$name.exe"
    curl.exe --retry 2 -fsSL --proto '=https' --max-time 180 -o $out $url
    if ($LASTEXITCODE -or (Get-FileHash $out).Hash -ne $hash) { throw "Bad download: $name" }
    $signature = Get-AuthenticodeSignature $out
    Write-Host "$name $($signature.Status) $($signature.SignerCertificate.Subject)"
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.GetNameInfo('SimpleName',$false) -ne $signer) { throw "Unexpected signature: $name" }
}
Get-VerifiedInstaller 'Happ' 'https://github.com/Happ-proxy/happ-desktop/releases/download/4.8.17/setup-Happ.x64.exe' '60d8a3139d58231d4450156df4b4fc8f89dc218da0befefab55fac62ffa7ec8d' 'Flyfrog LLC'
Get-VerifiedInstaller 'Sota' 'https://github.com/sotavpn/sotavpn-app/releases/download/v1.9.8/sota-connect-windows-x64-setup.exe' 'f7b49f6eeb090bc3b8db2865440685633bf26d23bcb6802fa7169e25b1310ab0' 'Cat Connect Oy'
foreach ($app in 'Happ','Sota') {
    $p = Start-Process "$root\$app.exe" -ArgumentList "/SP- /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /RESTARTEXITCODE=3010 /NOFORCECLOSEAPPLICATIONS /LOG=`"$root\$app.log`"" -Wait -PassThru
    Write-Host "$app exit $($p.ExitCode)"
    if ($p.ExitCode -notin 0,3010) { Get-Content "$root\$app.log" -Tail 18; throw "Installation failed" }
}
Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*' |
    Where-Object { $_.DisplayName -match '^(Happ|Sota)' } | Format-List PSChildName,DisplayName,DisplayVersion,InstallLocation,DisplayIcon
Get-Item -Path 'Registry::HKEY_CLASSES_ROOT\happ\shell\open\command' -ErrorAction Continue
foreach ($dir in 'FlyFrogLLC\Happ','SotaConnect') {
    Get-ChildItem "$env:ProgramFiles\$dir" -Filter '*.exe' -ErrorAction Continue | Select-Object Name,VersionInfo
}
