"use strict";

const $ = (id) => document.getElementById(id);

function toast(msg) {
  const t = $("toast");
  t.textContent = msg;
  t.style.display = "block";
  setTimeout(() => (t.style.display = "none"), 3500);
}

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function versions(map) {
  return Object.entries(map || {}).map(([t, v]) => `${t}:v${v}`).join(", ");
}

async function refresh() {
  const [reviews, archived, schema] = await Promise.all([
    api("/api/reviews"), api("/api/risks/archived"), api("/api/schema"),
  ]);
  $("schemaInfo").textContent =
    `当前版本 — 表结构 {${versions(schema.schemaVersion)}} 索引 {${versions(schema.indexVersion)}}`;
  renderReviews(reviews);
  renderArchived(archived);
}

function renderReviews(reviews) {
  const box = $("reviews");
  if (!reviews.length) { box.innerHTML = '<p class="meta">暂无评审</p>'; return; }
  box.innerHTML = reviews.map((r) => {
    const risks = (r.riskViews || []).map((rv) => renderRisk(r, rv)).join("") ||
      '<p class="meta">无活跃风险</p>';
    const missing = (r.missingConditions || []).map((m) => `<li>${esc(m)}</li>`).join("");
    const steps = (r.plan.steps || []).map((s) =>
      `<tr><td>${esc(s.table)}</td><td>${esc(s.access)}</td><td>${esc(s.key || "-")}</td><td>${s.rows}</td></tr>`).join("");
    return `<div class="review">
      <div class="row">
        <strong>${esc(r.id)}</strong>
        <span class="badge st-${r.status}">${r.status}</span>
        <span class="meta">版本 v${r.version} · 影响行 ${r.affectedRows}</span>
      </div>
      <pre>${esc(r.sql)}</pre>
      <div class="meta">绑定表结构 {${versions(r.schemaVersion)}} · 索引 {${versions(r.indexVersion)}}</div>
      ${r.reopenReason ? `<div class="meta">重开原因：${esc(r.reopenReason)}</div>` : ""}
      <details><summary>执行计划：${esc(r.plan.summary || "")}</summary>
        <table><tr><th>表</th><th>访问</th><th>索引</th><th>行数</th></tr>${steps}</table>
      </details>
      ${missing ? `<div>遗漏条件：<ul>${missing}</ul></div>` : ""}
      ${risks}
      <div class="row">
        <button onclick="reevaluate('${r.id}')">重新评估</button>
      </div>
    </div>`;
  }).join("");
}

function renderRisk(review, rv) {
  const confs = (rv.confirmations || []).map((c) =>
    `<div class="conf ${c.stale ? "stale" : ""}">
       ${esc(c.operator)} → ${c.decision}${c.note ? "（" + esc(c.note) + "）" : ""}
       ${c.stale ? "[已过期]" : ""}${c.conflict ? ' <span class="conflict-tag">[冲突]</span>' : ""}
     </div>`).join("");
  const hasConflict = (rv.confirmations || []).some((c) => c.conflict);
  return `<div class="risk ${hasConflict ? "conflict" : ""}">
    <div><strong class="sev-${rv.severity}">[${esc(rv.severity)}]</strong>
      ${esc(rv.title)} <span class="meta">${esc(rv.id)}</span></div>
    <div class="meta">${esc(rv.explanation)}</div>
    ${confs}
    <div class="row">
      <input id="op-${rv.id}" placeholder="操作者" size="8">
      <input id="note-${rv.id}" placeholder="备注（可选）" size="16">
      <button onclick="confirmRisk('${rv.id}', ${review.version}, 'accept')">接受</button>
      <button onclick="confirmRisk('${rv.id}', ${review.version}, 'dismiss')">驳回</button>
    </div>
  </div>`;
}

function renderArchived(archived) {
  const box = $("archived");
  if (!archived.length) { box.innerHTML = '<p class="meta">暂无归档风险</p>'; return; }
  box.innerHTML = archived.map((rv) => {
    const confs = (rv.confirmations || []).map((c) =>
      `<div class="conf ${c.stale ? "stale" : ""}">${esc(c.operator)} → ${c.decision}
       ${c.stale ? "[已过期]" : ""}${c.conflict ? ' <span class="conflict-tag">[冲突]</span>' : ""}</div>`).join("");
    return `<div class="risk">
      <div><strong class="sev-${rv.severity}">[${esc(rv.severity)}]</strong>
        ${esc(rv.title)} <span class="meta">${esc(rv.id)} · 评审 ${esc(rv.reviewId)}</span></div>
      <div class="meta">${esc(rv.explanation)}</div>${confs}
    </div>`;
  }).join("");
}

async function createReview() {
  try {
    await api("/api/reviews", "POST", { sql: $("sql").value });
    $("sql").value = "";
    toast("评审已创建");
    refresh();
  } catch (e) { toast("创建失败：" + e.message); }
}

async function reevaluate(id) {
  try {
    const diff = await api(`/api/reviews/${id}/reevaluate`, "POST");
    toast("计划差异：" + diff.changes.join("；"));
    refresh();
  } catch (e) { toast("重评估失败：" + e.message); }
}

async function confirmRisk(riskId, baseVersion, decision) {
  const operator = $("op-" + riskId).value.trim();
  const note = $("note-" + riskId).value.trim();
  try {
    const c = await api(`/api/risks/${riskId}/confirmations`, "POST",
      { operator, decision, note, baseVersion });
    toast(c.conflict ? "已记录，但与其他操作者决策冲突" : "确认已记录");
    refresh();
  } catch (e) { toast("确认失败：" + e.message); }
}

async function applyChange() {
  try {
    const res = await api("/api/schema-changes", "POST",
      { table: $("chgTable").value.trim(), kind: $("chgKind").value });
    const box = $("changeResult");
    box.style.display = "block";
    box.textContent = `重开 ${res.reopened} 个评审\n` +
      res.planDiffs.map((d) => `[${d.reviewId}]\n  ` + d.changes.join("\n  ")).join("\n");
    refresh();
  } catch (e) { toast("变更失败：" + e.message); }
}

refresh();
