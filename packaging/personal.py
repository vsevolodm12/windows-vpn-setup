"""Private builds only. The portable EXE itself grants access. Never publish it."""
import argparse
import json
import os
from pathlib import Path
import secrets
from urllib.parse import urlsplit
from uuid import UUID

from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from bundle import package


def envelope(sota, url):
    if str(UUID(sota)).lower() != sota.lower() or not url.startswith("https://") or not urlsplit(url).hostname or any(c in url for c in ' "\\\n\r\t'):
        raise ValueError("Invalid local credentials")
    data = {"sota": sota, "happ": [{"url":url,"verified":True,"warsaw":False}]}
    key, nonce = secrets.token_bytes(32), secrets.token_bytes(12)
    header = b"VPN2"
    payload = json.dumps(data, separators=(",",":")).encode()
    return header + key + nonce + AESGCM(key).encrypt(nonce, payload, header)


if __name__ == "__main__":
    os.umask(0o077)
    cli=argparse.ArgumentParser()
    for arg in ("stub", "assets", "private", "out"):
        cli.add_argument("--"+arg, required=True, type=Path)
    opt=cli.parse_args()
    repo=Path(__file__).resolve().parents[1]
    if opt.private.resolve().is_relative_to(repo) or opt.out.resolve().is_relative_to(repo):
        cli.error("Use a private working directory outside the repository")
    s=(opt.private/"sota").read_text().strip()
    u=(opt.private/"subscription").read_text().strip()
    opt.out.mkdir(mode=0o700,parents=True,exist_ok=True)
    package(opt.stub,opt.assets,opt.out/"Start-VPN-ChatGPT.exe",envelope(s,u),b"Windows-VPN-Setup/2")
