---
title: Performance
kind: list
timeBar: 15m
errorTitle: Could not load performance
---

```js
import {
  byHost,
  connExpr,
  dataSizeExpr,
  formatBytes,
  heapPctExpr,
  jobSel,
  kind,
  latencyExpr,
  openFdsExpr,
  pickThemeColors,
  seriesPalette,
  stripPort,
  upExpr,
  watchExpr,
  znodeExpr,
  ZK_COLORS,
} from "./metrics.js";

const j = jobSel(job);
const palette = seriesPalette();
const perfColors = pickThemeColors(ZK_COLORS.perf);

const latency = await prom.series(byHost(latencyExpr(job)), { label: "host", topN: 8, includeZero: true });
const io = await prom.series(
  `(${kind(`sum by (instance) (rate(zookeeper_fsynctime_sum{${j}}[1m]))`, "fsync")} or ${kind(`sum by (instance) (rate(zookeeper_snapshottime_sum{${j}}[1m]))`, "snapshot")})`,
  { label: "kind", includeZero: true }
);
const connFds = await prom.series(
  `(${kind(byHost(connExpr(job)), "connections")} or ${kind(byHost(openFdsExpr(job)), "open_fds")})`,
  { label: "host", topN: 8, includeZero: true }
);
const heap = await prom.series(byHost(heapPctExpr(job)), { label: "host", topN: 8, includeZero: true });
const znodesWatches = await prom.series(
  `(${kind(byHost(znodeExpr(job)), "znodes")} or ${kind(byHost(watchExpr(job)), "watches")})`,
  { label: "host", topN: 8, includeZero: true }
);
const dataSize = await prom.series(byHost(dataSizeExpr(job)), { label: "host", topN: 8, includeZero: true });

function maxInstant(rows) {
  let value = null;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n) && (value == null || n > value)) value = n;
  });
  return value;
}
function sumInstant(rows) {
  let total = 0;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n)) total += n;
  });
  return total;
}

const [leader, latencyNow, connNow, heapNow, znodesNow, watchesNow, upRows] = await Promise.all([
  prom.fetchInstant(`label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`),
  prom.fetchInstant(latencyExpr(job)),
  prom.fetchInstant(connExpr(job)),
  prom.fetchInstant(heapPctExpr(job)),
  prom.fetchInstant(znodeExpr(job)),
  prom.fetchInstant(watchExpr(job)),
  prom.fetchInstant(upExpr(job)),
]);

const leaderHost = leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
const latencyLabel = formatLatencyMs(maxInstant(latencyNow));
const connLabel = formatCount(sumInstant(connNow));
const heapN = maxInstant(heapNow);
const heapLabel = heapN == null ? "—" : formatPercent(heapN);
const znodesLabel = formatCount(maxInstant(znodesNow));
const watchesLabel = formatCount(sumInstant(watchesNow));
const summary = "Request latency, persistence, connections, and JVM behavior · live";
const ioColor = { range: [perfColors.fsync, perfColors.snapshot] };
const nodes = instances(upRows);
const leaderInstance = leader[0]?.metric?.instance || "";
```

<p class="obs-live-summary"><span class="live-dot" aria-hidden="true"></span>${summary}</p>

Leader ${drill("node_detail", leaderInstance, leaderHost)}. Peak latency ${latencyLabel}; connections ${connLabel}; heap ${heapLabel}. ${link("ensemble", "Ensemble")}.

${linkList("node_detail", nodes, { label: "Nodes" })}

${columns(4,
  stat("Leader", drill("node_detail", leaderInstance, leaderHost)),
  stat("Max avg latency", latencyLabel),
  stat("Total connections", connLabel),
  stat("Max heap", heapLabel),
  stat("Max znodes", znodesLabel),
  stat("Total watches", watchesLabel)
)}

## Latency

${twoCol(
  card("Request latency", resize((width) => linePlot(latency, { width, label: "ms", color: { range: palette } }))),
  card("Fsync & snapshot time rate", resize((width) => linePlot(io, { width, label: "rate", color: ioColor })))
)}

## Connections & memory

${twoCol(
  card("Connections & open FDs", resize((width) => linePlot(connFds, { width, label: "count", color: { range: palette } }))),
  card("JVM heap usage", resize((width) => linePlot(heap, { width, label: "%", percent: true, color: { range: palette } })))
)}

## Data

${twoCol(
  card("Znodes & watches", resize((width) => linePlot(znodesWatches, { width, label: "count", color: { range: palette } }))),
  card("Approximate data size", resize((width) => linePlot(dataSize, { width, label: "bytes", color: { range: palette } })))
)}
