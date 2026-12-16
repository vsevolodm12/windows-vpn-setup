$ErrorActionPreference = 'Stop'
$root = Join-Path $env:RUNNER_TEMP 'vendor'
New-Item $root -ItemType Directory -Force | Out-Null
function Get-VerifiedInstaller($name, $url, $hash, $signer) {
    $out = Join-Path $root $name
    curl.exe --retry 2 -fsSL --proto '=https' --max-time 180 -o $out $url
    if ($LASTEXITCODE -or (Get-FileHash $out).Hash -ne $hash) { throw "Bad download: $name" }
    $signature = Get-AuthenticodeSignature $out
    Write-Host "$name $($signature.Status) $($signature.SignerCertificate.Subject)"
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.GetNameInfo('SimpleName',$false) -ne $signer) { throw "Unexpected signature: $name" }
}
Get-VerifiedInstaller 'setup-Happ.x64.exe' 'https://github.com/Happ-proxy/happ-desktop/releases/download/4.8.17/setup-Happ.x64.exe' '60d8a3139d58231d4450156df4b4fc8f89dc218da0befefab55fac62ffa7ec8d' 'Flyfrog LLC'
Get-VerifiedInstaller 'setup-Happ.arm64.exe' 'https://github.com/Happ-proxy/happ-desktop/releases/download/4.8.17/setup-Happ.arm64.exe' '5d749f3b502b439e10bc843d4474c5d9aca88970e0b3c2a20b1c6bda4ea718c3' 'Flyfrog LLC'
Get-VerifiedInstaller 'sota-connect-windows-x64-setup.exe' 'https://github.com/sotavpn/sotavpn-app/releases/download/v1.9.8/sota-connect-windows-x64-setup.exe' 'f7b49f6eeb090bc3b8db2865440685633bf26d23bcb6802fa7169e25b1310ab0' 'Cat Connect Oy'
Get-VerifiedInstaller 'vc_redist.x64.exe' 'https://download.visualstudio.microsoft.com/download/pr/c5d455ba-0384-409f-a5c4-c8faba4b0205/7ACA0477C32519E54D888102ECF02495C8C05F83D61858A73BF75958DDC29835/VC_redist.x64.exe' '7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835' 'Microsoft Corporation'
$env:SMOKE_FILE = Join-Path $env:RUNNER_TEMP 'offline.zip'
Compress-Archive -Path "$root\*.exe" -DestinationPath $env:SMOKE_FILE -CompressionLevel NoCompression
$env:SMOKE_VENDOR = '1'
go test -count=1 -v -run '^TestNativeInstall$' .
if ($LASTEXITCODE) { throw "Install test failed" }
