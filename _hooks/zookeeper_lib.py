#!/usr/bin/env python3
"""Shared ZooKeeper helpers for kive job hooks."""

from __future__ import annotations

import os
import socket
import ssl

import kive
from kive import get_kv_value


def job() -> str:
    return kive.job_name()


def log(message: str) -> None:
    print(f"[{job()}] {message}", flush=True)


def leader_ip() -> str:
    """First worker by catalog position (server.1 / bootstrap node)."""
    return get_kv_value(f"kive/job/{job()}", "worker_0").strip()


def zookeeper_workers() -> list[str]:
    return [
        ip.strip()
        for ip in get_kv_value(f"kive/job/{job()}", "workers").split(",")
        if ip.strip()
    ]


def standalone() -> bool:
    """True only for bucket.jobs.conf standalone("true"). Empty stays an ensemble."""
    try:
        value = (get_kv_value(f"vars/bucket/job/{job()}", "standalone") or "").strip().lower()
    except Exception:  # noqa: BLE001
        value = ""
    if value == "":
        return False
    if value == "true":
        return True
    raise RuntimeError(f"standalone {value!r} is invalid (want true or empty)")


def assert_layout(workers: list[str] | None = None) -> list[str]:
    """standalone("true") is one worker. An ensemble is at least three."""
    workers = workers if workers is not None else zookeeper_workers()
    if standalone():
        if len(workers) != 1:
            raise RuntimeError(
                f"{job()} standalone allows one worker, got {len(workers)}"
            )
        return workers
    if len(workers) < 3:
        raise RuntimeError(f"{job()} needs at least 3 workers, got {workers}")
    return workers


def client_port() -> int:
    return int(get_kv_value("kive/bucket", f"{job()}_port_client"))


def default_cert_paths(name: str = "quorum") -> tuple[str, str, str]:
    cert_dir = os.path.join(os.path.dirname(__file__), "certs")
    return (
        os.path.join(cert_dir, f"{name}.crt"),
        os.path.join(cert_dir, f"{name}.key"),
        os.path.join(cert_dir, "ca-trust.crt"),
    )


def _ssl_context(cert: str, key: str, ca: str) -> ssl.SSLContext:
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    # Prefer TLS 1.2+; macOS system Python (LibreSSL) often lacks TLS 1.3.
    if hasattr(ssl, "TLSVersion"):
        ctx.minimum_version = ssl.TLSVersion.TLSv1_2
        if hasattr(ssl.TLSVersion, "TLSv1_3"):
            try:
                ctx.maximum_version = ssl.TLSVersion.TLSv1_3
            except ValueError:
                pass
    ctx.load_cert_chain(cert, key)
    ctx.load_verify_locations(ca)
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_REQUIRED
    return ctx


def fetch_four_letter_word(
    host: str,
    port: int,
    command: bytes,
    timeout: float = 5,
    *,
    cert: str | None = None,
    key: str | None = None,
    ca: str | None = None,
) -> str | None:
    if cert is None or key is None or ca is None:
        cert, key, ca = default_cert_paths()
    ctx = _ssl_context(cert, key, ca)
    try:
        with socket.create_connection((host, port), timeout=timeout) as sock:
            with ctx.wrap_socket(sock, server_hostname=host) as ssock:
                ssock.sendall(command)
                chunks: list[bytes] = []
                while True:
                    part = ssock.recv(8192)
                    if not part:
                        break
                    chunks.append(part)
                return b"".join(chunks).decode(errors="replace")
    except OSError:
        return None


def is_four_letter_word_error(raw: str) -> bool:
    return "is not executed because it is not in the whitelist" in raw


def fetch_srvr(
    host: str,
    port: int,
    timeout: float = 5,
    *,
    cert: str | None = None,
    key: str | None = None,
    ca: str | None = None,
) -> str | None:
    return fetch_four_letter_word(
        host,
        port,
        b"srvr",
        timeout=timeout,
        cert=cert,
        key=key,
        ca=ca,
    )


def node_mode(stat: str) -> str | None:
    return parse_stat(stat).get("Mode")


def parse_stat(stat: str) -> dict[str, str]:
    fields: dict[str, str] = {}
    for line in stat.splitlines():
        if ":" not in line:
            continue
        key, _, value = line.partition(":")
        fields[key.strip()] = value.strip()
    return fields


def server_label(host: str, workers: list[str]) -> str:
    try:
        return f"server.{workers.index(host) + 1}"
    except ValueError:
        return host


def node_endpoint(
    host: str,
    workers: list[str],
    port: int,
    stat: dict[str, str] | None = None,
) -> str:
    label = server_label(host, workers)
    mode = (stat or {}).get("Mode") or "?"
    zxid = (stat or {}).get("Zxid")
    parts = [f"{label} ({host}:{port}) state={mode}"]
    if zxid:
        parts.append(f"zxid={zxid}")
    return " ".join(parts)


def fetch_node_stat(
    host: str,
    port: int | None = None,
    timeout: float = 5,
    *,
    cert: str | None = None,
    key: str | None = None,
    ca: str | None = None,
) -> dict[str, str] | None:
    port = port if port is not None else client_port()
    raw = fetch_srvr(
        host,
        port,
        timeout=timeout,
        cert=cert,
        key=key,
        ca=ca,
    )
    if raw is None or is_four_letter_word_error(raw):
        return None
    fields = parse_stat(raw)
    if "Mode" not in fields:
        return None
    return fields


def active_leader_ip(
    workers: list[str] | None = None, port: int | None = None
) -> str | None:
    """ZooKeeper leader IP, or None if the ensemble is unreachable."""
    workers = workers if workers is not None else zookeeper_workers()
    port = port if port is not None else client_port()
    for host in workers:
        stat = fetch_srvr(host, port)
        if stat and (node_mode(stat) or "").lower() == "leader":
            return host
    return None


def is_cluster_running(workers: list[str] | None = None, port: int | None = None) -> bool:
    return active_leader_ip(workers, port) is not None


_READY_MODES = frozenset({"leader", "follower", "observer", "standalone"})


def assert_local_node_healthy(timeout: float = 5) -> str:
    """Fetch this allocation's Mode via TLS 4lw; raise if missing or unexpected.

    Mode ``looking`` means the process is up but still electing — not ready.
    First deploy must start all members together (``max_concurrent_starts: 0``)
    or a lone node stays LOOKING forever and health never passes.
    """
    worker_ip = (kive.allocation_ip() or "").strip()
    if not worker_ip:
        raise RuntimeError("ALLOCATION_IP is not set")

    port = client_port()
    raw = fetch_srvr(worker_ip, port, timeout=timeout)
    if raw is None:
        raise RuntimeError(
            f"{worker_ip}: zookeeper srvr unreachable on port {port} (TLS)"
        )
    if is_four_letter_word_error(raw):
        raise RuntimeError(f"{worker_ip}: zookeeper srvr rejected: {raw.strip()[:200]}")

    fields = parse_stat(raw)
    mode = (fields.get("Mode") or "").strip().lower()
    if not mode:
        raise RuntimeError(
            f"{worker_ip}: srvr response missing Mode "
            f"(still starting?): {raw.strip()[:200]!r}"
        )
    if mode == "looking":
        raise RuntimeError(
            f"{worker_ip}: Mode=looking (leader election in progress; "
            f"need peers for quorum)"
        )
    if mode not in _READY_MODES:
        raise RuntimeError(
            f"{worker_ip}: unexpected Mode={mode!r} (want leader/follower/standalone)"
        )
    return mode


def assert_ensemble_majority(timeout: float = 5) -> tuple[int, str | None]:
    """Require majority of nodes with Mode; for n>1 also require a leader.

    Returns (ready_count, leader_ip_or_none).
    """
    workers = zookeeper_workers()
    if not workers:
        raise RuntimeError(f"no workers in kive/job/{job()}")

    port = client_port()
    modes: dict[str, str] = {}
    for host in workers:
        fields = fetch_node_stat(host, port, timeout=timeout)
        if not fields:
            continue
        mode = (fields.get("Mode") or "").strip().lower()
        if mode in _READY_MODES:
            modes[host] = mode

    majority = len(workers) // 2 + 1
    if len(modes) < majority:
        raise RuntimeError(
            f"zookeeper quorum incomplete: {len(modes)}/{len(workers)} "
            f"with Mode (need {majority})"
        )

    leaders = [h for h, m in modes.items() if m == "leader"]
    if len(workers) == 1:
        return len(modes), leaders[0] if leaders else workers[0]
    if not leaders:
        raise RuntimeError("zookeeper ensemble has no leader")
    if len(leaders) > 1:
        raise RuntimeError(f"zookeeper ensemble reported multiple leaders: {leaders}")
    return len(modes), leaders[0]
