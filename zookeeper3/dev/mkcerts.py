#!/usr/bin/env python3
"""Write a local CA and leaf certs for a single-node kit Compose stack.

Leaves are signed by one CA stored as ca-trust.crt. SANs are DNS:localhost
and IP:127.0.0.1. Existing leaves are left in place so a second up.sh does
not rotate certs out from under a data directory.

Each argument is: name,cn,pkcs8|pkcs1[,pem]
  pkcs8  PEM type PRIVATE KEY
  pkcs1  PEM type RSA PRIVATE KEY
  pem    also write name.pem as the certificate followed by the key
"""

import os
import subprocess
import sys
import tempfile
from pathlib import Path


def run(args, **kwargs):
    subprocess.run(args, check=True, **kwargs)


def write_leaf(dest: Path, ca_crt: Path, ca_key: Path, name: str, cn: str, pkcs8: bool, pem: bool):
    crt = dest / f"{name}.crt"
    key = dest / f"{name}.key"
    if crt.is_file() and key.is_file():
        return
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        csr = tmp / "leaf.csr"
        raw = tmp / "leaf.key"
        ext = tmp / "leaf.ext"
        ext.write_text(
            "basicConstraints=CA:FALSE\n"
            "keyUsage=digitalSignature,keyEncipherment\n"
            "subjectAltName=DNS:localhost,IP:127.0.0.1\n"
        )
        run(
            [
                "openssl", "req", "-newkey", "rsa:2048", "-nodes",
                "-keyout", str(raw), "-out", str(csr),
                "-subj", f"/CN={cn}",
            ],
            stdout=subprocess.DEVNULL,
        )
        run(
            [
                "openssl", "x509", "-req", "-in", str(csr),
                "-CA", str(ca_crt), "-CAkey", str(ca_key),
                "-CAcreateserial", "-CAserial", str(tmp / "ca.srl"),
                "-out", str(crt), "-days", "825",
                "-extfile", str(ext),
            ],
            stdout=subprocess.DEVNULL,
        )
        if pkcs8:
            run(
                [
                    "openssl", "pkcs8", "-topk8", "-nocrypt",
                    "-in", str(raw), "-out", str(key),
                ],
                stdout=subprocess.DEVNULL,
            )
        else:
            key.write_bytes(raw.read_bytes())
    os.chmod(crt, 0o644)
    os.chmod(key, 0o600)
    if pem:
        bundle = dest / f"{name}.pem"
        text = crt.read_text()
        if not text.endswith("\n"):
            text += "\n"
        text += key.read_text()
        if not text.endswith("\n"):
            text += "\n"
        bundle.write_text(text)
        os.chmod(bundle, 0o600)


def ensure_ca(dest: Path):
    crt = dest / "ca-trust.crt"
    key = dest / "ca.key"
    if crt.is_file() and key.is_file():
        return crt, key
    dest.mkdir(parents=True, exist_ok=True)
    run(
        [
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
            "-keyout", str(key), "-out", str(crt), "-days", "825",
            "-subj", "/CN=kive-dev-ca",
        ],
        stdout=subprocess.DEVNULL,
    )
    os.chmod(crt, 0o644)
    os.chmod(key, 0o600)
    return crt, key


def main():
    if len(sys.argv) < 3:
        print("usage: mkcerts.py <dest> name,cn,pkcs8|pkcs1[,pem] ...", file=sys.stderr)
        return 2
    dest = Path(sys.argv[1])
    dest.mkdir(parents=True, exist_ok=True)
    ca_crt, ca_key = ensure_ca(dest)
    for spec in sys.argv[2:]:
        parts = spec.split(",")
        if len(parts) < 3:
            print(f"bad leaf spec {spec!r}", file=sys.stderr)
            return 2
        name, cn, kind = parts[0], parts[1], parts[2]
        if kind not in ("pkcs8", "pkcs1"):
            print(f"bad key type {kind!r}", file=sys.stderr)
            return 2
        write_leaf(dest, ca_crt, ca_key, name, cn, kind == "pkcs8", "pem" in parts[3:])
    return 0


if __name__ == "__main__":
    sys.exit(main())
