// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper debugging — outstanding requests, pending syncs, elections, FDs, data growth.
 */

import {
  ZK_COLORS,
  ZK_JOB,
  byHost,
  dataSizeExpr,
  electionsExpr,
  formatBytes,
  jobSel,
  kind,
  openFdsExpr,
  outstandingExpr,
  pendingSyncsExpr,
  pickThemeColors,
  seriesPalette,
  stripPort,
  watchExpr,
  znodeExpr,
} from "./metrics.js";

export const meta = { title: "Debugging", kind: "list" };

function first(rows) {
  if (!rows?.length) return null;
  const n = parseFloat(rows[0].value[1]);
  return isFinite(n) ? n : null;
}

function maxValue(rows) {
  let value = null;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n) && (value == null || n > value)) value = n;
  });
  return value;
}

function sumValue(rows) {
  let total = 0;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n)) total += n;
  });
  return total;
}

export default async function render(ctx) {
  const { job = ZK_JOB, prom, kit } = ctx;
  const { buildDashboard, formatCount } = kit;
  const j = jobSel(job);

  if (
    !(await ctx.requirePrometheus({
      retry: () => render(ctx),
      errorTitle: "Could not load debugging",
    }))
  ) {
    return;
  }

  const palette = () => seriesPalette();
  const debugColors = () => pickThemeColors(ZK_COLORS.debug);

  await buildDashboard(ctx, {
    summary: { id: "debugSummary", loading: "Loading debugging…" },
    stats: [
      { id: "statLeader", label: "Leader" },
      { id: "statOutstanding", label: "Outstanding requests" },
      { id: "statPending", label: "Pending syncs" },
      { id: "statEphemerals", label: "Max ephemerals" },
      { id: "statWatches", label: "Total watches" },
      { id: "statData", label: "Max data size" },
    ],
    timeBar: { initial: "1h" },
    sections: [
      {
        id: "work",
        title: "Outstanding work",
        cols: 2,
        charts: [
          {
            id: "outstandingGraph",
            title: "Outstanding requests",
            expr: () =>
              byHost(`zookeeper_outstanding_requests{${j}} or up{${j}} * 0`),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "pendingGraph",
            title: "Pending syncs",
            expr: () =>
              byHost(`zookeeper_pending_syncs{${j}} or up{${j}} * 0`),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
        ],
      },
      {
        id: "elections",
        title: "Elections & descriptors",
        cols: 2,
        charts: [
          {
            id: "electionGraph",
            title: "Leader elections",
            expr: () => byHost(electionsExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "fdGraph",
            title: "Open file descriptors",
            expr: () => byHost(openFdsExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
        ],
      },
      {
        id: "objects",
        title: "Znodes & data",
        cols: 2,
        charts: [
          {
            id: "objectsGraph",
            title: "Znodes, ephemerals & watches",
            expr: () =>
              `(${kind(byHost(znodeExpr(job)), "znodes")} or ${kind(byHost(`zookeeper_ephemerals_count{${j}} or zookeeper_ephemeral_count{${j}}`), "ephemerals")} or ${kind(byHost(watchExpr(job)), "watches")})`,
            labelKey: "kind",
            keys: ["znodes", "ephemerals", "watches"],
            plotType: "line",
            includeZero: true,
            format: "count",
            colors: debugColors,
          },
          {
            id: "dataGraph",
            title: "Approximate data size",
            expr: () => byHost(dataSizeExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            yFormat: formatBytes,
            yAxisFormat: formatBytes,
            colorPool: palette,
          },
        ],
      },
    ],
    live: {
      summary: "#debugSummary",
      async refresh({ updateStats, summaryEl }) {
        const [leader, outstanding, pending, ephemerals, watches, data] = await Promise.all([
          prom.fetchInstant(
            `label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`
          ),
          prom.fetchInstant(`sum(zookeeper_outstanding_requests{${j}} or up{${j}} * 0)`),
          prom.fetchInstant(`sum(zookeeper_pending_syncs{${j}} or up{${j}} * 0)`),
          prom.fetchInstant(
            `max(zookeeper_ephemerals_count{${j}} or zookeeper_ephemeral_count{${j}} or up{${j}} * 0)`
          ),
          prom.fetchInstant(`sum(${watchExpr(job)})`),
          prom.fetchInstant(dataSizeExpr(job)),
        ]);
        const leaderHost =
          leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
        updateStats({
          statLeader: leaderHost,
          statOutstanding: formatCount(first(outstanding)),
          statPending: formatCount(first(pending)),
          statEphemerals: formatCount(first(ephemerals)),
          statWatches: formatCount(first(watches)),
          statData: formatBytes(maxValue(data)),
        });
        if (summaryEl) {
          summaryEl.innerHTML = `<span class="live-dot" aria-hidden="true"></span>Outstanding work, election churn, descriptors, and data growth · live`;
        }
      },
    },
  });
}
