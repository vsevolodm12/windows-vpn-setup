"""Append an authenticated encrypted vault and four verified installers to a local Windows build."""
import argparse
from base64 import urlsafe_b64encode
import hashlib
import json
from pathlib import Path
import os
import secrets
import shutil
import zipfile

from cryptography.hazmat.primitives.ciphers.aead import AESGCM

FILES = {
    "setup-Happ.x64.exe": "60d8a3139d58231d4450156df4b4fc8f89dc218da0befefab55fac62ffa7ec8d",
    "setup-Happ.arm64.exe": "5d749f3b502b439e10bc843d4474c5d9aca88970e0b3c2a20b1c6bda4ea718c3",
    "sota-connect-windows-x64-setup.exe": "f7b49f6eeb090bc3b8db2865440685633bf26d23bcb6802fa7169e25b1310ab0",
    "vc_redist.x64.exe": "7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835",
}
def checksum(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()

def seal(data, pin):
    salt, nonce = secrets.token_bytes(16), secrets.token_bytes(12)
    header = b"VPN1" + salt
    key = hashlib.pbkdf2_hmac("sha256", pin.replace("-", "").encode("ascii"), salt, 600000)
    return header + nonce + AESGCM(key).encrypt(nonce, data, header)

def package(stub, assets, dest, vault, marker=b"Windows-VPN-Setup/1"):
    for name, digest in FILES.items():
        if checksum(assets / name) != digest:
            raise ValueError(f"{name}: unexpected SHA-256")
    with dest.open("xb") as f, stub.open("rb") as src:
        shutil.copyfileobj(src, f)
        with zipfile.ZipFile(f, mode="w", compression=zipfile.ZIP_STORED) as z:
            z.comment = marker
            for name in FILES:
                z.write(assets / name, name)
            z.writestr("Profiles.dat", vault)
    with zipfile.ZipFile(dest) as z:
        if z.testzip() is not None or len(z.namelist()) != len(FILES)+1:
            raise ValueError("integrity check failed")

def main():
    os.umask(0o077)
    cli = argparse.ArgumentParser()
    for name in ("stub", "assets", "private", "out"):
        cli.add_argument("--"+name, type=Path, required=True)
    opt = cli.parse_args()
    secret = opt.private.resolve()
    repo = Path(__file__).resolve().parents[1]
    if secret.is_relative_to(repo) or opt.out.resolve().is_relative_to(repo):
        cli.error("Use a private working directory outside the repository")
    opt.out.mkdir(mode=0o700,parents=True,exist_ok=True)
    profiles = json.loads((secret/"subs.json").read_bytes())
    raw = json.dumps({"sota": (secret/"sota").read_text().strip(),"happ":profiles},separators=(",",":")).encode()
    pin = "-".join("".join(secrets.choice("0123456789") for _ in range(5)) for _ in range(4))
    vault = seal(raw,pin)
    package(opt.stub,opt.assets,opt.out/"Start-VPN-ChatGPT.exe",vault)
    with (opt.out/"Code.txt").open("x",encoding="ascii") as f:
        f.write(pin+"\n")
    with (secret/"sealed.b64").open("w",encoding="ascii") as f:
        f.write(urlsafe_b64encode(vault).decode("ascii").rstrip("="))
    print("Encrypted package verified. Profile count:", len(profiles))

if __name__=="__main__":
    main()
