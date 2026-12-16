if ($env:GITHUB_ACTIONS -ne 'true') {throw 'Isolated CI only'}
$ErrorActionPreference = 'Stop'
Get-AppxPackage -Name OpenAI.Codex | Select-Object Version,SignatureKind,Status | Format-List
$lines = & "$PSScriptRoot\..\open-chatgpt.ps1"
$lines
if (!($lines -match '^open=')) {
    Get-Process -Name ChatGPT -ErrorAction SilentlyContinue | Select-Object Id,Responding,MainWindowHandle,MainWindowTitle
    Get-WinEvent -FilterHashtable @{LogName='Application';StartTime=(Get-Date).AddMinutes(-4);Level=2} -ErrorAction SilentlyContinue | Where-Object { $_.Message -match 'ChatGPT.exe|OpenAI.Codex' } | Select-Object -First 2 -ExpandProperty Message
    throw 'No responsive ChatGPT window'
}
Start-Sleep -Seconds 4
. "$PSScriptRoot\controls.ps1"
State ChatGPT
if (!(Test-Path 'shots\ChatGPT.png')) { throw 'No ChatGPT screenshot' }
