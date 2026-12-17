# zookeeper

Apache ZooKeeper 3.9 ensemble with TLS-only client and quorum ports. Suitable as Patroni's DCS.

**Version:** 1.3.3

Image: `<image_registry>/zookeeper:3.9.5-golden2` (runs as uid/gid 1000).
`latest` is published as a convenience alias but is not used for deployment.
Images are published by the zi3a7k image_factory bucket and also to GHCR on
pushes to `main` / `v*` tags. Set `image_registry` in `workspace/bucket.conf`
(this workspace uses `192.168.1.195:30000/kive`); when unset, kube.yml defaults
to `ghcr.io/kive-sh`.

```bash
podman pull ghcr.io/kive-sh/zookeeper:3.9.5-golden2
```

## Documentation

- [zookeeper3/docs/hooks.md](zookeeper3/docs/hooks.md)
- [zookeeper3/docs/overrides.md](zookeeper3/docs/overrides.md)

## Use as a template

```bash
kive job create zookeeper --job-template=zookeeper3
# or clone under another job folder name:
kive job create zk --job-template=zookeeper3
```

Sources use `[[job_name]]` / `.bt` so ports, KV paths, selectors, and container
names follow the job folder name.

Label workers with the **job folder name** (default selector):

```text
worker {
  host("10.0.0.1");
  labels("zookeeper");
  memory("16 gb");
  cpu("12 ghz");
}
```

Use an **odd** number of nodes (3 recommended) for quorum. Prefer **dedicated
ZooKeeper workers** (do not co-locate with Postgres or Vault when possible).

## Role

```
zookeeper (deployment_seq 0)  →  postgres (deployment_seq 1)
```

Postgres declares a **job-only** demand on the ZooKeeper job named by
`[postgres16] zookeeper_job` in `bucket.jobs.conf` (default `zookeeper`;
`hook_plan_order` / `hook_wait_zookeeper`). That edge gives ZooKeeper a lower
`deployment_seq` so **`kive deploy`** finishes this job (including health_check)
before postgres starts. No marker hook is required on this job. ZooKeeper does
not name or depend on the Postgres job.

## Optimizations

When changing an optimization, update **this section** and the linked tables in
the same change.

| Area | What | Source / formula |
|------|------|------------------|
| **Memory budget** | Cgroup + JVM from RAM available to ZK `$M` | `[zookeeper] memory` in `bucket.jobs.conf` → KV `memory` (MB). OS/coroot are already excluded |
| **CPU budget** | CPU request millicores from kive reservation | `[zookeeper] cpu` → KV `cpu` (MHz) → `clamp(2, 262144, mhz)`. No CFS quota |
| **memory limit** | Hard cgroup ceil | `$M` (= KV `memory`) |
| **memory request** | Soft reserve | `min_memory_mb` |
| **JVM heap** | 50% of `$M` for heap; remainder Netty/native. `-Xms=-Xmx` so the heap does not resize. Cap is 4 GB even when `$M` is 8 GB, which bounds GC pauses; more memory does not grow the heap past that cap | `max(256, min(⌊$M/2⌋, 4096))` |
| **maxClientCnxns** | Scale sessions with available RAM | `clamp(60, 200, ⌊$M/32⌋)` |
| **CPU request** | Placement millicores (not a cap) | `clamp(2, 262144, cpu_mhz)` |
| **ulimits** | Avoid FD / process exhaustion | nofile/nproc 65536 |
| **restart / grace** | Survive host restarts; clean stop | Quadlet `Restart=always`, `init: true`, 30s grace; `make stop` uses `systemctl stop` |
| **AdminServer** | No unauthenticated `:8080` on host net | `admin.enableServer=false` |
| **Scrape** | Keep Prometheus `up` intact (RE2-safe) | Marker label skips `up` / `zookeeper_*`; no `(?!…)` |
| **plan_order** | Safe bootstrap / rolling | Fail-closed; leader last when upgrading |
| **Health** | Readiness: metrics HTTP + TLS `srvr` Mode (`tcp` probe). 3 or 5: majority + one leader in `hook_health_check`. One worker: Mode via `tcp` probe only | `health_check` + `hook_health_check` |
| **Quorum alert** | Works for 3+ odd sizes | `count(up==1) < floor(count(up)/2)+1` |
| **Image** | Golden registry image | `<image_registry>/zookeeper:3.9.5-golden2` |
| **Host requirements** | kive host profile v1 | **`kive worker setup`**; deploy checks `profile(1)`, `vm.swappiness` ≤ 1, overcommit **2** preferred |

**Recommended reservation** — `job zookeeper { memory(...) }` is the RAM **available to ZooKeeper**, not whole VM RAM (OS/coroot are already excluded). Both **memory** and **cpu** come from kive (`bucket.jobs.conf` → build → `kive/job/zookeeper/{memory,cpu}`). `cpu` is placement plus a CPU request in millicores; it is **not** a Podman CFS quota. Podman kube play does not apply `cpu-shares` from that request. Do not hardcode limits in kube.yml outside those KV values. This job does **not** subtract a host slice from `$M`.

`role("leader")` allows 1, 3, or 5 workers. One worker sets ZooKeeper `standaloneEnabled=true`. Readiness `tcp` expects Mode `standalone`/`leader`/`follower`/`observer`; plan order is that worker.

```text
job zookeeper {
  memory("1024 mb");    # available to ZK, not whole VM
  cpu("1200 mhz");
  role("leader");
  # optional dedicated txn-log disk, mounted at /data/logs
  # data_log_dir("/mnt/zk-txn");
}
```

`memory` must sit within manifesto bounds (`512 mb`–`8192 mb`). At `$M=1024`:
heap 512 MB, 512 MB left for Netty/direct/native inside the memory limit. At `$M=8192`
heap caps at 4 GB. Raising either value requires `kive build && kive deploy --jobs zookeeper` so templates re-render.

The heap is `SERVER_JVMFLAGS`, not `JVMFLAGS`, so `zkCli.sh` (used by `hook_replace_node`) does not reserve the server heap. `-XX:+ExitOnOutOfMemoryError` makes an out-of-heap JVM exit; `zkServer.sh` also runs `OnOutOfMemoryError=kill -9`. `server.N` comes from `allocation_index_by_host` (the same stable index as `ZOO_MY_ID`), not from the position in the workers list. A removed member no longer renumbers the survivors' server ids in a freshly rendered `zoo.cfg`. The first boot, before that map exists, still uses the workers list, which matches the indexes assigned on that boot.

## Resources

| Setting | Value |
|---------|-------|
| Selectors | `[[job_name]]` (job folder name) |
| Memory | min `512 mb`, max `8192 mb` |
| Image | `<image_registry>/zookeeper:3.9.5-golden2` |
| `max_concurrent_starts` | **0** (all new nodes at once — required for quorum) |
| `max_concurrent_restarts` | **1** (rolling; never restart a majority together) |
| `auto_update` | `false`. Podman auto-update restarts each host's unit on its own timer. That is not one node at a time, and restarting a majority at once loses quorum. Set `auto_update(true)` only on a lab bucket. |
| `min_allocations_count` | `role("leader", [1, 3, 5])` |

### Container

The `kube` block plays `kube.yml.tpl.bt` and pins resources
to `$M`. There is no CPU limit (no CFS quota).

Workers start this job with systemd via a Quadlet `.kube` file (`make start`
installs `/etc/containers/systemd/<bucket_id>-<job>.kube` and restarts
`<bucket_id>-<job>.service`). Podman must already be running on the worker.

| Setting | Value |
|---------|-------|
| memory limit | `$M` |
| memory request | `min_memory_mb` |
| CPU request | `clamp(2, 262144, cpu_mhz)` millicores |
| `SERVER_JVMFLAGS` `-Xms/-Xmx` | `max(256, min(⌊$M/2⌋, 4096))`, plus `-XX:+ExitOnOutOfMemoryError`. `zkCli` does not inherit this heap. |
| `ulimits` | nofile/nproc 65536 |
| restart | Quadlet `Restart=always` |
| `init` | `true` |
| stop grace | 30s; `make stop` uses `systemctl stop` |
| network | `hostNetwork` |

### Ensemble / security

| Setting | Value |
|---------|-------|
| Client | TLS-only `secureClientPort` (no cleartext `clientPort`) |
| Quorum | `sslQuorum=true`, `clientAuth=need` |
| AdminServer | `admin.enableServer=false` |
| Standalone / reconfig | `standaloneEnabled=true` for one allocation, otherwise `false`; `reconfigEnabled=true` |
| 4lw whitelist | `srvr,stat,mntr,ruok,conf` |
| Autopurge | retain 10 / every 1h |

## Host requirements

Run **`kive worker setup`** on workers after bucket init. Deploy checks the `host {}` block; `make start` does not tune the host.
`vm.overcommit_memory` is **host-wide** (affects every process on the VM).

Configure it in `workspace/bucket.conf` → `vars/bucket` (ZooKeeper and Postgres share the same keys):

```text
# Dedicated ensemble hosts (default if unset)
# vm_overcommit_memory("2");
# vm_overcommit_ratio("80");

# Shared VM (test/accept) — safer when co-locating with Postgres:
vm_overcommit_memory("0");
```

| Setting | Value | Why |
|---------|-------|-----|
| Container `ulimits` | nofile/nproc 65536 | Session + quorum FD headroom (`maxClientCnxns` from `$M`) |
| `vm.swappiness` | 1 | Prefer reclaim over swapping JVM / zk data pages |
| `vm.dirty_*_ratio` | bg 5 / dirty 20 | Smoother writeback under transaction log traffic |
| `vm.zone_reclaim_mode` | 0 | Avoid NUMA reclaim stalls |
| `vm.overcommit_memory` | `vars/bucket` `vm_overcommit_memory` (default **2**) | `2` dedicated; use **0** on shared test/accept VMs |
| `vm.overcommit_ratio` | `vars/bucket` `vm_overcommit_ratio` (default **80**) | Cap commit charge when mode is `2` |
| `fs.file-max` / `fs.aio-max-nr` | raised | Headroom for connections / async I/O |
| `net.core.somaxconn` / `tcp_max_syn_backlog` | 4096 | Listen backlog. Same value in every kit drop-in |
| `net.ipv4.tcp_retries2` | 5 | Drop a dead quorum peer in tens of seconds instead of the Linux default (~15 min). Host-wide. A slow but live connection can be reset under loss or high latency. Intentional. |
| `net.ipv4.tcp_tw_reuse` | 1 | Reuse `TIME_WAIT` sockets for new outbound connections |
| `tcp_keepalive_time` / `intvl` / `probes` | 60 / 10 / 6 | Host default for sockets that set `SO_KEEPALIVE` |
| Transparent Huge Pages | `never` | `kive-thp.service` from worker setup |
| `/etc/systemd/system/user@.service.d/99-kive-limits.conf` | nofile/nproc | Applied by **`kive worker setup`** |

**Not applied:** static hugepage reservation (JVM heap comes from kive `$M`).

Verify on a worker after deploy:

```bash
sysctl vm.swappiness vm.overcommit_memory vm.dirty_ratio net.ipv4.tcp_retries2 net.core.somaxconn
cat /sys/kernel/mm/transparent_hugepage/enabled
sudo podman exec "$(sudo podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" bash -c 'ulimit -n'
```

## Ports

| Port key | Use |
|----------|-----|
| `<job>_port_client` | TLS client (Patroni) |
| `<job>_port_follower` | Quorum follower |
| `<job>_port_election` | Leader election |
| `<job>_port_metrics` | Prometheus `/metrics` (HTTP) |

## TLS

| Cert | Notes |
|------|-------|
| `quorum` | PKCS#8; per-worker; used for client + quorum TLS |

Deploy stages `quorum.crt`, `quorum.key`, `quorum.pem` (cert followed by key), and `ca-trust.crt`. ZooKeeper reads `/conf/certs/quorum.pem` and `/conf/certs/ca-trust.crt`. `sslQuorumReloadCertFiles` and `client.certReload` re-read those paths when the files change. A deploy that changes only files under `certs/` runs `make reload`, which fixes ownership and waits until the client port presents `quorum.crt`. `make start` / `make restart` still restart the unit when anything else changes.

Hostname verification is off (CN-only certs); leave as follow-up if SANs are added.

## Hooks

| Hook | When | Description |
|------|------|-------------|
| `hook_plan_order` | pre_deploy, cli | Bootstrap vs rolling order (fail-closed) |
| `hook_health_check` | readiness | Ensemble majority + one leader (every allocation; local Mode is the `tcp` probe) |
| `hook_cluster_status` | CLI | Leader/followers via 4lw `srvr` |
| `hook_replace_node` | cli, pre_deploy, post_deploy | CLI sets `replace_node=requested`. The next deploy reconfigures one follower |
| `hook_test_replicate_check` | cli | Create one znode on the leader and `get` it from each follower |
| `hook_test_metrics_check` | cli | GET `/metrics` on every worker. The page must include `avg_latency`. The log line is `metrics ok` |

```bash
kive hooks hook_cluster_status zookeeper
kive hooks hook_plan_order zookeeper
kive hooks hook_test_replicate_check zookeeper
```

## Health check

Manifest probes + hook:

- HTTP GET `/metrics` on `<job>_port_metrics` (plain HTTP — safe to probe)
- readiness `tcp`: TLS `srvr` Mode on this node (`scheme("tls")` + `client_cert("quorum")` + `expect_re`)
- `hook_health_check`: ensemble majority + one leader (cluster formation; every allocation; skipped for single-node)
- Wait: 90 × 2s (180s, same as `kube start_sec`, so a slow reboot can pass `srvr` before readiness gives up)

Do **not** TCP-probe `<job>_port_client`: it is TLS-only. A bare TCP connect triggers Netty
`SslHandler` handshake failure and noisy `CertificateVerifier` / `zkServer is null` NPEs
(especially while the server is still starting — empty `[myid:]` in logs).

## Monitoring

| Asset | Location |
|-------|----------|
| Scrape | `scrape` block — HTTP `/metrics`; does **not** rename `up` |
| Alerts | `_prometheus/alerts/alerts.yaml.bt` |
| Runbooks | `_prometheus/runbooks/` |
| Dashboards | `_prometheus/dashboards/` — Observe chart pages (Markdown) and table plugins (JS) |

### Dashboards

Observe → Dashboards. Chart pages are Markdown (`*.md`, default window 15m); tables and the PromQL lib stay JS.

| Plugin | Kind | Purpose |
|--------|------|---------|
| `metrics.js` | lib | Shared PromQL helpers and theme color maps (not listed in hub) |
| `ensemble.js` | list | Overview table (member state, role, latency, connections, heap, znodes, watches) |
| `health.md` | list | Quorum, availability, latency, heap, elections, descriptor pressure, synced followers |
| `performance.md` | list | Cluster-wide latency, fsync/snapshot, connections, JVM heap, object counts, and data size |
| `debugging.md` | list | Outstanding requests, pending syncs, elections, descriptors, and data growth |
| `node_detail.md` | detail | Per-node drill-down linked from ensemble, including outstanding requests, pending syncs, and ephemeral znodes |

## Local

One node, same image and TLS as the Quadlet pod. From this kit:

```bash
zookeeper3/dev/up.sh
```

`up.sh` writes `zookeeper3/dev/state/` (gitignored): a local CA, PKCS#8 `quorum.pem`, and data dirs. Image `ghcr.io/kive-sh/zookeeper:3.9.5-golden2`. Client TLS **2181**, metrics **7070**. `standaloneEnabled=true`. CN is `zookeeper3`. SANs are `localhost` and `127.0.0.1`.

```bash
openssl s_client -connect 127.0.0.1:2181 \
  -CAfile zookeeper3/dev/state/certs/ca-trust.crt \
  -cert zookeeper3/dev/state/certs/quorum.crt \
  -key zookeeper3/dev/state/certs/quorum.key
```

Type `srvr`. The client port requires that certificate. Delete `dev/state` to start over.

Inside a running ZooKeeper container on a worker, run `connect` for an interactive zkCli session on this node's TLS client port (`quorum.pem` and `ca-trust.crt` from `./certs`). Extra arguments are passed through to `zkCli.sh`.

```bash
connect
```

## Deploy

```bash
kive build
kive cat jobs   # this job should be deployment_seq 0 when postgres demands it
kive deploy --jobs zookeeper,postgres
```

Kit lifecycle (from kive-go, after `kit.test.conf`):

```bash
make test-kits KITS=zookeeper KIVE_KITS=/path/to/kive-sh
```

### Rollout order

| Scenario | Order |
|----------|-------|
| First bootstrap | All servers start together (`max_concurrent_starts: 0`); `server.1` first in order only when batching |
| Rolling upgrade | Current leader **last**; one at a time |

One allocation sets `standaloneEnabled=true`. With that flag off, a single node stays `Mode=looking` forever. Starting one-at-a-time deadlocks health: peers never start until the first node is healthy, and the first node never becomes healthy without peers.

Ordering failures **block** deploy (fail-closed).

## Replacing a node

`hook_replace_node` only writes `secrets/job/<job>/replace_node=requested`. It does not take an address. The next deploy diffs the running ensemble (`conf`) against the catalog.

Keep the old host in `workers.conf` but remove its job label when the member is still up. Deploy then stops the unit and leaves `./data` and `./logs` in place. `kive gc` is what deletes that tree, after the spare is healthy. Drop the host from `workers.conf` only when it is already dead, so deploy does not SSH to it.

The spare is appended with the job label and must start with an empty `./data` (no snapshots or transaction logs). It inherits the departed server id. The hook writes that id to `./data/myid` and the published membership to `./data/zoo.cfg.dynamic` before the unit starts. Start moves `./data/myid` to `./data/data/myid` when that path is missing. The pod env `ZOO_MY_ID` is the allocation index and is used only when `myid` is absent, so a replaced server is not that index. The hook writes `/kive_replace_canary` before the reconfig and deletes the flag after the znode reads back from every member.

A live replacement needs three answering members. If the removed server is the leader, the hook restarts that member and waits until another member is leader, then changes the follower's address. A dead replacement needs two answering members and a leader among them. It does not wait for the stopped process. `make start` skips the restart when the only `zoo.cfg` change is `server.N`, because membership already lives in the data directory.

An empty `replace_node` flag may also drop servers when the catalog only shrinks. The hook reconfigs the surviving list and logs `server left` before those units stop. An empty `replace_node` flag may add servers and remove none. The hook reconfigs those servers in before they start, at the next server id past the highest id already in the ensemble, writes that id to each new `myid`, and logs `server joined`. Reconfig writes `zoo.cfg.dynamic.<zxid>` and points the data-dir `zoo.cfg` at it. The next start keeps that pointer, so a later `zoo.cfg` render does not roll the ensemble back to the first-boot membership. A departure mixed with a join still requires `replace_node`. Kit tests grow a 3-node ensemble to 5.

```bash
kive hooks hook_replace_node zookeeper
kive deploy --jobs zookeeper
```

## Operations

SELinux hosts need `container_file_t` on `./certs`, `./data`, `./logs`, and config files (`make start` runs `chcon`; kube play also relabels hostPath `:z`). Snapshots live in `./data/data` (`dataDir=/data/data`). Transaction logs live in `./data/logs` (`dataLogDir=/data/logs`) on the same disk as snapshots. ZooKeeper prefers a dedicated device for the txn log. Set `data_log_dir("/mnt/zk-txn")` on the job to mount that host path at `/data/logs` (type `Directory`, so it must already exist). The engine only labels paths under the job directory, so create it as uid 1000 and `chcon -R -t container_file_t` before the first start. Leave the setting unset in the lab; `./data/logs` stays on the data volume. `./logs` is the operational log (`zookeeper.log`) plus the start stamp. Both job directories are rsync-protected.

The container entrypoint keeps `dynamicConfigFile` in `./data/zoo.cfg`. If that pointer is set and the target file is missing or empty, the process exits. It does not rewrite the bootstrap `zoo.cfg.dynamic`, which would drop members that joined after the first boot. The console stream still goes to the `json-file` driver. TLS uses `./certs` (`quorum.pem` + `ca-trust.crt`) with quorum hostname verification. Client-cert hostname checks stay off so kive's mTLS `srvr` probe can connect. `make start` / `restart` restart the Quadlet unit when a deploy changes more than `certs/`, so a rsync that replaces `./data` or `./logs` cannot leave those mounts on deleted inodes. A cert-only deploy runs `make reload` instead.

Never restart a majority of nodes at once.

## Troubleshooting

| Symptom | Check |
|---------|-------|
| No quorum / no leader | `hook_cluster_status`; metrics `up`; runbook `zookeeper_quorum_at_risk` |
| `Mode=looking` forever / health stuck on first node | Ensure `max_concurrent_starts: 0`; start all members before expecting quorum |
| `Snapshot directory has log files` / `Cannot write to data directory` | Snapshots belong in `./data/data/version-2` and transaction logs in `./data/logs/version-2`. `make start` creates both as uid 1000. `./logs` is only the operational log |
| HTTP readiness timeout after metrics-acl | kive probes `/metrics` from the CLI host. Add that IP in `workspace/bucket.conf`: `metrics_acl_extra_ips("…")` |
| Heap pressure | Raise `memory` reservation; heap is `Xms=Xmx`, 50% of `$M`, cap 4 GB. Past 4 GB the heap does not grow, so GC pauses stay bounded and extra RAM is for native/Netty. Runbook `zookeeper_jvm_memory_high` |
| Start refused: `dynamicConfigFile=... is missing or empty` | Do not delete the versioned `zoo.cfg.dynamic.*` the data-dir `zoo.cfg` points at. Restoring that file keeps post-bootstrap members. Rewriting it from the rendered `zoo.cfg` drops them |
| OOM / cgroup kill | Confirm `$M` is RAM available to ZK; the pod memory limit `$M` covers heap (50%) + native |
| Alerts never fire on scrape | Ensure scrape leaves `up` un-prefixed |
| Netty `zkServer is null` NPE spam | Something plain-TCP’d the TLS client port — use metrics HTTP + mTLS `srvr` only |
| `KeyManagerException` / `NoSuchFileException: …/quorum.pem` | `quorum.pem` is staged with the certs. If `mountinfo` shows `…//deleted` on the certs directory, that directory mount was replaced — `make start` restarts the unit. Check: `podman exec "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" cat /proc/1/mountinfo \| grep deleted` |

## Related

- **postgres** — Patroni DCS client (depends on this job via `zookeeper_job`)
