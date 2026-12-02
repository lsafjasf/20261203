"use strict";

const KIND_LABELS = {
  charge: "调用",
  retry: "重试",
  cache_hit: "缓存命中",
  tool_fee: "工具费用",
  late_usage: "迟到用量",
  reversal: "冲正",
};

const $ = (sel) => document.querySelector(sel);

function usd(micros) {
  return (micros / 1e6).toFixed(6);
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.style.display = "block";
  setTimeout(() => (el.style.display = "none"), 2500);
}

function today() {
  const d = new Date();
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

async function loadReport() {
  const date = $("#date").value || today();
  const res = await fetch(`/api/reconcile?date=${encodeURIComponent(date)}`);
  const report = await res.json();
  renderSummary(report);
  renderAnomalies(report);
  renderDetails(report);
}

function renderSummary(r) {
  const kinds = Object.entries(r.totals_by_kind || {})
    .map(([k, v]) => `${KIND_LABELS[k] || k} $${usd(v)}`)
    .join(" · ");
  const diffClass = r.diff_total_micros > 0 ? "diff-pos" : r.diff_total_micros < 0 ? "diff-neg" : "";
  $("#summary").innerHTML = `
    <div class="card"><div class="label">账单合计</div>
      <div class="value">$${usd(r.ledger_total_micros)}</div></div>
    <div class="card"><div class="label">服务商应结</div>
      <div class="value">$${usd(r.expected_total_micros)}</div></div>
    <div class="card"><div class="label">差额</div>
      <div class="value ${diffClass}">$${usd(r.diff_total_micros)}</div></div>
    <div class="card"><div class="label">分类型入账</div>
      <div class="value" style="font-size:13px;font-weight:400">${kinds || "—"}</div></div>`;
}

function renderAnomalies(r) {
  const box = $("#anomalies");
  if (!r.anomalies || r.anomalies.length === 0) {
    box.innerHTML = '<p class="hint">无异常差额，账单与服务商记录一致。</p>';
    return;
  }
  const rows = r.anomalies.map((a) => {
    const cls = a.diff_micros > 0 ? "diff-pos" : "diff-neg";
    return `<tr>
      <td><code>${a.request_id}</code></td>
      <td class="num">$${usd(a.ledger_micros)}</td>
      <td class="num">$${usd(a.expected_micros)}</td>
      <td class="num ${cls}">$${usd(a.diff_micros)}</td>
      <td>${a.hint || ""}</td>
    </tr>`;
  }).join("");
  box.innerHTML = `<table>
    <thead><tr><th>请求</th><th class="num">账单</th>
      <th class="num">应结</th><th class="num">差额</th><th>定位说明</th></tr></thead>
    <tbody>${rows}</tbody></table>`;
}

function renderDetails(r) {
  const rows = (r.details || []).map((e) => {
    const tokens = (e.prompt_tokens || 0) + (e.completion_tokens || 0) + (e.cached_tokens || 0);
    const note = e.kind === "reversal" ? `冲正 ${e.reversal_of}：${e.reason || ""}`
      : e.kind === "retry" ? `重试自 ${e.retry_of}`
      : (e.tool_fees || []).map((t) => `${t.name} $${usd(t.amount_micros)}`).join(", ");
    const cls = e.amount_micros < 0 ? "diff-neg" : "";
    return `<tr>
      <td>${new Date(e.created_at).toLocaleTimeString()}</td>
      <td><code>${e.request_id}</code></td>
      <td><span class="kind ${e.kind}">${KIND_LABELS[e.kind] || e.kind}</span></td>
      <td>${e.model || ""}</td>
      <td class="num">${tokens || ""}</td>
      <td class="num ${cls}">$${usd(e.amount_micros)}</td>
      <td class="hint">${note}</td>
    </tr>`;
  }).join("");
  $("#details").innerHTML = rows || '<tr><td colspan="7" class="hint">当日无明细</td></tr>';
}

async function saveSnapshot() {
  const date = $("#date").value || today();
  const res = await fetch("/api/reconcile/snapshot", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ date }),
  });
  const body = await res.json();
  toast(res.ok ? `快照已保存：${body.snapshot}` : `保存失败：${body.error}`);
}

$("#date").value = today();
$("#reload").addEventListener("click", loadReport);
$("#snapshot").addEventListener("click", saveSnapshot);
loadReport();
