// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper ensemble list — member status, role, latency, connections, heap, znodes, watches.
 */

import {
  ENSEMBLE_STATS,
  connExpr,
  heapPctExpr,
  latencyExpr,
  leaderExpr,
  stripPort,
  upExpr,
  watchExpr,
  znodeExpr,
} from "./metrics.js";

export const meta = { title: "Ensemble", kind: "list" };

function progressLevel(percent) {
  return percent >= 90 ? "crit" : percent >= 75 ? "warn" : "";
}

function updateProgress(cell, percent) {
  if (!cell) return;
  let wrap = cell.querySelector(".progress");
  if (!wrap) {
    cell.innerHTML = `<div class="progress" role="progressbar" aria-label="Heap used" aria-valuemin="0" aria-valuemax="100" aria-valuenow="0">
      <div class="progress-fill"></div>
      <span class="progress-label muted">—</span>
    </div>`;
    wrap = cell.querySelector(".progress");
  }
  const p = isFinite(percent) ? Math.max(0, Math.min(100, percent)) : 0;
  const fill = wrap.querySelector(".progress-fill");
  const label = wrap.querySelector(".progress-label");
  fill.style.width = `${p.toFixed(1)}%`;
  fill.className = `progress-fill ${progressLevel(p)}`;
  label.textContent = isFinite(percent) ? `${p.toFixed(1)}%` : "—";
  label.classList.toggle("muted", !isFinite(percent));
  wrap.setAttribute("aria-valuenow", String(Math.round(p)));
}

function hostRowsFromUp(results, detailHref) {
  const byInstance = new Map();
  (results || []).forEach((row) => {
    const instance = row.metric?.instance;
    if (!instance || byInstance.has(instance)) return;
    const ip = stripPort(instance);
    byInstance.set(instance, {
      instance,
      ip,
      href: detailHref(instance),
      search: `${ip} ${instance}`.toLowerCase(),
    });
  });
  return Array.from(byInstance.values()).sort((a, b) => a.ip.localeCompare(b.ip));
}

function ensembleTableHtml(rows, esc) {
  const header = `<thead><tr>
    <th class="sortable" data-key="ip" scope="col">Instance<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="status" scope="col">Status<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="role" scope="col">Role<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="latency" scope="col">Latency<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="conn" scope="col">Connections<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="heap" scope="col">Heap<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="znodes" scope="col">Znodes<span class="sort-arrow" aria-hidden="true"></span></th>
    <th class="sortable" data-key="watches" scope="col">Watches<span class="sort-arrow" aria-hidden="true"></span></th>
  </tr></thead>`;

  if (!rows.length) {
    return `<div class="table-scroll"><table class="data obs-metric-table" id="ensembleTable">
      ${header}
      <tbody><tr><td colspan="8" class="muted">No ZooKeeper targets found</td></tr></tbody>
    </table></div>`;
  }

  const body = rows
    .map(
      (r) => `<tr class="obs-metric-row" data-instance="${esc(r.instance)}" data-host="${esc(r.ip)}" data-search="${esc(r.search)}" tabindex="0">
        <td><a class="obs-metric-name" data-link href="${esc(r.href)}" title="${esc(r.ip)}">${esc(r.ip)}</a></td>
        <td>
          <span class="obs-status">
            <span class="obs-status-dot" aria-hidden="true"></span>
            <span class="obs-status-text muted">…</span>
          </span>
        </td>
        <td><span class="cell-role muted">…</span></td>
        <td class="mono cell-latency muted">…</td>
        <td class="mono cell-conn muted">…</td>
        <td class="metric-heap"></td>
        <td class="mono cell-znodes muted">…</td>
        <td class="mono cell-watches muted">…</td>
      </tr>`
    )
    .join("");

  return `<div class="table-scroll"><table class="data obs-metric-table" id="ensembleTable">
    ${header}
    <tbody>${body}</tbody>
  </table></div>`;
}

function bindEnsembleTable(root, { onNavigate, setLiveText, formatLatencyMs, formatCount }) {
  const table = root.querySelector("#ensembleTable");
  if (!table) return { update() {} };
  const tbody = table.querySelector("tbody");
  const rows = Array.from(table.querySelectorAll(".obs-metric-row"));
  const searchInput = root.querySelector("[data-obs-search]");
  const shownCount = root.querySelector("[data-obs-shown-count]");

  const applyFilter = () => {
    const q = (searchInput?.value || "").trim().toLowerCase();
    let visible = 0;
    rows.forEach((r) => {
      const match = !q || (r.dataset.search || "").includes(q);
      r.classList.toggle("hidden", !match);
      if (match) visible++;
    });
    if (shownCount) shownCount.textContent = q ? `${visible} of ${rows.length} shown` : "";
  };
  searchInput?.addEventListener("input", applyFilter);

  const ipToNum = (ip) =>
    (ip || "").split(".").reduce((acc, oct) => acc * 256 + (parseInt(oct, 10) || 0), 0);
  const num = (v) => {
    const n = Number(v);
    return isFinite(n) ? n : -1;
  };
  const getVal = (row, key) => {
    switch (key) {
      case "ip": return ipToNum(row.dataset.host);
      case "status": return num(row.dataset.up);
      case "role": return row.dataset.role || "";
      case "latency": return num(row.dataset.latency);
      case "conn": return num(row.dataset.conn);
      case "heap": return num(row.dataset.heap);
      case "znodes": return num(row.dataset.znodes);
      case "watches": return num(row.dataset.watches);
      default: return 0;
    }
  };

  let sort = { key: null, dir: 1 };
  const applySort = () => {
    if (!sort.key || !tbody) return;
    const sorted = rows.slice().sort((a, b) => {
      const va = getVal(a, sort.key);
      const vb = getVal(b, sort.key);
      if (typeof va === "string") return va.localeCompare(vb) * sort.dir;
      return (va - vb) * sort.dir;
    });
    sorted.forEach((r) => tbody.appendChild(r));
  };
  table.querySelectorAll("th.sortable").forEach((th) => {
    th.addEventListener("click", () => {
      const key = th.dataset.key;
      if (sort.key === key) sort.dir *= -1;
      else sort = { key, dir: key === "ip" || key === "role" ? 1 : -1 };
      table.querySelectorAll("th.sortable").forEach((h) => {
        const active = h.dataset.key === sort.key;
        h.classList.toggle("sorted", active);
        const arrow = h.querySelector(".sort-arrow");
        if (arrow) arrow.textContent = active ? (sort.dir === 1 ? "▲" : "▼") : "";
      });
      applySort();
    });
  });

  rows.forEach((r) => {
    const go = () => {
      const link = r.querySelector(".obs-metric-name");
      if (link && typeof onNavigate === "function") onNavigate(link.getAttribute("href"));
    };
    r.addEventListener("click", (e) => {
      if (e.target.closest("a")) return;
      go();
    });
    r.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        go();
      }
    });
  });

  return {
    update({ up, leader, latency, conn, heap, znodes, watches }) {
      let upCount = 0;
      let maxLatency = null;
      let connSum = 0;
      let maxHeap = null;
      let leaderHost = null;

      rows.forEach((row) => {
        const inst = row.getAttribute("data-instance");
        const host = row.getAttribute("data-host");
        const isUp = up[inst] === 1;
        if (isUp) upCount++;
        row.classList.toggle("is-down", !isUp);

        const dot = row.querySelector(".obs-status-dot");
        const statusText = row.querySelector(".obs-status-text");
        if (dot) dot.className = `obs-status-dot ${isUp ? "up" : "down"}`;
        setLiveText(statusText, isUp ? "up" : "down");
        statusText?.classList.toggle("muted", !isUp);

        const isLeader = leader[inst] != null && isFinite(leader[inst]);
        const role = isLeader ? "leader" : isUp ? "follower" : "unknown";
        if (isLeader && leaderHost == null) leaderHost = host;
        const roleEl = row.querySelector(".cell-role");
        if (roleEl) {
          roleEl.className = `cell-role${role === "leader" || role === "follower" ? ` role-${role}` : " muted"}`;
          setLiveText(roleEl, isUp ? role : "—");
        }

        const lat = latency[inst];
        const latEl = row.querySelector(".cell-latency");
        setLiveText(latEl, formatLatencyMs(lat));
        latEl?.classList.toggle("muted", !isFinite(lat));
        if (isFinite(lat) && (maxLatency == null || lat > maxLatency)) maxLatency = lat;

        const c = conn[inst];
        const connEl = row.querySelector(".cell-conn");
        setLiveText(connEl, isFinite(c) ? String(Math.round(c)) : "—");
        connEl?.classList.toggle("muted", !isFinite(c));
        if (isFinite(c)) connSum += c;

        updateProgress(row.querySelector(".metric-heap"), heap[inst]);
        const h = heap[inst];
        if (isFinite(h) && (maxHeap == null || h > maxHeap)) maxHeap = h;

        const z = znodes[inst];
        const zEl = row.querySelector(".cell-znodes");
        setLiveText(zEl, formatCount(z));
        zEl?.classList.toggle("muted", !isFinite(z));

        const w = watches[inst];
        const wEl = row.querySelector(".cell-watches");
        setLiveText(wEl, formatCount(w));
        wEl?.classList.toggle("muted", !isFinite(w));

        row.dataset.up = isUp ? "1" : "0";
        row.dataset.role = role;
        row.dataset.latency = isFinite(lat) ? String(lat) : "-1";
        row.dataset.conn = isFinite(c) ? String(c) : "-1";
        row.dataset.heap = isFinite(h) ? String(h) : "-1";
        row.dataset.znodes = isFinite(z) ? String(z) : "-1";
        row.dataset.watches = isFinite(w) ? String(w) : "-1";
      });

      applySort();
      return {
        upCount,
        total: rows.length,
        leaderHost,
        quorum: Math.floor(rows.length / 2) + 1,
        maxLatency,
        connSum,
        maxHeap,
      };
    },
  };
}

export default async function render(ctx) {
  const { job, root, prom, kit, navigate, hrefTo } = ctx;
  if (!job) throw new Error("dashboard job is required");
  const { esc, setLiveText, statsRowHtml, updateStats, formatLatencyMs, formatCount, formatPercent } = kit;

  if (
    !(await ctx.requirePrometheus({
      retry: () => render(ctx),
      errorTitle: "Could not load ensemble",
    }))
  ) {
    return;
  }

  let upRows;
  try {
    upRows = await prom.fetchInstant(upExpr(job));
  } catch (e) {
    ctx.fail("Could not load ensemble", e, { retry: () => render(ctx) });
    return;
  }

  const detailHref = (instance) => hrefTo("node_detail", instance);
  const hosts = hostRowsFromUp(upRows, detailHref);

  ctx.page({
    body: `
    <p class="obs-live-summary" id="ensembleSummary" aria-live="polite"><span class="live-dot" aria-hidden="true"></span>Loading metrics…</p>
    ${statsRowHtml(ENSEMBLE_STATS)}
    <div class="obs-toolbar">
      <input type="search" class="obs-search" data-obs-search placeholder="Filter by IP or instance…" aria-label="Filter nodes" />
      <span class="muted" data-obs-shown-count></span>
    </div>
    ${ensembleTableHtml(hosts, esc)}`,
  });

  const table = bindEnsembleTable(root, { onNavigate: navigate, setLiveText, formatLatencyMs, formatCount });
  const summary = root.querySelector("#ensembleSummary");

  if (!hosts.length) {
    setLiveText(summary, "No ensemble nodes");
    return;
  }

  const refresh = async () => {
    const [upData, leaderData, latencyData, connData, heapData, znodeData, watchData] = await Promise.all([
      prom.fetchInstant(upExpr(job)),
      prom.fetchInstant(leaderExpr(job)),
      prom.fetchInstant(latencyExpr(job)),
      prom.fetchInstant(connExpr(job)),
      prom.fetchInstant(heapPctExpr(job)),
      prom.fetchInstant(znodeExpr(job)),
      prom.fetchInstant(watchExpr(job)),
    ]);

    const stats = table.update({
      up: prom.byInstance(upData),
      leader: prom.byInstance(leaderData),
      latency: prom.byInstance(latencyData),
      conn: prom.byInstance(connData),
      heap: prom.byInstance(heapData),
      znodes: prom.byInstance(znodeData),
      watches: prom.byInstance(watchData),
    });

    if (summary) {
      summary.innerHTML = `<span class="live-dot" aria-hidden="true"></span>${stats.upCount} of ${stats.total} nodes up · live`;
    }
    updateStats(root, {
      ovUp: String(stats.upCount),
      ovLeader: stats.leaderHost || "none",
      ovQuorum: String(stats.quorum),
      ovLatency: formatLatencyMs(stats.maxLatency),
      ovConn: String(Math.round(stats.connSum)),
      ovHeap: stats.maxHeap != null ? formatPercent(stats.maxHeap) : "—",
    });
    const upTotal = root.querySelector("#ovUpTotal");
    if (upTotal) upTotal.textContent = ` / ${stats.total}`;
  };

  ctx.live(refresh, { summary: "#ensembleSummary" });
}
