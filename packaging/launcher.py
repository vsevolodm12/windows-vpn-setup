"""Generate public release bootstrap and (optionally) a separate encrypted personal command."""
from pathlib import Path
import argparse
import hashlib
import re
import os

def main():
    os.umask(0o077)
    cli=argparse.ArgumentParser()
    cli.add_argument("--version",required=True)
    cli.add_argument("--exe",type=Path,required=True)
    cli.add_argument("--public",type=Path,required=True)
    cli.add_argument("--sealed",type=Path)
    cli.add_argument("--personal",type=Path)
    o=cli.parse_args()
    if not re.fullmatch("v[0-9.]+",o.version):
        cli.error("Invalid version")
    sha=hashlib.sha256(o.exe.read_bytes()).hexdigest()
    url="https://github.com/vsevolodm12/windows-vpn-setup/releases/download/"+o.version+"/Start-VPN.exe"
    o.public.mkdir(parents=True,exist_ok=True)
    cmd = r'''@echo off
setlocal EnableExtensions DisableDelayedExpansion
title Happ + Sota + ChatGPT
set "APP=%TEMP%\Start-VPN-%RANDOM%-%RANDOM%.exe"
echo Downloading Windows setup...
"%SystemRoot%\System32\curl.exe" --proto "=https" -fsSL --retry 2 --connect-timeout 20 --max-time 240 -o "%APP%" "__URL__"
if errorlevel 1 goto failed
"%SystemRoot%\System32\certutil.exe" -hashfile "%APP%" SHA256 | "%SystemRoot%\System32\findstr.exe" /i /x "__SHA__" >nul
if errorlevel 1 goto failed
"%APP%"
set "RESULT=%ERRORLEVEL%"
del /q "%APP%" >nul 2>nul
exit /b %RESULT%
:failed
echo Could not download or verify setup. Use the offline installer.
pause
exit /b 1
'''
    with (o.public/"Install-Happ-Sota.cmd").open("w",encoding="ascii",newline="\r\n") as f:
        f.write(cmd.replace("__URL__",url).replace("__SHA__",sha))
    if o.sealed:
        if not o.personal or o.personal.resolve().is_relative_to(o.public.resolve()) or o.personal.resolve().is_relative_to(Path(__file__).resolve().parents[1]):
            cli.error("Keep the personal command in a separate private folder")
        encrypted=o.sealed.read_text().strip()
        if not re.fullmatch("[a-zA-Z0-9_-]{64,5000}",encrypted):
            cli.error("Invalid protected profile data")
        # For an interactive cmd.exe window. The vault is encrypted, the PIN is never in the command.
        target=r'"%TEMP%\Start-VPN-'+sha[:14]+'.exe"'
        cmd=(f'"%SystemRoot%\\System32\\curl.exe" --proto "=https" -fsSL --retry 2 --connect-timeout 20 --max-time 240 -o {target} "{url}"'
             f' && "%SystemRoot%\\System32\\certutil.exe" -hashfile {target} SHA256 | "%SystemRoot%\\System32\\findstr.exe" /i /x "{sha}" >nul'
             f' && {target} --profiles {encrypted}')
        assert len(cmd)<7800
        o.personal.write_text(cmd+"\r\n",encoding="ascii")
if __name__=="__main__":
    main()
