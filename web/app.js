"use strict";

const state = {
  token: document.getElementById("token").value,
  tenantId: "",
  snapshotId: "",
  snapshotStale: false,
  metrics: [],
};

const $ = (id) => document.getElementById(id);

function toast(message) {
  const el = $("toast");
  el.textContent = message;
  el.classList.add("show");
  setTimeout(() => el.classList.remove("show"), 2600);
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    method: options.method || "GET",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${state.token}`,
    },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

function esc(text) {
  return String(text ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function fieldBlock(label, field) {
  const src = field.source || {};
  return `
    <div class="field">
      <label>${esc(label)}</label>
      <div>${esc(field.value)}</div>
      <div class="src">
        来源：system=${esc(src.system)} · record=${esc(src.recordId)} · version=${esc(src.versionId)}
        · 生效=${esc(src.effectiveFrom)} · hash=${esc(src.hash)} · 抓取=${esc(src.fetchedAt)}
      </div>
    </div>`;
}

function badge(status) {
  return `<span class="badge ${esc(status)}">${esc(status)}</span>`;
}

function renderSnapshot(data) {
  state.tenantId = data.tenantId;
  state.snapshotId = data.snapshot.id;
  state.snapshotStale = Boolean(data.stale);
  state.metrics = data.metrics;
  const staleTag = data.stale ? ' <span class="badge stale">快照已过期</span>' : "";
  $("snapshotBox").innerHTML =
    `租户 <b>${esc(data.tenantId)}</b><br>锁定快照 ${esc(data.snapshot.id)}
     （目录版本 ${data.snapshot.catalogRevision}，权限哈希 ${esc(data.snapshot.permissionHash)}）${staleTag}`;

  $("metricList").innerHTML = data.metrics.map((metric) => {
    const active = metric.versions.find((v) => v.status === "active") || {};
    return `
      <div class="metric">
        <div class="name">${esc(metric.name)} <span class="muted">(${esc(metric.id)})</span></div>
        <div class="meta">生效版本 ${esc(active.id || "-")} · 负责人 ${esc(active.owner || "-")} · ${metric.versions.length} 个版本</div>
        <div class="row">
          <button onclick="askMetric('${esc(metric.id)}')">提问</button>
          <button class="secondary" onclick="askCaliber('${esc(metric.id)}')">追问口径差异</button>
        </div>
        <div class="row" style="margin-top:6px">
          <button class="secondary" onclick="rollback('${esc(metric.id)}')">回滚到旧版本</button>
          <button class="secondary" onclick="changeOwner('${esc(metric.id)}')">变更负责人</button>
          <button class="secondary" onclick="recalc('${esc(metric.id)}')">重算</button>
        </div>
      </div>`;
  }).join("");
}

async function loadCatalog() {
  state.token = $("token").value;
  try {
    const data = await api("/api/metrics");
    renderSnapshot(data);
    await loadHistory();
  } catch (err) {
    toast(err.message);
  }
}

function sideBySideTable(views) {
  if (!views || !views.length) return "";
  const rows = views.map((v) => `
    <tr>
      <td>${esc(v.versionId)}<br>${badge(v.status)}<div class="muted">${esc(v.effectiveFrom)}</div></td>
      <td>${esc(v.definition)}</td>
      <td>${esc(v.formula)}</td>
      <td>${esc(v.owner)}</td>
      <td>${esc(v.value)}</td>
    </tr>`).join("");
  return `
    <table>
      <thead><tr><th>版本</th><th>定义</th><th>公式</th><th>负责人</th><th>当前值</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>`;
}

function renderAnswer(data) {
  const answer = data.answer;
  const stale = answer.stale
    ? `<div class="stale-box">过期标记：${esc(answer.staleReason)}</div>`
    : "";
  const explain = answer.explanation
    ? `<div class="explain">${esc(answer.explanation)}</div>`
    : "";
  $("answerBox").innerHTML = `
    ${stale}
    <div class="muted">答案 ${esc(answer.id)} · 类型 ${esc(answer.kind)} · 快照 ${esc(answer.snapshotId)} · 指标 ${esc(answer.metricId)}</div>
    ${fieldBlock("定义（含来源）", answer.definition)}
    ${fieldBlock("公式（含来源）", answer.formula)}
    ${fieldBlock("负责人（含来源）", answer.owner)}
    ${fieldBlock("生效版本（含来源）", answer.effectiveVersion)}
    <h3 style="margin-bottom:4px">多版本并列（同一租户、同一快照）</h3>
    ${sideBySideTable(answer.sideBySide || data.sideBySide || [])}
    ${explain}`;
}

async function askMetric(metricId) {
  try {
    const data = await api("/api/ask", {
      method: "POST",
      body: { metricId, snapshotId: state.snapshotId },
    });
    state.snapshotId = data.snapshot;
    renderAnswer(data);
    await loadHistory();
    toast("问答已写入 JSON 历史");
  } catch (err) {
    toast(err.message);
  }
}

async function askCaliber(metricId) {
  try {
    const data = await api("/api/caliber", {
      method: "POST",
      body: { metricId, snapshotId: state.snapshotId },
    });
    state.snapshotId = data.snapshot;
    renderAnswer(data);
    await loadHistory();
    toast("口径追问复用了同一锁定快照");
  } catch (err) {
    toast(err.message);
  }
}

async function adminAction(path, body, successMessage) {
  try {
    const data = await api(path, { method: "POST", body });
    toast(successMessage || data.message);
    await loadCatalog();
  } catch (err) {
    toast(err.message);
  }
}

function rollback(metricId) {
  const metric = state.metrics.find((m) => m.id === metricId);
  const oldVersion = metric.versions.find((v) => v.status !== "active");
  if (!oldVersion) {
    toast("该指标没有可回滚的旧版本");
    return;
  }
  adminAction("/api/admin/rollback", { metricId, versionId: oldVersion.id },
    `已回滚到 ${oldVersion.id}，相关历史答案标记过期`);
}

function changeOwner(metricId) {
  const owner = prompt("输入新的负责人：", "新负责人");
  if (!owner) return;
  adminAction("/api/admin/owner", { metricId, owner }, "负责人已变更，相关历史答案标记过期");
}

function recalc(metricId) {
  adminAction("/api/admin/recalc", { metricId });
}

async function loadHistory() {
  try {
    const data = await api("/api/history");
    if (!data.answers.length) {
      $("historyList").innerHTML = '<span class="muted">暂无历史结果</span>';
      return;
    }
    $("historyList").innerHTML = data.answers.map((a) => `
      <div class="history-item">
        ${a.stale ? '<span class="badge stale">过期</span>' : '<span class="badge active">新鲜</span>'}
        <b>${esc(a.metricId)}</b> · ${esc(a.kind)}
        <div class="muted">${esc(a.id)} · 快照 ${esc(a.snapshotId)} · ${esc(a.createdAt)}</div>
        ${a.stale ? `<div class="muted">原因：${esc(a.staleReason)}</div>` : ""}
      </div>`).join("");
  } catch (err) {
    $("historyList").innerHTML = `<span class="muted">${esc(err.message)}</span>`;
  }
}

$("token").addEventListener("change", loadCatalog);
$("refreshBtn").addEventListener("click", loadCatalog);
loadCatalog();
