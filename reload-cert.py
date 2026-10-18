#!/usr/bin/env python3
"""Wait until the local TLS client port presents certs/quorum.crt.

Workers do not have the openssl CLI. Python is already there for the kive runner.
"""

from __future__ import annotations

import hashlib
import os
import socket
import ssl
import sys
import time
from pathlib import Path


def main() -> int:
    port = int(os.environ["PORT"])
    want = hashlib.sha256(
        ssl.PEM_cert_to_DER_cert(Path("certs/quorum.crt").read_text())
    ).hexdigest()
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_REQUIRED
    ctx.load_verify_locations("certs/ca-trust.crt")
    ctx.load_cert_chain("certs/quorum.crt", "certs/quorum.key")
    for _ in range(30):
        try:
            raw = socket.create_connection(("127.0.0.1", port), 2)
            with ctx.wrap_socket(raw, server_hostname="127.0.0.1") as ss:
                got = hashlib.sha256(ss.getpeercert(True)).hexdigest()
            if got == want:
                print("reload: zookeeper presents the new quorum certificate")
                return 0
        except OSError:
            pass
        time.sleep(1)
    sys.stderr.write("reload: zookeeper certificate does not match ./certs/quorum.crt\n")
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
