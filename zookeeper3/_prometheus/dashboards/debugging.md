---
title: Debugging
kind: list
timeBar: 15m
errorTitle: Could not load debugging
---

```js
import {
  byHost,
  dataSizeExpr,
  electionsExpr,
  formatBytes,
  jobSel,
  kind,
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
const debugColors = pickThemeColors(ZK_COLORS.debug);

const outstanding = await prom.series(
  byHost(`zookeeper_outstanding_requests{${j}} or up{${j}} * 0`),
  { label: "host", topN: 8, includeZero: true }
);
const pending = await prom.series(
  byHost(`zookeeper_pending_syncs{${j}} or up{${j}} * 0`),
  { label: "host", topN: 8, includeZero: true }
);
const elections = await prom.series(byHost(electionsExpr(job)), { label: "host", topN: 8, includeZero: true });
const fds = await prom.series(byHost(openFdsExpr(job)), { label: "host", topN: 8, includeZero: true });
const objects = await prom.series(
  `(${kind(byHost(znodeExpr(job)), "znodes")} or ${kind(byHost(`zookeeper_ephemerals_count{${j}} or zookeeper_ephemeral_count{${j}}`), "ephemerals")} or ${kind(byHost(watchExpr(job)), "watches")})`,
  { label: "kind", includeZero: true }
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

const [leader, outstandingNow, pendingNow, ephemeralsNow, watchesNow, dataNow, upRows] = await Promise.all([
  prom.fetchInstant(`label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`),
  prom.instant(`sum(zookeeper_outstanding_requests{${j}} or up{${j}} * 0)`),
  prom.instant(`sum(zookeeper_pending_syncs{${j}} or up{${j}} * 0)`),
  prom.instant(`max(zookeeper_ephemerals_count{${j}} or zookeeper_ephemeral_count{${j}} or up{${j}} * 0)`),
  prom.instant(`sum(${watchExpr(job)})`),
  prom.fetchInstant(dataSizeExpr(job)),
  prom.fetchInstant(upExpr(job)),
]);

const leaderHost = leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
const outstandingLabel = formatCount(outstandingNow);
const pendingLabel = formatCount(pendingNow);
const ephemeralsLabel = formatCount(ephemeralsNow);
const watchesLabel = formatCount(watchesNow);
const dataLabel = formatBytes(maxInstant(dataNow));
const summary = "Outstanding work, election churn, descriptors, and data growth · live";
const objectColor = { range: [debugColors.znodes, debugColors.ephemerals, debugColors.watches] };
const nodes = instances(upRows);
const leaderInstance = leader[0]?.metric?.instance || "";
```

<p class="obs-live-summary"><span class="live-dot" aria-hidden="true"></span>${summary}</p>

Leader ${drill("node_detail", leaderInstance, leaderHost)}. Outstanding ${outstandingLabel}; pending syncs ${pendingLabel}. Watches ${watchesLabel}. ${link("ensemble", "Ensemble")}.

${linkList("node_detail", nodes, { label: "Nodes" })}

${columns(4,
  stat("Leader", drill("node_detail", leaderInstance, leaderHost)),
  stat("Outstanding requests", outstandingLabel),
  stat("Pending syncs", pendingLabel),
  stat("Max ephemerals", ephemeralsLabel),
  stat("Total watches", watchesLabel),
  stat("Max data size", dataLabel)
)}

## Outstanding work

${twoCol(
  card("Outstanding requests", resize((width) => linePlot(outstanding, { width, label: "requests", color: { range: palette } }))),
  card("Pending syncs", resize((width) => linePlot(pending, { width, label: "syncs", color: { range: palette } })))
)}

## Elections & descriptors

${twoCol(
  card("Leader elections", resize((width) => linePlot(elections, { width, label: "elections", color: { range: palette } }))),
  card("Open file descriptors", resize((width) => linePlot(fds, { width, label: "fds", color: { range: palette } })))
)}

## Znodes & data

${twoCol(
  card("Znodes, ephemerals & watches", resize((width) => linePlot(objects, { width, label: "count", color: objectColor }))),
  card("Approximate data size", resize((width) => linePlot(dataSize, { width, label: "bytes", color: { range: palette } })))
)}
