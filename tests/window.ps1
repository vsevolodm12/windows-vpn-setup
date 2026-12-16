if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated CI only'}
$ErrorActionPreference = 'Stop'
Get-AppxPackage -Name OpenAI.Codex | Select-Object Version,SignatureKind,Status | Format-List
$exe = Join-Path $PWD 'Open-ChatGPT.exe'
Get-FileHash $exe | Format-List
$proc = Start-Process -FilePath $exe -PassThru -NoNewWindow
if (!$proc.WaitForExit(110000) -or $proc.ExitCode -ne 0) {
    Get-Process -Name ChatGPT -ErrorAction SilentlyContinue | Select-Object Id,Responding,MainWindowHandle,MainWindowTitle
    Get-WinEvent -FilterHashtable @{LogName='Application';StartTime=(Get-Date).AddMinutes(-4);Level=2} -ErrorAction SilentlyContinue | Where-Object { $_.Message -match 'ChatGPT.exe|OpenAI.Codex' } | Select-Object -First 2 -ExpandProperty Message
    throw 'No responsive ChatGPT window'
}
Start-Sleep -Seconds 4
. "$PSScriptRoot\controls.ps1"
State ChatGPT
if (!(Test-Path 'shots\ChatGPT.png')) { throw 'No ChatGPT screenshot' }
$lines = & "$PSScriptRoot\..\open-chatgpt.ps1"
$lines
if (!($lines -match '^open=existing$')) {throw 'Already open window was not found'}
