"use strict";

const state = {
  role: "reviewer",
  applications: [],
  selectedId: null,
  detail: null,
  materials: [],
  fieldMeta: [],
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const headers = Object.assign({ "X-Role": state.role }, options.headers || {});
  if (options.body) headers["Content-Type"] = "application/json";
  const resp = await fetch(path, {
    method: options.method || "GET",
    headers,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const payload = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    const err = new Error(payload.error || `请求失败 (${resp.status})`);
    err.status = resp.status;
    err.payload = payload;
    throw err;
  }
  return payload;
}

function toast(message, type = "success") {
  const el = $("#toast");
  el.textContent = message;
  el.className = `toast ${type}`;
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 4200);
}

function fmtTime(v) {
  if (!v) return "—";
  return new Date(v).toLocaleString("zh-CN", { hour12: false });
}

function fieldLabel(key) {
  const meta = state.fieldMeta.find((m) => m.key === key);
  return meta ? meta.label : key;
}

function escapeHtml(raw) {
  return String(raw ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[ch]);
}

async function loadApplications() {
  const conflictOnly = $("#conflictOnly").checked;
  const data = await api(`/api/applications?conflict=${conflictOnly}`);
  state.role = data.role;
  state.applications = data.applications;
  renderAppList();
}

function renderAppList() {
  $("#appCount").textContent = `${state.applications.length} 条`;
  const ul = $("#appList");
  ul.innerHTML = "";
  if (state.applications.length === 0) {
    ul.innerHTML = '<li class="empty-hint">没有匹配的申请</li>';
    return;
  }
  for (const app of state.applications) {
    const li = document.createElement("li");
    if (app.applicationId === state.selectedId) li.classList.add("active");
    const statusClass = app.status === "open" ? "status" : `status ${app.status}`;
    li.innerHTML = `
      <div class="row1">
        <span>${escapeHtml(app.applicationId)}</span>
        ${app.hasConflict
          ? '<span class="badge conflict">字段冲突</span>'
          : '<span class="badge ok">无冲突</span>'}
      </div>
      <div class="row2">
        身份：${escapeHtml(app.identityKey)}<br/>
        提交 ${app.submissionCount} 次 · 第 ${app.currentRound} 轮 ·
        已确认 ${app.confirmedFields}/${app.totalFields}
      </div>
      <div class="row2">
        <span class="badge ${statusClass}">${escapeHtml(statusText(app.status))}</span>
        v${app.version} · 更新于 ${fmtTime(app.lastSubmitAt)}
      </div>`;
    li.addEventListener("click", () => selectApplication(app.applicationId));
    ul.appendChild(li);
  }
}

function statusText(s) {
  return {
    open: "审核中",
    awaiting_material: "待补充材料",
    approved: "已通过",
    rejected: "已驳回",
  }[s] || s;
}
async function selectApplication(id) {
  state.selectedId = id;
  renderAppList();
  await loadDetail();
}

async function loadDetail() {
  if (!state.selectedId) return;
  try {
    const [detailResp, insightResp, matResp] = await Promise.all([
      api(`/api/applications/${state.selectedId}`),
      api(`/api/applications/${state.selectedId}/insights`),
      api("/api/materials"),
    ]);
    state.detail = detailResp.application;
    state.materials = matResp.materials;
    $("#emptyHint").hidden = true;
    $("#detail").hidden = false;
    renderDetail(insightResp.insights);
  } catch (err) {
    toast(err.message, "error");
  }
}

function renderDetail(insights) {
  const app = state.detail;
  $("#detailTitle").textContent = `${app.applicationId} · ${statusText(app.status)}`;
  $("#detailMeta").innerHTML =
    `身份标识：${escapeHtml(app.identityKey)} ｜ 提交：${app.submissionIds.join("、")} ｜ ` +
    `首次 ${fmtTime(app.firstSubmitAt)} ｜ 最近 ${fmtTime(app.lastSubmitAt)}`;
  $("#detailVersion").textContent = `v${app.version}（第 ${app.currentRound} 轮）`;
  renderInsights(insights);
  renderFields(app);
  renderMaterials(app);
  renderRounds(app);
  renderHistory(app);
}

function renderInsights(insights) {
  const ul = $("#insightList");
  ul.innerHTML = "";
  if (insights.length === 0) {
    ul.innerHTML = '<li class="low"><span class="insight-type">暂无</span>所有字段均已确认且无风险。</li>';
    return;
  }
  for (const item of insights) {
    const li = document.createElement("li");
    li.className = item.severity;
    const typeText = item.type === "risk" ? "风险" : "待确认";
    li.innerHTML =
      `<span class="insight-type">[${typeText}]</span>${escapeHtml(item.message)}`;
    ul.appendChild(li);
  }
}

function renderFields(app) {
  const body = $("#fieldBody");
  body.innerHTML = "";
  for (const f of app.fields) {
    const tr = document.createElement("tr");
    const chips = f.values.map((v) => {
      const src = f.sourceSubmissions ? f.sourceSubmissions[v] : "";
      const isLatest = v === f.value;
      return `<span class="value-chip ${isLatest ? "latest" : ""}">` +
        `${escapeHtml(v)}<span class="src">${escapeHtml(src || "")}</span></span>`;
    }).join("");
    const statePill = f.confirmed
      ? '<span class="state-pill confirmed">已确认</span>'
      : f.conflicting
        ? '<span class="state-pill conflict">冲突待裁断</span>'
        : '<span class="state-pill pending">待确认</span>';
    const evidence = (f.evidence || []).map((id) => {
      const m = state.materials.find((x) => x.materialId === id);
      const name = m ? m.title : id;
      return `<span class="value-chip">${escapeHtml(name)}</span>`;
    }).join("") || '<span class="src">无</span>';
    const disabled = f.confirmed ? "disabled" : "";
    tr.innerHTML = `
      <td>${escapeHtml(fieldLabel(f.key))}<br/><span class="src">${escapeHtml(f.key)}</span></td>
      <td>${chips}</td>
      <td>${escapeHtml(f.value)}</td>
      <td>${statePill}</td>
      <td>${evidence}</td>
      <td>
        <input class="confirm-value" data-field="${escapeHtml(f.key)}"
          value="${escapeHtml(f.value)}" ${disabled} />
        <input class="confirm-evidence" data-field="${escapeHtml(f.key)}"
          placeholder="材料 ID，逗号分隔" value="${escapeHtml((f.evidence || []).join(","))}" ${disabled} />
        <button class="confirm-btn" data-field="${escapeHtml(f.key)}" ${disabled}>确认字段</button>
      </td>`;
    body.appendChild(tr);
  }
  body.querySelectorAll(".confirm-btn").forEach((btn) => {
    btn.addEventListener("click", () => confirmField(btn.dataset.field));
  });
}

function renderRounds(app) {
  const box = $("#roundList");
  box.innerHTML = "";
  for (const r of app.rounds) {
    const div = document.createElement("li");
    div.innerHTML =
      `<span>第 ${r.round} 轮 · ${escapeHtml(r.reviewer || "未分配")} · ` +
      `${escapeHtml(statusText(r.decision === "pending" ? "open" : r.decision) || r.decision)}</span>` +
      `<span class="src">${fmtTime(r.startedAt)} → ${fmtTime(r.finishedAt)}` +
      `${r.note ? " ｜ " + escapeHtml(r.note) : ""}</span>`;
    box.appendChild(div);
  }
}

function renderHistory(app) {
  const ul = $("#historyList");
  ul.innerHTML = "";
  const history = [...app.history].reverse();
  if (history.length === 0) {
    ul.innerHTML = '<li>暂无版本历史</li>';
    return;
  }
  for (const h of history) {
    const li = document.createElement("li");
    const target = h.field === "*" ? "申请" : fieldLabel(h.field);
    li.innerHTML =
      `<strong>${fmtTime(h.at)}</strong> 第${h.round}轮 · ${escapeHtml(h.actor)} · ` +
      `${escapeHtml(target)} · <code>${escapeHtml(h.action)}</code> ` +
      `${h.before ? `「${escapeHtml(h.before)}」→` : ""} ` +
      `${h.after ? `「${escapeHtml(h.after)}」` : ""} ` +
      `${h.note ? `（${escapeHtml(h.note)}）` : ""}`;
    ul.appendChild(li);
  }
}

function renderMaterials(app) {
  const ul = $("#materialList");
  ul.innerHTML = "";
  const referenced = new Set();
  app.fields.forEach((f) => (f.evidence || []).forEach((id) => referenced.add(id)));
  const staleEvidence = new Set();
  app.conclusions.filter((c) => c.stale).forEach((c) =>
    c.evidence.forEach((id) => staleEvidence.add(id)));

  const list = state.materials.filter((m) => referenced.has(m.materialId) || m.withdrawn);
  if (list.length === 0) {
    ul.innerHTML = "<li>当前申请暂无关联材料</li>";
    return;
  }
  for (const m of list) {
    const li = document.createElement("li");
    if (m.withdrawn) li.classList.add("withdrawn");
    li.innerHTML = `
      <span>
        <strong>${escapeHtml(m.title)}</strong>
        <span class="src">（${escapeHtml(m.materialId)} · ${escapeHtml(m.category)} ·
        ${escapeHtml(m.uploadedBy)} · ${fmtTime(m.uploadedAt)}）</span>
        ${m.withdrawn
          ? `<span class="stale-note">已撤回：${escapeHtml(m.withdrawNote || "")}</span>`
          : ""}
        ${staleEvidence.has(m.materialId) ? '<span class="stale-note">引用它的结论已失效</span>' : ""}
      </span>
      ${m.withdrawn ? "" : `<button data-id="${escapeHtml(m.materialId)}">撤回材料</button>`}`;
    const btn = li.querySelector("button");
    if (btn) btn.addEventListener("click", () => withdrawMaterial(m.materialId));
    ul.appendChild(li);
  }
}

async function confirmField(field) {
  const app = state.detail;
  const valueInput = document.querySelector(`.confirm-value[data-field="${field}"]`);
  const evidenceInput = document.querySelector(`.confirm-evidence[data-field="${field}"]`);
  const evidence = evidenceInput.value.split(",").map((s) => s.trim()).filter(Boolean);
  try {
    const resp = await api(`/api/applications/${app.applicationId}/confirm`, {
      method: "POST",
      body: {
        field,
        value: valueInput.value,
        evidence,
        reviewer: "reviewer-lin",
        note: "逐项对照后确认",
        version: app.version,
      },
    });
    state.detail = resp.application;
    toast(`字段「${fieldLabel(field)}」已确认，版本更新为 v${resp.application.version}`);
    await refreshAll();
  } catch (err) {
    handleActionError(err);
  }
}

async function submitDecision(ev) {
  ev.preventDefault();
  const form = ev.target;
  const app = state.detail;
  try {
    const resp = await api(`/api/applications/${app.applicationId}/decision`, {
      method: "POST",
      body: {
        decision: form.elements.decision.value,
        reviewer: form.elements.reviewer.value,
        note: form.elements.note.value,
        version: app.version,
      },
    });
    state.detail = resp.application;
    toast("本轮结论已提交");
    form.reset();
    form.elements.reviewer.value = "reviewer-lin";
    await refreshAll();
  } catch (err) {
    handleActionError(err);
  }
}

async function submitSupplement(ev) {
  ev.preventDefault();
  const form = ev.target;
  const app = state.detail;
  const updates = [];
  if (form.elements.field.value.trim()) {
    updates.push({
      field: form.elements.field.value.trim(),
      value: form.elements.value.value,
    });
  }
  try {
    const resp = await api(`/api/applications/${app.applicationId}/supplement`, {
      method: "POST",
      body: {
        title: form.elements.title.value,
        category: form.elements.category.value,
        uploadedBy: form.elements.uploadedBy.value,
        note: "申请人补充材料",
        version: app.version,
        updates,
      },
    });
    state.detail = resp.application;
    toast("补充材料已登记，仅未确认字段被更新");
    form.reset();
    form.elements.uploadedBy.value = "applicant";
    await refreshAll();
  } catch (err) {
    handleActionError(err);
  }
}

async function withdrawMaterial(materialId) {
  if (!confirm(`确认撤回材料 ${materialId}？仅引用它的结论会失效。`)) return;
  try {
    await api("/api/materials/withdraw", {
      method: "POST",
      body: { materialId, actor: "admin", note: "材料提供方申请撤回" },
    });
    toast("材料已撤回，相关结论已标记失效");
    await refreshAll();
  } catch (err) {
    handleActionError(err);
  }
}

// handleActionError 对 409 版本冲突给出明确提示并重新加载，
// 让审核人员看到其他并发审核人员的最新修改后再操作。
function handleActionError(err) {
  if (err.status === 409) {
    toast(`并发冲突：${err.message}。页面已刷新为最新版本，请重新审核。`, "error");
    refreshAll();
    return;
  }
  toast(err.message, "error");
}

async function refreshAll() {
  await loadApplications();
  if (state.selectedId) await loadDetail();
}

async function init() {
  state.fieldMeta = await api("/api/meta/fields");
  $("#roleSelect").addEventListener("change", async (ev) => {
    state.role = ev.target.value;
    await refreshAll();
    toast(`已切换到角色视图：${ev.target.selectedOptions[0].text}`);
  });
  $("#conflictOnly").addEventListener("change", loadApplications);
  $("#refreshBtn").addEventListener("click", refreshAll);
  $("#decisionForm").addEventListener("submit", submitDecision);
  $("#supplementForm").addEventListener("submit", submitSupplement);
  await loadApplications();
}

init().catch((err) => toast(err.message, "error"));
