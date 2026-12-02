/* 依赖清单与许可证治理台 —— 原生 JavaScript，无框架、无构建步骤。 */
"use strict";

const STATUS_LABEL = { pass: "通过", unknown: "未知", risk: "风险" };
const RELATION_LABEL = { direct: "直接依赖", transitive: "传递依赖" };

const state = {
  rows: [],
  apps: [],
  overview: null,
  currentDetail: null,
  currentUpgrade: null,
  selectedOption: null,
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  let data = null;
  try { data = await res.json(); } catch (_) { /* 非 JSON */ }
  if (!res.ok) {
    const msg = (data && data.error) || `请求失败 ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

function esc(v) {
  if (v === null || v === undefined) return "";
  return String(v).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function toast(message, kind = "") {
  const wrap = document.getElementById("toastWrap");
  const el = document.createElement("div");
  el.className = "toast " + kind;
  el.textContent = message;
  wrap.appendChild(el);
  setTimeout(() => { el.style.opacity = "0"; el.style.transition = "opacity .3s"; }, 3600);
  setTimeout(() => el.remove(), 4000);
}

function openModal(id) { document.getElementById(id).hidden = false; }
function closeModal(id) { document.getElementById(id).hidden = true; }

document.querySelectorAll("[data-close]").forEach((btn) => {
  btn.addEventListener("click", () => closeModal(btn.dataset.close));
});
document.querySelectorAll(".modal-mask").forEach((mask) => {
  mask.addEventListener("click", (e) => { if (e.target === mask) mask.hidden = true; });
});

function statusBadge(status) {
  return `<span class="badge badge-${esc(status)}">${STATUS_LABEL[status] || esc(status)}</span>`;
}

function relationBadge(relation) {
  const cls = relation === "direct" ? "badge-info" : "badge-muted";
  return `<span class="badge ${cls}">${RELATION_LABEL[relation] || esc(relation)}</span>`;
}

function licenseCell(row) {
  if (row.license && row.license.spdx) {
    const ver = row.license.version ? ` <span class="dep-ver">v${esc(row.license.version)}</span>` : "";
    return `<span class="lic">${esc(row.license.spdx)}</span>${ver}`;
  }
  return `<span class="lic-missing">缺失许可证</span><div class="dep-ver">状态判定：未知（非通过）</div>`;
}

function renderStats(ov) {
  const sc = ov.statusCounts || {};
  const cards = [
    { num: ov.apps, label: "接入应用" },
    { num: ov.dependencies, label: "依赖目录（含版本）" },
    { num: ov.mappings, label: `映射行（直接 ${ov.directMappings} / 传递 ${ov.transitiveMappings}）` },
    { num: sc.pass || 0, label: "清单行通过", cls: "accent-pass" },
    { num: sc.unknown || 0, label: "未知（缺许可证）", cls: "accent-unknown" },
    { num: sc.risk || 0, label: "风险/异常行", cls: "accent-risk" },
    { num: ov.openRisks, label: "未决历史风险" },
    { num: ov.manualNotes, label: "人工用途说明" },
  ];
  document.getElementById("statsBar").innerHTML = cards.map((c) => `
    <div class="stat-card ${c.cls || ""}">
      <div class="num">${c.num}</div>
      <div class="label">${esc(c.label)}</div>
    </div>`).join("");
}

async function loadOverview() {
  state.overview = await api("/api/overview");
  renderStats(state.overview);
  const health = document.getElementById("healthBadge");
  health.className = "badge badge-pass";
  health.textContent = "Go 1.24 服务在线";
}

async function loadApps() {
  const data = await api("/api/apps");
  state.apps = data.apps || [];
  const filter = document.getElementById("filterApp");
  const current = filter.value;
  filter.innerHTML = `<option value="">全部应用</option>` + state.apps.map((a) =>
    `<option value="${esc(a.app.id)}">${esc(a.app.name)}（${esc(a.app.id)}）</option>`).join("");
  filter.value = current;

  const sugApp = document.getElementById("sugApp");
  sugApp.innerHTML = state.apps.map((a) =>
    `<option value="${esc(a.app.id)}">${esc(a.app.name)}</option>`).join("");
}

function noteCell(row) {
  const note = row.note;
  const tag = note
    ? (note.source === "manual"
      ? `<span class="badge badge-manual">人工</span>`
      : `<span class="badge badge-muted">导入</span>`)
    : `<span class="badge badge-muted">无说明</span>`;
  const text = note && note.text ? esc(note.text) : `<span class="hint">尚未填写用途说明</span>`;
  return `
    <div class="note-cell" data-note-key="${esc(row.appId + "/" + row.depName)}">
      <div class="tag-row">${tag}</div>
      <div class="note-text" data-note-text>${text}</div>
      <div class="note-actions">
        <button class="btn btn-sm" data-action="edit-note">${note ? "编辑说明" : "添加说明"}</button>
      </div>
    </div>`;
}

function riskCell(row) {
  const risks = row.risks || [];
  if (!risks.length) return `<span class="hint">—</span>`;
  const open = risks.filter((r) => r.status === "open").length;
  return `<button class="btn btn-sm" data-action="detail" data-kind="risks">
    ${risks.length} 条${open ? `（${open} 未决）` : "（均已解决）"}</button>`;
}

function anomalyCell(row) {
  const n = (row.anomalies || []).length;
  const s = (row.suggestions || []).length;
  if (!n && !s) return `<span class="hint">无异常</span>`;
  const cls = n ? "btn-sm" : "btn-sm";
  return `<button class="btn ${cls}" data-action="detail" data-kind="anomalies">
    ${n ? `⚠️ 异常 ${n}` : ""}${n && s ? " · " : ""}${s ? `建议 ${s}` : ""}</button>`;
}

function upgradeCell(row) {
  const opts = row.upgradeOptions || [];
  if (!opts.length) return `<span class="hint">—</span>`;
  const versions = opts.map((o) => o.version).join("、");
  return `<button class="btn btn-sm btn-primary" data-action="upgrade"
    data-dep="${esc(row.depName)}">升级（${esc(versions)}）</button>`;
}

function renderManifest() {
  const body = document.getElementById("manifestBody");
  document.getElementById("manifestCount").textContent = `共 ${state.rows.length} 条映射行`;
  if (!state.rows.length) {
    body.innerHTML = `<tr><td colspan="9" class="empty">没有匹配的清单行，可调整过滤条件或导入清单。</td></tr>`;
    return;
  }
  body.innerHTML = state.rows.map((row) => {
    const path = (row.path || []).length > 1
      ? `<div class="path-line">路径：${row.path.map(esc).join(" → ")}</div>` : "";
    const reasons = (row.reasons || []).slice(0, 2).map(esc).join("；");
    return `<tr data-app="${esc(row.appId)}" data-dep="${esc(row.depName)}">
      <td>
        <div style="font-weight:600">${esc(row.appName)}</div>
        <div class="dep-ver">${esc(row.appId)} · ${esc(row.distribution)}</div>
      </td>
      <td>
        <div class="dep-name">${esc(row.depName)}</div>
        <div class="dep-ver">${esc(row.depVersion)}</div>
        ${path}
      </td>
      <td>${relationBadge(row.relation)}<div class="dep-ver">深度 ${row.depth}</div></td>
      <td>${licenseCell(row)}</td>
      <td>${statusBadge(row.status)}<div class="path-line" title="${esc(reasons)}">${reasons ? esc(reasons.slice(0, 46)) + (reasons.length > 46 ? "…" : "") : ""}</div></td>
      <td>${noteCell(row)}</td>
      <td>${riskCell(row)}</td>
      <td>${anomalyCell(row)}</td>
      <td>${upgradeCell(row)}</td>
    </tr>`;
  }).join("");
}

async function loadManifest() {
  const params = new URLSearchParams();
  const appId = document.getElementById("filterApp").value;
  const relation = document.getElementById("filterRelation").value;
  const status = document.getElementById("filterStatus").value;
  const q = document.getElementById("filterQuery").value.trim();
  if (appId) params.set("appId", appId);
  if (relation) params.set("relation", relation);
  if (status) params.set("status", status);
  if (q) params.set("q", q);
  const data = await api("/api/manifest?" + params.toString());
  state.rows = data.rows || [];
  renderManifest();
}

function startEditNote(cell) {
  const key = cell.dataset.noteKey;
  const [appId, depName] = key.split("/");
  const row = state.rows.find((r) => r.appId === appId && r.depName === depName);
  const current = row && row.note ? row.note.text : "";
  const textWrap = cell.querySelector("[data-note-text]");
  textWrap.innerHTML = `<textarea class="note-edit" rows="3">${esc(current)}</textarea>
    <div class="note-actions">
      <button class="btn btn-sm btn-primary" data-action="save-note">保存为人工说明</button>
      <button class="btn btn-sm" data-action="cancel-edit">取消</button>
    </div>`;
}

async function saveNote(cell) {
  const key = cell.dataset.noteKey;
  const slash = key.indexOf("/");
  const appId = key.slice(0, slash);
  const depName = key.slice(slash + 1);
  const text = cell.querySelector(".note-edit").value;
  try {
    await api("/api/notes", { method: "PUT", body: JSON.stringify({ appId, depName, text, updatedBy: "清单页" }) });
    toast("人工用途说明已保存（批量操作不会覆盖）", "ok");
    await Promise.all([loadManifest(), loadOverview()]);
  } catch (err) {
    toast("保存失败：" + err.message, "err");
  }
}

document.getElementById("manifestBody").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-action]");
  if (!btn) return;
  const action = btn.dataset.action;
  const cell = btn.closest(".note-cell");
  if (action === "edit-note" && cell) return startEditNote(cell);
  if (action === "cancel-edit" && cell) { renderManifest(); return; }
  if (action === "save-note" && cell) return saveNote(cell);
  const tr = btn.closest("tr");
  const appId = tr.dataset.app;
  const depName = tr.dataset.dep;
  const row = state.rows.find((r) => r.appId === appId && r.depName === depName);
  if (action === "detail") return openDetail(btn.dataset.kind, row);
  if (action === "upgrade") return openUpgrade(row);
});

let searchTimer = null;
["filterApp", "filterRelation", "filterStatus"].forEach((id) =>
  document.getElementById(id).addEventListener("change", loadManifest));
document.getElementById("filterQuery").addEventListener("input", () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(loadManifest, 250);
});

document.getElementById("btnRefresh").addEventListener("click", async () => {
  await refreshAll();
  toast("已刷新");
});

async function refreshAll() {
  await Promise.all([loadOverview(), loadApps(), loadManifest()]);
  if (document.getElementById("panel-apps").classList.contains("active")) renderAppsTab();
}

function bindTabs() {
  document.getElementById("tabs").addEventListener("click", (e) => {
    const tab = e.target.closest(".tab");
    if (!tab) return;
    document.querySelectorAll(".tab").forEach((t) => t.classList.toggle("active", t === tab));
    const name = tab.dataset.tab;
    document.querySelectorAll(".panel").forEach((p) =>
      p.classList.toggle("active", p.id === "panel-" + name));
    if (name === "apps") renderAppsTab();
    if (name === "snapshots") renderSnapshotsTab();
    if (name === "risks") renderRisksTab();
    if (name === "mock") renderMockTab();
    if (name === "events") renderEventsTab();
  });
}

async function renderAppsTab() {
  const data = await api("/api/apps");
  const grid = document.getElementById("appsGrid");
  grid.innerHTML = (data.apps || []).map(({ app, report }) => {
    const c = report ? report.counts : {};
    const status = report ? report.status : "unknown";
    const rows = (report ? report.rows : []).map((r) => `
      <div style="display:flex;justify-content:space-between;gap:8px;padding:3px 0;border-bottom:1px dashed var(--line)">
        <span class="mono" style="word-break:break-all">${esc(r.depName)}</span>
        ${statusBadge(r.status)}
      </div>`).join("");
    return `<div class="app-card">
      <h3>${esc(app.name)} ${statusBadge(status)}</h3>
      <div class="app-meta">${esc(app.id)} · 负责人 ${esc(app.owner)} · ${esc(app.language)} · 分发形态 ${esc(app.distribution)}</div>
      <div class="app-stats">
        <span class="badge badge-info">直接 ${c.direct || 0}</span>
        <span class="badge badge-muted">传递 ${c.transitive || 0}</span>
        <span class="badge badge-pass">通过 ${c.pass || 0}</span>
        <span class="badge badge-unknown">未知 ${c.unknown || 0}</span>
        <span class="badge badge-risk">风险 ${c.risk || 0}</span>
      </div>
      <div class="hint" style="margin-bottom:6px">最近重算：${esc((app.computedAt || "").replace("T", " ").replace("Z", " UTC"))}</div>
      ${rows || '<div class="empty">暂无映射</div>'}
    </div>`;
  }).join("");
}

async function renderSnapshotsTab() {
  const data = await api("/api/licenses/snapshots");
  document.getElementById("snapshotsBody").innerHTML = (data.snapshots || []).map((s) => {
    const lic = s.license && s.license.spdx
      ? `<span class="lic">${esc(s.license.spdx)}</span>`
      : `<span class="lic-missing">缺失</span>`;
    const ver = s.license ? esc(s.license.version || "—") : "—";
    return `<tr>
      <td class="dep-name">${esc(s.depName)}</td>
      <td class="dep-ver">${esc(s.depVersion)}</td>
      <td>${lic}</td>
      <td>${ver}</td>
      <td><span class="badge badge-muted">${esc(s.source)}</span></td>
      <td class="mono">${esc((s.capturedAt || "").replace("T", " ").replace("Z", ""))}</td>
      <td class="mono" title="${esc(s.licenseTextSha256 || "")}">${s.licenseTextSha256 ? esc(s.licenseTextSha256.slice(0, 12)) + "…" : "—"}</td>
    </tr>`;
  }).join("") || `<tr><td colspan="7" class="empty">暂无许可证快照</td></tr>`;
}

async function renderRisksTab() {
  const data = await api("/api/risks");
  const sevBadge = (s) => `<span class="badge ${s === "high" ? "badge-risk" : s === "medium" ? "badge-unknown" : "badge-info"}">${esc(s)}</span>`;
  document.getElementById("risksBody").innerHTML = (data.risks || []).map((r) => `<tr>
    <td class="mono">${esc(r.id)}</td>
    <td class="dep-name">${esc(r.depName)}</td>
    <td>${sevBadge(r.severity)}</td>
    <td>${esc(r.type)}</td>
    <td>${esc(r.title)}<div class="hint">${esc(r.description)}</div></td>
    <td class="mono">${esc(r.fixedIn || (r.affectedUpTo ? "≤ " + r.affectedUpTo : "—"))}</td>
    <td>${r.status === "open" ? '<span class="badge badge-risk">未决</span>' : '<span class="badge badge-pass">已解决</span>'}</td>
    <td class="mono">${esc((r.discoveredAt || "").slice(0, 10))}</td>
  </tr>`).join("") || `<tr><td colspan="8" class="empty">暂无历史风险</td></tr>`;
}

async function renderMockTab() {
  const data = await api("/api/mock/anomalies");
  document.getElementById("mockAnomalies").innerHTML = (data.anomalies || []).map((a) => `
    <div class="anomaly-item ${esc(a.severity)}">
      <h4>${esc(a.title)} ${`<span class="badge badge-${a.severity === "high" ? "risk" : a.severity === "medium" ? "unknown" : "info"}">${esc(a.severity)}</span>`}
        <span class="mono hint">${esc(a.code)}</span></h4>
      <p>规则：${esc(a.rule)}${a.licenseSpdx ? " · 许可证 " + esc(a.licenseSpdx) : ""}${a.depName ? " · 依赖 " + esc(a.depName) : ""}</p>
      <p>${esc(a.detail)}</p>
      <p><strong>建议：</strong>${esc(a.advice)}</p>
    </div>`).join("");
  const depSel = document.getElementById("sugDep");
  const deps = state.rows.reduce((acc, r) => { if (!acc.includes(r.depName)) acc.push(r.depName); return acc; }, []);
  depSel.innerHTML = deps.map((d) => `<option value="${esc(d)}">${esc(d)}</option>`).join("");
}

function bindMockQuery() {
  document.getElementById("btnSugQuery").addEventListener("click", async () => {
    const appId = document.getElementById("sugApp").value;
    const depName = document.getElementById("sugDep").value;
    const box = document.getElementById("mockSuggestions");
    box.innerHTML = `<div class="hint">查询中…</div>`;
    try {
      const data = await api(`/api/mock/suggestions?appId=${encodeURIComponent(appId)}&depName=${encodeURIComponent(depName)}`);
      box.innerHTML = (data.suggestions || []).length
        ? data.suggestions.map(sugItemHTML).join("")
        : `<div class="empty">该组合暂无 mock 建议</div>`;
    } catch (err) {
      box.innerHTML = `<div class="import-result err">${esc(err.message)}</div>`;
    }
  });
}

function sugItemHTML(s) {
  const cls = s.level === "critical" ? "badge-risk" : s.level === "warning" ? "badge-unknown" : "badge-info";
  return `<div class="sug-item">
    <div class="sug-title"><span class="badge ${cls}">${esc(s.level)}</span>${esc(s.title)}<span class="mono hint">${esc(s.code)}</span></div>
    <p>${esc(s.detail)}</p>
    ${s.action ? `<div class="action">行动：${esc(s.action)}</div>` : ""}
  </div>`;
}

async function renderEventsTab() {
  const data = await api("/api/upgrades");
  const events = (data.events || []).slice().reverse();
  document.getElementById("eventsBody").innerHTML = events.map((ev) => {
    const scope = (ev.recomputedAppIds || []).map((id) => `<span class="scope-chip">${esc(id)}</span>`).join("") || "—";
    const untouched = (ev.untouchedAppIds || []).map((id) => `<span class="scope-chip" style="background:#eef1f5;color:var(--muted)">${esc(id)}</span>`).join("") || "—";
    const protectedKeys = (ev.protectedNoteKeys || []).map((k) => `<span class="scope-chip" style="background:#efe7fd;color:#6d3df0">${esc(k)}</span>`).join("") || "—";
    return `<tr>
      <td class="mono">${esc((ev.at || "").replace("T", " ").replace("Z", ""))}</td>
      <td><span class="badge ${ev.kind === "upgrade" ? "badge-info" : "badge-muted"}">${ev.kind === "upgrade" ? "升级" : "导入"}</span>
          ${ev.depName ? `<div class="dep-name">${esc(ev.depName)}</div><div class="dep-ver">${esc(ev.fromVersion)} → ${esc(ev.toVersion)}</div>` : ""}</td>
      <td style="min-width:260px">${esc(ev.summary)}</td>
      <td>${scope}</td>
      <td>${untouched}</td>
      <td>${protectedKeys}</td>
    </tr>`;
  }).join("") || `<tr><td colspan="6" class="empty">暂无事件</td></tr>`;
}

function openDetail(kind, row) {
  if (!row) return;
  document.getElementById("detailTitle").textContent = `${row.depName} · ${row.appName}`;
  let html = "";
  if (kind === "risks") {
    html = `<div class="detail-section"><h3>历史风险记录（写入 historical_risks.json）</h3>` +
      (row.risks || []).map((r) => `
        <div class="sug-item">
          <div class="sug-title">${esc(r.id)}
            <span class="badge ${r.severity === "high" ? "badge-risk" : "badge-unknown"}">${esc(r.severity)}</span>
            <span class="badge ${r.status === "open" ? "badge-risk" : "badge-pass"}">${r.status === "open" ? "未决" : "已解决"}</span>
          </div>
          <p><strong>${esc(r.title)}</strong></p>
          <p>${esc(r.description)}</p>
          <p class="hint">修复版本：${esc(r.fixedIn || "—")} ｜ 发现：${esc(r.discoveredAt || "")} ｜ 来源：${esc(r.source)}</p>
        </div>`).join("") + `</div>`;
  } else {
    html = `<div class="detail-section"><h3>许可证异常（本地 Mock）</h3>` +
      ((row.anomalies || []).length ? row.anomalies.map((a) => `
        <div class="sug-item">
          <div class="sug-title"><span class="badge badge-risk">${esc(a.severity)}</span>${esc(a.title)}<span class="mono hint">${esc(a.code)}</span></div>
          <p>${esc(a.detail)}</p><div class="action">建议：${esc(a.advice)}</div>
        </div>`).join("") : `<div class="hint">未命中许可证异常规则。</div>`) + `</div>` +
      `<div class="detail-section"><h3>兼容与处置建议（本地 Mock）</h3>` +
      ((row.suggestions || []).length ? row.suggestions.map(sugItemHTML).join("") : `<div class="hint">暂无建议。</div>`) + `</div>`;
  }
  document.getElementById("detailBody").innerHTML = html;
  openModal("detailModal");
}

function openUpgrade(row) {
  state.currentUpgrade = row;
  state.selectedOption = null;
  document.getElementById("upgradeTitle").textContent = `升级 ${row.depName}（当前 ${row.depVersion}）`;
  const opts = row.upgradeOptions || [];
  const body = document.getElementById("upgradeBody");
  if (!opts.length) {
    body.innerHTML = `<div class="import-result err">本地 mock 未提供该依赖的升级目标。</div>`;
  } else {
    body.innerHTML = `<p class="hint">升级仅重算映射到该依赖的受影响应用；其他应用的报告与计算时间保持不变。目标版本许可证与兼容建议由本地 mock 提供。</p>` +
      opts.map((o, i) => `
        <div class="upgrade-option" data-opt="${i}">
          <h4>${esc(o.version)} <span class="badge badge-${o.license && o.license.spdx ? "pass" : "unknown"}">${o.license && o.license.spdx ? esc(o.license.spdx + " " + (o.license.version || "")) : "许可证未知"}</span>
            <span class="hint">${esc(o.releasedAt)}</span></h4>
          <p class="hint">${esc(o.notes)}</p>
          ${(o.suggestions || []).map(sugItemHTML).join("")}
        </div>`).join("");
    body.querySelectorAll(".upgrade-option").forEach((el) => {
      el.addEventListener("click", () => {
        body.querySelectorAll(".upgrade-option").forEach((x) => x.classList.remove("selected"));
        el.classList.add("selected");
        state.selectedOption = opts[Number(el.dataset.opt)];
      });
    });
    body.querySelector(".upgrade-option").click();
  }
  openModal("upgradeModal");
}

document.getElementById("btnConfirmUpgrade").addEventListener("click", async () => {
  const row = state.currentUpgrade;
  const opt = state.selectedOption;
  if (!row || !opt) { toast("请先选择目标版本", "err"); return; }
  const btn = document.getElementById("btnConfirmUpgrade");
  btn.disabled = true;
  try {
    const res = await api("/api/upgrade", {
      method: "POST",
      body: JSON.stringify({ depName: row.depName, targetVersion: opt.version }),
    });
    closeModal("upgradeModal");
    const ev = res.event;
    toast(`升级完成：重算 ${ev.recomputedAppIds.length} 个受影响应用，${ev.untouchedAppIds.length} 个应用未受影响`, "ok");
    await refreshAll();
    if (document.getElementById("panel-events").classList.contains("active")) renderEventsTab();
  } catch (err) {
    toast("升级失败：" + err.message, "err");
  } finally {
    btn.disabled = false;
  }
});

function bindImportModal() {
  const modal = document.getElementById("importModal");
  document.getElementById("btnImport").addEventListener("click", () => {
    document.getElementById("importResult").hidden = true;
    openModal("importModal");
  });
  document.getElementById("importFile").addEventListener("change", (e) => {
    const file = e.target.files[0];
    if (!file) return;
    document.getElementById("fileName").textContent = file.name;
    const reader = new FileReader();
    reader.onload = () => { document.getElementById("importText").value = String(reader.result || ""); };
    reader.readAsText(file);
  });
  document.getElementById("btnLoadSeed").addEventListener("click", async () => {
    const box = document.getElementById("importResult");
    box.hidden = false;
    box.className = "import-result";
    box.textContent = "正在载入内置示例清单…";
    try {
      const res = await api("/api/import/seed", { method: "POST" });
      showImportResult(res);
      await refreshAll();
    } catch (err) {
      box.className = "import-result err";
      box.textContent = "载入失败：" + err.message;
    }
  });
  document.getElementById("btnDoImport").addEventListener("click", async () => {
    const text = document.getElementById("importText").value.trim();
    const box = document.getElementById("importResult");
    if (!text) { toast("请粘贴或选择清单 JSON", "err"); return; }
    box.hidden = false;
    box.className = "import-result";
    box.textContent = "正在导入并建立应用映射…";
    try {
      let parsed;
      try { parsed = JSON.parse(text); } catch (e) { throw new Error("JSON 格式错误：" + e.message); }
      const res = await api("/api/import", { method: "POST", body: JSON.stringify(parsed) });
      showImportResult(res);
      await refreshAll();
    } catch (err) {
      box.className = "import-result err";
      box.textContent = "导入失败：" + err.message;
    }
  });
}

function showImportResult(res) {
  const box = document.getElementById("importResult");
  box.hidden = false;
  box.className = "import-result";
  const protectedKeys = (res.protectedNoteKeys || []);
  box.innerHTML = `✅ ${esc(res.event.summary)}<br/>
    应用 ${res.apps} · 依赖 ${res.dependencies} · 映射 ${res.mappings}（直接 ${res.directMappings} / 传递 ${res.transitiveMappings}）·
    许可证快照 ${res.snapshots} 条 · 用途说明 ${res.notesTotal} 条<br/>
    重算应用：${(res.recomputedAppIds || []).map(esc).join("、")}<br/>
    ${protectedKeys.length
      ? `🛡️ 批量导入保护了 ${protectedKeys.length} 条人工说明，未覆盖：${protectedKeys.map(esc).join("；")}`
      : "没有被保护的人工说明键。"}`;
}

init();

async function init() {
  try {
    await Promise.all([loadOverview(), loadApps()]);
    await loadManifest();
    bindTabs();
    bindImportModal();
    bindMockQuery();
  } catch (err) {
    document.getElementById("healthBadge").className = "badge badge-risk";
    document.getElementById("healthBadge").textContent = "服务离线";
    toast("初始化失败：" + err.message, "err");
  }
}
