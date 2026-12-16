"""Public download and interactive cmd.exe syntax tests. No real encrypted profiles."""
import base64
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile

def check_menu(path,personal):
    result = subprocess.run(["cmd.exe","/d","/c",str(path)],input=b"0\r\n",stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=160)
    text = result.stdout.decode("utf-8","replace")
    if result.returncode or "Happ   +   Sota Connect" not in text or ("Только открыть ключи" in text)!=personal:
        raise RuntimeError("Unexpected console result: "+text[:550])
    print("Menu and exit verified, profiles option:",personal)

def main():
    if os.environ.get("GITHUB_ACTIONS")!="true":
        raise RuntimeError("Only run on isolated Windows CI")
    with tempfile.TemporaryDirectory() as tmp:
        d=Path(tmp)
        for name,expected in {
            "Start-VPN.exe":"56f4ec2922b85b1028f179935d543122d3e8f788799cccd020ec79b2f4fc2313",
            "Install-Happ-Sota.cmd":"1e0bb8987e1b925af76c30b4a1369efa0f7fd119bcde239691b5b763b4c33c13"
        }.items():
            subprocess.run(["curl.exe","--retry","2","-fsSL","--proto","=https","-o",str(d/name),"https://github.com/vsevolodm12/windows-vpn-setup/releases/download/v2026.12.16/"+name],check=True)
            if hashlib.sha256((d/name).read_bytes()).hexdigest()!=expected:
                raise RuntimeError("Release asset mismatch")
        fixture=d/"input.b64"
        fixture.write_bytes(base64.urlsafe_b64encode(bytes(540)).rstrip(b'='))
        personal=d/"test.cmd"
        subprocess.run([sys.executable,"packaging/launcher.py","--version","v2026.12.16","--exe",str(d/"Start-VPN.exe"),"--public",str(d/"public"),"--sealed",str(fixture),"--personal",str(personal)],check=True)
        if (d/"public"/"Install-Happ-Sota.cmd").read_bytes()!=(d/"Install-Happ-Sota.cmd").read_bytes():
            raise RuntimeError("Launcher mismatch")
        check_menu(d/"Install-Happ-Sota.cmd",False)
        check_menu(personal,True)
if __name__=="__main__":
    main()
