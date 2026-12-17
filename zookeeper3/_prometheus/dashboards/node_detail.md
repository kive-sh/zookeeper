---
title: Node detail
kind: detail
list: ensemble
listLabel: Ensemble
errorTitle: Could not load node
timeBar: 15m
---

```js
import {
  ELECTION_WINDOW,
  RATE_WINDOW,
  instanceSel,
  kind,
  pickThemeColors,
  roleExpr,
  ZK_COLORS,
} from "./metrics.js";

const s = instanceSel(instance, job);
const colors = pickThemeColors(ZK_COLORS.detail);

const latency = await prom.series(kind(`zookeeper_avg_latency{${s}}`, "latency"), { label: "kind" });
const io = await prom.series(
  `(${kind(`rate(zookeeper_fsynctime_sum{${s}}[${RATE_WINDOW}])`, "fsync")} or ${kind(`rate(zookeeper_snapshottime_sum{${s}}[${RATE_WINDOW}])`, "snapshot")})`,
  { label: "kind", includeZero: true }
);
const connFds = await prom.series(
  `(${kind(`zookeeper_num_alive_connections{${s}}`, "connections")} or ${kind(`zookeeper_open_file_descriptor_count{${s}}`, "open_fds")})`,
  { label: "kind", includeZero: true }
);
const heap = await prom.series(
  kind(
    `zookeeper_jvm_memory_bytes_used{${s}} / zookeeper_jvm_memory_bytes_max{${s},area="heap"} * 100`,
    "heap"
  ),
  { label: "kind", includeZero: true }
);
const znodesWatches = await prom.series(
  `(${kind(`zookeeper_znode_count{${s}}`, "znodes")} or ${kind(`zookeeper_watch_count{${s}}`, "watches")})`,
  { label: "kind", includeZero: true }
);
const sizeElections = await prom.series(
  `(${kind(`zookeeper_approximate_data_size{${s}}`, "data_size")} or ${kind(`increase(zookeeper_election_time_count{${s}}[${ELECTION_WINDOW}])`, "elections")})`,
  { label: "kind", includeZero: true }
);
const outstanding = await prom.series(kind(`zookeeper_outstanding_requests{${s}}`, "outstanding"), { label: "kind", includeZero: true });
const pending = await prom.series(kind(`zookeeper_pending_syncs{${s}}`, "pending"), { label: "kind", includeZero: true });
const ephemerals = await prom.series(
  kind(`zookeeper_ephemerals_count{${s}} or zookeeper_ephemeral_count{${s}}`, "ephemerals"),
  { label: "kind", includeZero: true }
);

const [role, latencyNow, connNow, heapNow, znodesNow] = await Promise.all([
  prom.instant(roleExpr(s)),
  prom.instant(`zookeeper_avg_latency{${s}}`),
  prom.instant(`zookeeper_num_alive_connections{${s}}`),
  prom.instant(`zookeeper_jvm_memory_bytes_used{${s}} / zookeeper_jvm_memory_bytes_max{${s},area="heap"} * 100`),
  prom.instant(`zookeeper_znode_count{${s}}`),
]);

const roleLabel = role == null ? "—" : role >= 1 ? "leader" : "follower";
const latencyLabel = formatLatencyMs(latencyNow);
const connLabel = formatCount(connNow);
const heapLabel = heapNow == null ? "—" : formatPercent(heapNow);
const znodesLabel = formatCount(znodesNow);
const summary = `${instance} · live`;
```

<p class="obs-live-summary"><span class="live-dot" aria-hidden="true"></span>${summary}</p>

${instance} is ${roleLabel}. Latency ${latencyLabel}; heap ${heapLabel}; ${znodesLabel} znodes.

${columns(4,
  stat("Role", roleLabel),
  stat("Avg latency", latencyLabel),
  stat("Connections", connLabel),
  stat("JVM heap", heapLabel),
  stat("Znodes", znodesLabel)
)}

## Latency

${twoCol(
  card("Avg latency", resize((width) => linePlot(latency, { width, label: "ms", color: { range: [colors.latency] } }))),
  card("Fsync / snapshot rate", resize((width) => linePlot(io, { width, label: "rate", color: { range: [colors.fsync, colors.snapshot] } })))
)}

## Connections & memory

${twoCol(
  card("Connections & open FDs", resize((width) => linePlot(connFds, { width, label: "count", color: { range: [colors.connections, colors.open_fds] } }))),
  card("JVM heap", resize((width) => linePlot(heap, { width, label: "%", percent: true, color: { range: [colors.heap] } })))
)}

## Data & growth

${twoCol(
  card("Znodes & watches", resize((width) => linePlot(znodesWatches, { width, label: "count", color: { range: [colors.znodes, colors.watches] } }))),
  card("Data size & elections", resize((width) => linePlot(sizeElections, { width, label: "value", color: { range: [colors.data_size, colors.elections] } })))
)}

## Backlog

${twoCol(
  card("Outstanding requests", resize((width) => linePlot(outstanding, { width, label: "requests", color: { range: [colors.latency] } }))),
  card("Pending syncs", resize((width) => linePlot(pending, { width, label: "syncs", color: { range: [colors.snapshot] } })))
)}

${card("Ephemeral znodes", resize((width) => linePlot(ephemerals, { width, label: "znodes", color: { range: [colors.watches] } })))}
