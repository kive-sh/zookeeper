---
title: Health
kind: list
timeBar: 15m
errorTitle: Could not load health
---

```js
import {
  byHost,
  connExpr,
  electionsExpr,
  heapPctExpr,
  jobSel,
  latencyExpr,
  leaderExpr,
  openFdsExpr,
  seriesPalette,
  stripPort,
  upExpr,
} from "./metrics.js";

const j = jobSel(job);
const palette = seriesPalette();
const up = await prom.series(byHost(upExpr(job)), { label: "host", topN: 8, includeZero: true });
const latency = await prom.series(byHost(latencyExpr(job)), { label: "host", topN: 8, includeZero: true });
const heap = await prom.series(byHost(heapPctExpr(job)), { label: "host", topN: 8, includeZero: true });
const conn = await prom.series(byHost(connExpr(job)), { label: "host", topN: 8, includeZero: true });
const elections = await prom.series(byHost(electionsExpr(job)), { label: "host", topN: 8, includeZero: true });
const fds = await prom.series(byHost(openFdsExpr(job)), { label: "host", topN: 8, includeZero: true });
const followers = await prom.series(byHost(leaderExpr(job)), { label: "host", topN: 8, includeZero: true });

const [upN, totalN, leader, latencyNow, heapNow, electionsNow, upRows] = await Promise.all([
  prom.instant(`count(up{${j}} == 1)`),
  prom.instant(`count(up{${j}})`),
  prom.fetchInstant(`label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`),
  prom.fetchInstant(latencyExpr(job)),
  prom.fetchInstant(heapPctExpr(job)),
  prom.instant(`sum(increase(zookeeper_election_time_count{${j}}[5m]))`),
  prom.fetchInstant(upExpr(job)),
]);

function maxInstant(rows) {
  let value = null;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n) && (value == null || n > value)) value = n;
  });
  return value;
}

const upCount = Math.round(upN || 0);
const totalCount = Math.round(totalN || 0);
const upLabel = `${upCount}/${totalCount}`;
const leaderHost = leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
const quorum = String(Math.floor(totalCount / 2) + 1);
const latencyLabel = formatLatencyMs(maxInstant(latencyNow));
const heapN = maxInstant(heapNow);
const heapLabel = heapN == null ? "—" : formatPercent(heapN);
const electionsLabel = formatCount(electionsNow || 0);
const summary = `${upCount} of ${totalCount} nodes up · live`;
const nodes = instances(upRows);
const leaderInstance = leader[0]?.metric?.instance || "";
```

<p class="obs-live-summary"><span class="live-dot" aria-hidden="true"></span>${summary}</p>

Nodes up: ${upLabel}. Leader ${drill("node_detail", leaderInstance, leaderHost)}; quorum needs ${quorum}. Peak latency ${latencyLabel}, heap ${heapLabel}. ${link("ensemble", "Ensemble")}.

${linkList("node_detail", nodes, { label: "Nodes" })}

${columns(4,
  stat("Nodes up", upLabel),
  stat("Leader", drill("node_detail", leaderInstance, leaderHost)),
  stat("Quorum required", quorum),
  stat("Max latency", latencyLabel),
  stat("Max heap", heapLabel),
  stat("Elections (5m)", electionsLabel)
)}

## Availability

${twoCol(
  card("Node availability", resize((width) => linePlot(up, { width, label: "up", color: { range: palette } }))),
  card("Average request latency", resize((width) => linePlot(latency, { width, label: "ms", color: { range: palette } })))
)}

## Resources

${twoCol(
  card("JVM heap usage", resize((width) => linePlot(heap, { width, label: "%", percent: true, color: { range: palette } }))),
  card("Client connections", resize((width) => linePlot(conn, { width, label: "conn", color: { range: palette } })))
)}

## Elections & descriptors

${twoCol(
  card("Leader elections", resize((width) => linePlot(elections, { width, label: "elections", color: { range: palette } }))),
  card("Open file descriptors", resize((width) => linePlot(fds, { width, label: "fds", color: { range: palette } })))
)}

${card("Synced followers", resize((width) => linePlot(followers, { width, label: "followers", color: { range: palette } })))}
