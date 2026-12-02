"use strict";

const state = {
  bootstrap: null,
  actorId: localStorage.getItem("prapproval_actor") || "",
  tab: "create",
  items: [{ sku: "", qty: 1 }],
  candidates: [],
  selectedCandidate: "",
  risk: null,
  requisitions: [],
  selectedReqId: null,
  detail: null,
  events: [],
  pollTimer: null,
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function yuan(cents) {
  const n = Number(cents || 0);
  const sign = n < 0 ? "-" : "";
  const abs = Math.abs(n);
  return sign + (abs / 100).toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function timeText(ts) {
  if (!ts) return "";
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return esc(ts);
  const p = (x) => String(x).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

async function api(path, options = {}) {
  const opts = { headers: {}, ...options };
  if (opts.body !== undefined && typeof opts.body !== "string") {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(opts.body);
  }
  const res = await fetch(path, opts);
  let payload = null;
  try { payload = await res.json(); } catch { payload = {}; }
  if (!res.ok) {
    const message = payload.message || `请求失败（HTTP ${res.status}）`;
    const err = new Error(message);
    err.status = res.status;
    err.code = payload.error;
    throw err;
  }
  return payload;
}

let toastTimer = null;
function toast(message, kind = "") {
  const el = $("#toast");
  el.textContent = message;
  el.className = `toast show ${kind}`;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.className = "toast"; }, 3200);
}

function statusBadge(status) {
  const labels = {
    pending: "审批中", approved: "已通过", rejected: "已驳回",
    withdrawn: "已撤回", blocked: "额度阻断",
  };
  return `<span class="badge ${esc(status)}">${esc(labels[status] || status)}</span>`;
}

function riskBadge(level) {
  const labels = { low: "低风险", medium: "中风险", high: "高风险" };
  return `<span class="badge ${esc(level)}">${esc(labels[level] || level)}</span>`;
}

function personName(id) {
  const p = state.bootstrap?.roster.people.find((x) => x.id === id);
  return p ? p.name : id;
}

function currentActor() {
  return state.bootstrap?.roster.people.find((p) => p.id === state.actorId) || null;
}

function switchTab(tab) {
  state.tab = tab;
  $$(".tab").forEach((b) => b.classList.toggle("active", b.dataset.tab === tab));
  $$(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${tab}`));
  if (tab === "board") { loadRequisitions(); }
  if (tab === "admin") { loadAdmin(); loadEvents(); }
  setupPolling();
}

function setupTabs() {
  $("#tabs").addEventListener("click", (e) => {
    const btn = e.target.closest(".tab");
    if (btn) switchTab(btn.dataset.tab);
  });
}

function renderActorSelect() {
  const select = $("#actorSelect");
  select.innerHTML = state.bootstrap.roster.people
    .map((p) => `<option value="${esc(p.id)}">${esc(p.name)} · ${esc(p.department)}（${p.kind === "approver" ? "审批人" : "申请人"}）</option>`)
    .join("");
  if (!state.actorId || !state.bootstrap.roster.people.some((p) => p.id === state.actorId)) {
    state.actorId = "u_zhang";
  }
  select.value = state.actorId;
  select.onchange = () => {
    state.actorId = select.value;
    localStorage.setItem("prapproval_actor", state.actorId);
    if (state.tab === "board" && state.selectedReqId) renderDetail();
  };
}

async function loadBootstrap() {
  state.bootstrap = await api("/api/bootstrap");
  renderActorSelect();
  renderCreateFormStatic();
  renderAdminStatic();
  await refreshPreview();
}

function setupPolling() {
  clearInterval(state.pollTimer);
  state.pollTimer = setInterval(async () => {
    if (document.hidden) return;
    if (state.tab === "board") {
      await loadRequisitions({ silent: true });
      if (state.selectedReqId) await loadDetail({ silent: true });
    } else if (state.tab === "admin") {
      await loadEvents({ silent: true });
    }
  }, 5000);
}

document.addEventListener("DOMContentLoaded", async () => {
  setupTabs();
  setupCreateForm();
  setupBoard();
  setupAdmin();
  try {
    await loadBootstrap();
  } catch (err) {
    toast(`初始化失败：${err.message}`, "err");
  }
  setupPolling();
});

// ---------- 新建申请 ----------

function renderCreateFormStatic() {
  const bs = state.bootstrap;
  const applicantSelect = $("#fApplicant");
  applicantSelect.innerHTML = bs.roster.people
    .filter((p) => p.kind === "applicant")
    .map((p) => `<option value="${esc(p.id)}">${esc(p.name)}（${esc(p.department)}）</option>`)
    .join("");

  const budgetSelect = $("#fBudget");
  const activeBudgets = bs.budgets.filter((b) => b.active);
  budgetSelect.innerHTML = activeBudgets.map((b) =>
    `<option value="${esc(b.id)}">${esc(b.name)} · ${esc(b.id)} · 总额 ¥${yuan(b.total_cents)} · 可用 ¥${yuan(b.available_cents)}</option>`
  ).join("");
  if (!budgetSelect.value && activeBudgets.length) budgetSelect.value = activeBudgets[0].id;

  renderItemRows();
  updateBudgetHint();
}

function setupCreateForm() {
  $("#addItemBtn").addEventListener("click", () => {
    state.items.push({ sku: "", qty: 1 });
    renderItemRows();
  });
  $("#itemRows").addEventListener("change", (e) => {
    const row = e.target.closest(".item-row");
    const idx = Number(row.dataset.index);
    if (e.target.classList.contains("row-sku")) {
      state.items[idx].sku = e.target.value;
    } else if (e.target.classList.contains("row-qty")) {
      state.items[idx].qty = Math.max(1, Number(e.target.value) || 1);
    }
    updateRowDisplay(idx);
    schedulePreview();
  });
  $("#itemRows").addEventListener("input", (e) => {
    if (e.target.classList.contains("row-qty")) {
      const row = e.target.closest(".item-row");
      const idx = Number(row.dataset.index);
      state.items[idx].qty = Math.max(1, Number(e.target.value) || 1);
      updateRowDisplay(idx);
      schedulePreview();
    }
  });
  $("#itemRows").addEventListener("click", (e) => {
    const btn = e.target.closest(".row-remove");
    if (!btn) return;
    const idx = Number(btn.closest(".item-row").dataset.index);
    state.items.splice(idx, 1);
    if (state.items.length === 0) state.items.push({ sku: "", qty: 1 });
    renderItemRows();
    schedulePreview();
  });
  $("#fBudget").addEventListener("change", updateBudgetHint);
  $("#reqForm").addEventListener("submit", handleSubmit);
}

function catalogBySku(sku) {
  return state.bootstrap?.catalog.find((c) => c.sku === sku) || null;
}

function renderItemRows() {
  const catalog = state.bootstrap?.catalog || [];
  $("#itemRows").innerHTML = state.items.map((item, idx) => {
    const cat = catalogBySku(item.sku);
    const lineTotal = cat ? cat.price_cents * item.qty : 0;
    const options = ['<option value="">选择目录物品…</option>']
      .concat(catalog.map((c) =>
        `<option value="${esc(c.sku)}" ${c.sku === item.sku ? "selected" : ""}>${esc(c.name)}（${esc(c.sku)} · ¥${yuan(c.price_cents)}/${esc(c.unit)}）</option>`))
      .join("");
    return `<div class="item-row" data-index="${idx}">
      <div class="cell-sku">
        <span class="cell-label">物品目录（提交时快照价格）</span>
        <select class="row-sku">${options}</select>
      </div>
      <div>
        <span class="cell-label">数量</span>
        <input type="number" class="row-qty" min="1" step="1" value="${item.qty}">
      </div>
      <div>
        <span class="cell-label">目录单价</span>
        <div class="cell-price" style="padding-top:9px;font-weight:600">${cat ? `¥${yuan(cat.price_cents)}` : "—"}</div>
      </div>
      <div class="line-total">${cat ? `¥${yuan(lineTotal)}` : "—"}</div>
      <button type="button" class="icon-btn row-remove" title="删除此行">✕</button>
    </div>`;
  }).join("");
  updateFormTotal();
}

function updateRowDisplay(idx) {
  const row = $$("#itemRows .item-row")[idx];
  if (!row) return;
  const item = state.items[idx];
  const cat = catalogBySku(item.sku);
  const cells = row.children;
  cells[2].querySelector(".cell-price").textContent = cat ? `¥${yuan(cat.price_cents)}` : "—";
  cells[3].textContent = cat ? `¥${yuan(cat.price_cents * item.qty)}` : "—";
  updateFormTotal();
  updateBudgetHint();
}

function validItems() {
  return state.items
    .filter((it) => it.sku && it.qty > 0)
    .map((it) => ({ sku: it.sku, quantity: it.qty }));
}

function updateFormTotal() {
  const total = validItems().reduce((sum, it) => {
    const cat = catalogBySku(it.sku);
    return sum + (cat ? cat.price_cents * it.quantity : 0);
  }, 0);
  $("#formTotal").textContent = `¥${yuan(total)}`;
  return total;
}

function selectedBudget() {
  const id = $("#fBudget").value;
  return state.bootstrap?.budgets.find((b) => b.id === id) || null;
}

function updateBudgetHint() {
  const hint = $("#budgetHint");
  const total = updateFormTotal();
  const b = selectedBudget();
  if (!b) { hint.className = "hint"; hint.textContent = ""; return; }
  if (total === 0) {
    hint.className = "hint";
    hint.textContent = `预算 ${b.id}：总额 ¥${yuan(b.total_cents)}，当前可用 ¥${yuan(b.available_cents)}`;
    return;
  }
  if (total > b.available_cents) {
    hint.className = "hint err";
    hint.textContent = `预算不足：本单 ¥${yuan(total)} 超过可用 ¥${yuan(b.available_cents)}（提交将被服务端拒绝）`;
  } else {
    hint.className = "hint";
    hint.textContent = `预算校验通过：本单 ¥${yuan(total)}，预留后剩余可用 ¥${yuan(b.available_cents - total)}`;
  }
}

let previewTimer = null;
function schedulePreview() {
  clearTimeout(previewTimer);
  previewTimer = setTimeout(refreshPreview, 350);
}

async function refreshPreview() {
  const items = validItems();
  const riskPanel = $("#riskPanel");
  const candidateList = $("#candidateList");
  if (items.length === 0) {
    state.risk = null; state.candidates = []; state.selectedCandidate = "";
    riskPanel.innerHTML = '<p class="muted">选择物品后显示风险评估…</p>';
    candidateList.innerHTML = '<p class="muted">添加物品后自动获取路径候选…</p>';
    return;
  }
  try {
    const [risk, paths] = await Promise.all([
      api("/api/mock/price-risk", { method: "POST", body: { items } }),
      api("/api/mock/path-candidates", { method: "POST", body: { items } }),
    ]);
    state.risk = risk;
    state.candidates = paths.candidates;
    const stillValid = state.candidates.find((c) => c.id === state.selectedCandidate && c.eligible);
    const recommended = state.candidates.find((c) => c.recommended && c.eligible) || state.candidates.find((c) => c.eligible);
    state.selectedCandidate = (stillValid || recommended || {}).id || "";
    renderRisk(risk);
    renderCandidates();
    updateBudgetHint();
  } catch (err) {
    riskPanel.innerHTML = `<p class="muted">风险评估失败：${esc(err.message)}</p>`;
    candidateList.innerHTML = `<p class="muted">路径候选获取失败：${esc(err.message)}</p>`;
  }
}

function renderRisk(risk) {
  const panel = $("#riskPanel");
  const itemsHtml = risk.flags.map((f) => `
    <div class="risk-item ${esc(f.level)}">
      <div class="risk-top">
        <span>${esc(f.name)} <span class="muted">${esc(f.sku)}</span></span>
        ${riskBadge(f.level)}
      </div>
      <div class="muted" style="margin-top:3px">快照单价 ¥${yuan(f.snapshot_price_cents)} · mock 参考价 ¥${yuan(f.market_ref_cents)} · 偏离 ${f.drift_bps} bps</div>
      <div style="margin-top:3px">${esc(f.reason)}</div>
    </div>`).join("");
  panel.innerHTML = `
    <div class="risk-top" style="margin-bottom:8px"><span>合计 <b>¥${yuan(risk.total_cents)}</b></span>${riskBadge(risk.top_level)}<span class="muted">最高风险</span></div>
    ${itemsHtml}`;
}

function renderCandidates() {
  const wrap = $("#candidateList");
  wrap.innerHTML = state.candidates.map((c) => {
    const selected = c.id === state.selectedCandidate;
    const cls = ["candidate", selected ? "selected" : "", c.eligible ? "" : "disabled"].join(" ");
    const chips = c.steps.map((s) => `<span class="step-chip">${esc(s.seq)}. ${esc(s.role_label)} · ${esc(roleAssignee(s.role))}</span>`).join("");
    const reasons = (c.match_reasons || []).map((r) => `<li>${esc(r)}</li>`).join("");
    const tag = c.recommended ? '<span class="rec">推荐</span>'
      : c.eligible ? "" : `<span class="no">不可选</span>`;
    const blocked = c.eligible ? "" : `<div class="rev-reason">${esc(c.ineligible_reason || "当前申请不满足该路径条件")}</div>`;
    return `<label class="${cls}">
      <input type="radio" name="candidate" value="${esc(c.id)}" ${selected ? "checked" : ""} ${c.eligible ? "" : "disabled"} style="margin-right:6px">
      <span class="candidate-head">${tag}${esc(c.name)}<span class="muted" style="font-weight:400">（约 ${c.estimated_hours} 小时）</span></span>
      <div class="candidate-steps">${chips}</div>
      <div class="muted">${esc(c.summary)}</div>
      ${blocked}
      <ul class="candidate-reasons">${reasons}</ul>
    </label>`;
  }).join("");
  wrap.querySelectorAll('input[name="candidate"]').forEach((radio) => {
    radio.addEventListener("change", () => {
      state.selectedCandidate = radio.value;
      renderCandidates();
    });
  });
}

function roleAssignee(role) {
  const id = state.bootstrap?.roster.assignments[role];
  return id ? personName(id) : "未配置";
}

async function handleSubmit(e) {
  e.preventDefault();
  const msg = $("#formMsg");
  msg.className = "form-msg";
  msg.textContent = "";
  const title = $("#fTitle").value.trim();
  const applicantId = $("#fApplicant").value;
  const budgetVersionId = $("#fBudget").value;
  const items = validItems();
  if (!title) return showFormMsg("请填写申请标题", false);
  if (items.length === 0) return showFormMsg("请至少添加一个有效物品行", false);
  if (!state.selectedCandidate) return showFormMsg("请选择一条审批路径候选", false);
  const btn = $("#submitBtn");
  btn.disabled = true;
  btn.textContent = "提交中…";
  try {
    const req = await api("/api/requisitions", {
      method: "POST",
      body: { title, applicant_id: applicantId, budget_version_id: budgetVersionId, candidate_id: state.selectedCandidate, items },
    });
    showFormMsg(`提交成功：${req.id}，已预留额度`, true);
    toast(`申请 ${req.id} 提交成功，路径已生成`, "ok");
    $("#fTitle").value = "";
    state.items = [{ sku: "", qty: 1 }];
    state.selectedCandidate = "";
    renderItemRows();
    refreshPreview();
    switchTab("board");
    state.selectedReqId = req.id;
    await loadRequisitions();
    await loadDetail();
  } catch (err) {
    showFormMsg(err.message, false);
    toast(err.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = "提交申请并预留额度";
  }
}

function showFormMsg(text, ok) {
  const msg = $("#formMsg");
  msg.textContent = text;
  msg.className = `form-msg ${ok ? "ok" : "err"}`;
}

// ---------- 审批工作台 ----------

function setupBoard() {
  $("#refreshListBtn").addEventListener("click", async () => {
    await loadRequisitions();
    if (state.selectedReqId) await loadDetail();
    toast("列表已刷新");
  });
  $("#reqList").addEventListener("click", (e) => {
    const item = e.target.closest(".req-item");
    if (!item) return;
    state.selectedReqId = item.dataset.id;
    renderReqList();
    loadDetail();
  });
  $("#reqDetail").addEventListener("click", (e) => {
    const btn = e.target.closest("[data-action]");
    if (!btn) return;
    if (btn.dataset.action === "approve" || btn.dataset.action === "reject") {
      handleApproval(btn.dataset.action);
    } else if (btn.dataset.action === "withdraw") {
      handleWithdraw();
    }
  });
}

async function loadRequisitions({ silent = false } = {}) {
  try {
    const data = await api("/api/requisitions");
    state.requisitions = data.requisitions || [];
    renderReqList();
  } catch (err) {
    if (!silent) toast(`加载申请列表失败：${err.message}`, "err");
  }
}

function currentStepSummary(req) {
  const rev = req.paths.find((p) => p.revision === req.active_revision);
  if (!rev) return "无活跃路径";
  const step = rev.steps.find((s) => s.status === "pending");
  if (!step) return "环节已全部处理";
  return `待 ${step.role_label} · ${step.approver_name}`;
}

function renderReqList() {
  const wrap = $("#reqList");
  if (state.requisitions.length === 0) {
    wrap.innerHTML = '<p class="muted">还没有采购申请，去「新建申请」提交第一张吧。</p>';
    return;
  }
  wrap.innerHTML = state.requisitions.map((req) => `
    <div class="req-item ${req.id === state.selectedReqId ? "selected" : ""}" data-id="${esc(req.id)}">
      <div class="ri-top">
        <span class="ri-id">${esc(req.id)}</span>
        ${statusBadge(req.status)}
      </div>
      <div class="ri-title">${esc(req.title)}</div>
      <div class="ri-meta">
        <span>¥${yuan(req.catalog_snapshot.total_cents)} · ${esc(req.applicant_name)}</span>
        <span>${esc(currentStepSummary(req))}</span>
      </div>
      <div class="ri-meta"><span>${esc(req.budget_version_id)}</span><span>${timeText(req.created_at)}</span></div>
    </div>`).join("");
}

async function loadDetail({ silent = false } = {}) {
  if (!state.selectedReqId) return;
  const draftComment = $("#approvalComment")?.value || "";
  try {
    state.detail = await api(`/api/requisitions/${encodeURIComponent(state.selectedReqId)}`);
    renderDetail();
    if (draftComment) {
      const textarea = $("#approvalComment");
      if (textarea) textarea.value = draftComment;
    }
  } catch (err) {
    if (err.status === 404) {
      state.selectedReqId = null;
      state.detail = null;
      $("#reqDetail").innerHTML = '<div class="empty-state"><div class="empty-icon">📋</div><p>申请不存在或已被清理</p></div>';
      renderReqList();
      return;
    }
    if (!silent) toast(`加载详情失败：${err.message}`, "err");
  }
}

function renderDetail() {
  const d = state.detail;
  if (!d) return;
  const req = d;
  $("#reqDetail").innerHTML = `
    <div class="card">
      <div class="detail-head">
        <div>
          <h2>${esc(req.title)} <span class="muted" style="font-size:13px;font-weight:400">${esc(req.id)}</span></h2>
          <div class="detail-meta">
            <span>申请人：<b>${esc(req.applicant_name)}</b>（${esc(req.department)}）</span>
            <span>预算：${esc(req.budget_id)} / <b>${esc(req.budget_version_id)}</b></span>
            <span>提交时间：${timeText(req.submitted_at)}</span>
            <span>当前轮次：第 ${req.active_revision} 轮</span>
          </div>
        </div>
        ${statusBadge(req.status)}
      </div>
      ${actionBarHtml(req)}
    </div>
    <div class="detail-grid">
      <div>
        <div class="card">
          <h2>目录价格快照 <span class="muted" style="font-weight:400;font-size:12px">${esc(req.catalog_snapshot.snapshot_id)} · ${timeText(req.catalog_snapshot.taken_at)}</span></h2>
          <table class="data">
            <thead><tr><th>物品</th><th class="num">快照单价</th><th class="num">数量</th><th class="num">小计</th></tr></thead>
            <tbody>
              ${req.catalog_snapshot.items.map((it) => `<tr>
                <td>${esc(it.name)}<div class="muted">${esc(it.sku)} · ${esc(it.category)} · ${esc(it.unit)}</div></td>
                <td class="num">¥${yuan(it.unit_price_cents)}</td>
                <td class="num">${it.quantity}</td>
                <td class="num">¥${yuan(it.line_total_cents)}</td>
              </tr>`).join("")}
            </tbody>
            <tfoot><tr><th colspan="3" style="text-align:right">快照合计（已锁定）</th><th class="num">¥${yuan(req.catalog_snapshot.total_cents)}</th></tr></tfoot>
          </table>
        </div>
        <div class="card">
          <h2>价格风险评估 <span class="muted" style="font-weight:400;font-size:12px">本地 mock</span></h2>
          ${riskFlagsHtml(req.risk_flags)}
        </div>
      </div>
      <div>
        <div class="card">
          <h2>审批路径与轮次</h2>
          ${req.paths.slice().reverse().map((rev) => revisionHtml(rev, d.opinions)).join("")}
        </div>
        <div class="card">
          <h2>审批意见历史 <span class="muted" style="font-weight:400;font-size:12px">只追加 · 不可改写</span></h2>
          ${opinionsHtml(d.opinions)}
        </div>
        <div class="card">
          <h2>预算预留额度</h2>
          ${reservationsHtml(d.reservations)}
        </div>
      </div>
    </div>`;
}

function riskFlagsHtml(flags) {
  if (!flags || flags.length === 0) return '<p class="muted">无风险标记</p>';
  return flags.map((f) => `
    <div class="risk-item ${esc(f.level)}">
      <div class="risk-top">
        <span>${esc(f.name)} <span class="muted">${esc(f.sku)}</span></span>
        ${riskBadge(f.level)}
      </div>
      <div class="muted" style="margin-top:3px">快照 ¥${yuan(f.snapshot_price_cents)} / mock 参考 ¥${yuan(f.market_ref_cents)} / 偏离 ${f.drift_bps} bps</div>
      <div style="margin-top:3px">${esc(f.reason)}</div>
    </div>`).join("");
}

function revisionHtml(rev, opinions) {
  const active = rev.status === "active";
  const steps = rev.steps.map((step) => {
    const icon = step.status === "approved" ? "✓" : step.status === "rejected" ? "✕" : "○";
    const op = opinions.find((o) => o.id === step.opinion_id);
    return `<li>
      <span class="step-dot ${esc(step.status)}">${icon}</span>
      <div class="step-main">
        <div class="step-name">第 ${step.seq} 环节 · ${esc(step.role_label)} <span class="muted">（${esc(step.role)}）</span></div>
        <div class="step-sub">审批人：${esc(step.approver_name)}（${esc(step.approver_id)}） · 状态：${stepStatusText(step.status)}${op && op.created_at ? ` · ${timeText(op.created_at)}` : ""}</div>
        ${op && op.comment ? `<div class="opinion ${op.decision === "reject" ? "reject" : ""}" style="margin-top:6px"><div class="op-body">${esc(op.comment)}</div></div>` : ""}
      </div>
    </li>`;
  }).join("");
  const invalidNote = active ? "" : `<p class="rev-reason old">已于 ${timeText(rev.invalidated_at)} 失效：${esc(rev.invalidate_reason || "预算或审批人变化")}</p>`;
  return `<div class="revision ${active ? "" : "invalidated"}">
    <div class="rev-head">
      <span class="rev-title">第 ${rev.revision} 轮 · ${esc(rev.candidate_name)} <span class="muted" style="font-weight:400;font-size:12px">${esc(rev.candidate_id)}</span></span>
      <span class="badge ${esc(rev.status)}">${active ? "当前有效" : "已失效重算"}</span>
    </div>
    <div class="step-sub">绑定预算版本：${esc(rev.budget_version_id)} · 生成于 ${timeText(rev.created_at)}</div>
    ${invalidNote}
    <ul class="timeline">${steps}</ul>
  </div>`;
}

function stepStatusText(status) {
  return { pending: "待审批", approved: "已同意", rejected: "已驳回" }[status] || status;
}

function opinionsHtml(opinions) {
  if (!opinions || opinions.length === 0) return '<p class="muted">暂无审批意见</p>';
  return opinions.map((o) => `
    <div class="opinion ${o.decision === "reject" ? "reject" : ""}">
      <div class="op-head">
        <span class="badge ${o.decision === "approve" ? "approved" : "rejected"}">${o.decision === "approve" ? "同意" : "驳回"}</span>
        <b>${esc(o.approver_name)}</b>（${esc(o.approver_id)}）
        <span>第 ${o.revision} 轮 · 环节 ${o.seq} ${esc(o.role)}</span>
        <span style="margin-left:auto">${timeText(o.created_at)}</span>
      </div>
      <div class="op-body">${esc(o.comment || "（未填写文字意见）")}</div>
    </div>`).join("");
}

function reservationsHtml(reservations) {
  if (!reservations || reservations.length === 0) return '<p class="muted">暂无预留记录</p>';
  const statusText = { held: "占用中", committed: "已转正式占用", released: "已释放" };
  return reservations.map((r) => `
    <div class="reservation-row">
      <div>
        <b>${esc(r.id)}</b> · ${esc(r.budget_version_id)}<br>
        <span class="muted">${esc(r.reason)}${r.released_at ? ` · 释放于 ${timeText(r.released_at)}` : ""}</span>
      </div>
      <div style="text-align:right">
        <b>¥${yuan(r.amount_cents)}</b><br>
        <span class="badge ${r.status === "held" ? "pending" : r.status === "committed" ? "approved" : "withdrawn"}">${statusText[r.status] || r.status}</span>
      </div>
    </div>`).join("");
}

function actionBarHtml(req) {
  const actor = currentActor();
  if (req.status === "pending") {
    const rev = req.paths.find((p) => p.revision === req.active_revision);
    const step = rev ? rev.steps.find((s) => s.status === "pending") : null;
    if (actor && step && actor.id === step.approver_id) {
      return `<div class="action-bar">
        <div><b>当前轮到你审批：</b>${esc(step.role_label)}（第 ${step.seq} 环节）</div>
        <textarea id="approvalComment" placeholder="填写审批意见（驳回时必填；意见写入 JSON 且不可改写）"></textarea>
        <div class="action-btns">
          <button class="btn btn-ok" data-action="approve">✓ 同意</button>
          <button class="btn btn-danger" data-action="reject">✕ 驳回</button>
          <span class="muted">操作人：${esc(actor.name)}（${esc(actor.id)}）</span>
        </div>
      </div>`;
    }
    if (actor && actor.id === req.applicant_id) {
      return `<div class="action-bar flow">
        <div><b>申请人操作：</b>申请仍在审批中，撤回将立即释放预算预留额度。</div>
        <div class="action-btns" style="margin-top:8px">
          <button class="btn btn-ghost" data-action="withdraw">撤回申请并释放额度</button>
          <span class="muted">操作人：${esc(actor.name)}（${esc(actor.id)}）</span>
        </div>
      </div>`;
    }
    const who = step ? `${step.role_label} · ${step.approver_name}（${step.approver_id}）` : "无";
    return `<div class="action-bar flow">
      <p style="margin:0">当前环节等待 <b>${esc(who)}</b> 处理。请在右上角「当前操作人」切换为该审批人，或切换为申请人 ${esc(req.applicant_name)} 后撤回。</p>
    </div>`;
  }
  if (req.status === "blocked") {
    return `<div class="action-bar" style="background:#fff7ed;border-color:#fed7aa">
      <b>额度阻断：</b>${esc(req.status_reason || "预算或路径重算失败")}
      ${actor && actor.id === req.applicant_id ? '<div class="action-btns" style="margin-top:8px"><button class="btn btn-ghost" data-action="withdraw">撤回申请</button></div>' : ""}
    </div>`;
  }
  return `<div class="action-bar flow"><b>申请已结束：</b>${statusBadge(req.status)} <span class="muted">${esc(req.status_reason || "")}</span> 终态操作不会再次生效。</div>`;
}

async function handleApproval(decision) {
  const req = state.detail;
  const actor = currentActor();
  if (!req || !actor) return;
  const comment = ($("#approvalComment")?.value || "").trim();
  if (decision === "reject" && !comment) {
    toast("驳回必须填写审批意见", "err");
    return;
  }
  const labels = { approve: "同意", reject: "驳回" };
  if (!window.confirm(`确认以 ${actor.name} 身份${labels[decision]}申请 ${req.id}？该动作写入后不可撤销。`)) return;
  try {
    await api(`/api/requisitions/${encodeURIComponent(req.id)}/approve`, {
      method: "POST",
      body: { approver_id: actor.id, decision, comment },
    });
    toast(`审批已提交：${labels[decision]}`, "ok");
    await loadRequisitions();
    await loadDetail();
  } catch (err) {
    toast(err.message, "err");
    await loadDetail();
  }
}

async function handleWithdraw() {
  const req = state.detail;
  const actor = currentActor();
  if (!req || !actor) return;
  if (!window.confirm(`确认撤回申请 ${req.id}？已预留的 ¥${yuan(req.catalog_snapshot.total_cents)} 将立即释放。`)) return;
  try {
    await api(`/api/requisitions/${encodeURIComponent(req.id)}/withdraw`, {
      method: "POST",
      body: { applicant_id: actor.id },
    });
    toast("申请已撤回，预留额度已释放", "ok");
    await loadRequisitions();
    await loadDetail();
  } catch (err) {
    toast(err.message, "err");
    await loadDetail();
  }
}

// ---------- 预算 / 审批人管理 ----------

function setupAdmin() {
  $("#publishBudgetBtn").addEventListener("click", handlePublishBudget);
  $("#refreshEventsBtn").addEventListener("click", async () => {
    await loadEvents();
    toast("事件已刷新");
  });
  $("#budgetAdmin").addEventListener("click", (e) => {
    const btn = e.target.closest("[data-adjust]");
    if (btn) handleAdjustBudget(btn.dataset.adjust);
  });
  $("#approverAdmin").addEventListener("click", (e) => {
    const btn = e.target.closest("[data-assign]");
    if (btn) handleAssignApprover(btn.dataset.assign);
  });
}

function renderAdminStatic() {
  if (!state.bootstrap) return;
  renderBudgetAdmin(state.bootstrap);
  renderApproverAdmin(state.bootstrap);
  renderPublishSelect(state.bootstrap);
}

async function loadAdmin() {
  try {
    const bs = await api("/api/bootstrap");
    state.bootstrap = bs;
    renderBudgetAdmin(bs);
    renderApproverAdmin(bs);
    renderPublishSelect(bs);
  } catch (err) {
    toast(`加载管理数据失败：${err.message}`, "err");
  }
}

function renderPublishSelect(bs) {
  const families = new Map();
  bs.budgets.forEach((b) => {
    if (!families.has(b.budget_id)) families.set(b.budget_id, b.name);
  });
  $("#pubBudget").innerHTML = Array.from(families.entries())
    .map(([id, name]) => `<option value="${esc(id)}">${esc(name)}（${esc(id)}）</option>`)
    .join("");
}

function renderBudgetAdmin(bs) {
  $("#budgetAdmin").innerHTML = bs.budgets.map((b) => `
    <div class="budget-row">
      <div>
        <div class="b-name">${esc(b.name)} <span class="badge ${b.active ? "active" : "invalidated"}">${b.active ? "当前版本" : "历史版本"}</span></div>
        <div class="b-sub">${esc(b.id)} · v${b.version} · ${esc(b.period)}${b.note ? ` · ${esc(b.note)}` : ""}</div>
      </div>
      <div>
        <div class="b-sub">调整总额（元）</div>
        <input class="budget-total-yuan" type="number" min="0.01" step="0.01" value="${(b.total_cents / 100).toFixed(2)}">
      </div>
      <div><div class="b-sub">已占用（审批中+通过）</div><b>¥${yuan(b.occupied_cents)}</b></div>
      <div><div class="b-sub">可用</div><b style="color:${b.available_cents < 0 ? "var(--danger)" : "var(--ok)"}">¥${yuan(b.available_cents)}</b></div>
      <button class="btn btn-ghost btn-sm" data-adjust="${esc(b.id)}">调整总额</button>
    </div>`).join("");
}

function renderApproverAdmin(bs) {
  const approvers = bs.roster.people.filter((p) => p.kind === "approver");
  const roles = bs.roster.roles.slice().sort((a, b) => a.order - b.order);
  $("#approverAdmin").innerHTML = roles.map((r) => {
    const current = bs.roster.assignments[r.role] || "";
    const options = approvers.map((p) =>
      `<option value="${esc(p.id)}" ${p.id === current ? "selected" : ""}>${esc(p.name)}（${esc(p.department)}）</option>`).join("");
    return `<div class="approver-row">
      <div><b>${esc(r.label)}</b><div class="b-sub">role: ${esc(r.role)}</div></div>
      <select class="role-approver" data-role-select="${esc(r.role)}">${options}</select>
      <button class="btn btn-primary btn-sm" data-assign="${esc(r.role)}">保存变更</button>
    </div>`;
  }).join("");
}

function yuanInputToCents(input) {
  const value = Number(input.value);
  if (!Number.isFinite(value) || value <= 0) return null;
  return Math.round(value * 100);
}

async function handleAdjustBudget(versionID) {
  const row = $(`[data-adjust="${CSS.escape(versionID)}"]`)?.closest(".budget-row");
  const input = row?.querySelector(".budget-total-yuan");
  const totalCents = yuanInputToCents(input);
  if (!totalCents) { toast("请输入大于 0 的总额（元）", "err"); return; }
  if (!window.confirm(`确认把预算版本 ${versionID} 总额调整为 ¥${(totalCents / 100).toFixed(2)}？\n该预算家族下未完成路径将失效并重算。`)) return;
  try {
    const result = await api(`/api/admin/budget-versions/${encodeURIComponent(versionID)}`, {
      method: "PATCH", body: { total_cents: totalCents, note: "管理台调整总额" },
    });
    toast(`预算已调整：影响 ${result.affected.length} 单，重算 ${result.recomputed.length} 单${result.blocked.length ? `，阻断 ${result.blocked.length} 单` : ""}`, "ok");
    await afterAdminChange();
  } catch (err) { toast(err.message, "err"); }
}

async function handlePublishBudget() {
  const budgetId = $("#pubBudget").value;
  const totalCents = yuanInputToCents($("#pubTotal"));
  const note = $("#pubNote").value.trim();
  if (!totalCents) { toast("请填写新版本总额（元）", "err"); return; }
  if (!window.confirm(`确认为预算家族 ${budgetId} 发布总额 ¥${(totalCents / 100).toFixed(2)} 的新版本？旧版本将停用并触发路径重算。`)) return;
  try {
    const result = await api("/api/admin/budget-versions", {
      method: "POST", body: { budget_id: budgetId, total_cents: totalCents, note },
    });
    toast(`新版本 ${result.budget_version_id} 已发布：影响 ${result.affected.length} 单，重算 ${result.recomputed.length} 单`, "ok");
    $("#pubTotal").value = ""; $("#pubNote").value = "";
    await afterAdminChange();
  } catch (err) { toast(err.message, "err"); }
}

async function handleAssignApprover(role) {
  const select = $(`[data-role-select="${CSS.escape(role)}"]`);
  const approverId = select?.value;
  if (!approverId) { toast("请选择审批人", "err"); return; }
  const name = personName(approverId);
  if (!window.confirm(`确认把角色 ${role} 的审批人变更为 ${name}？含该角色的未完成路径将按新名册重算，历史意见保留。`)) return;
  try {
    const result = await api(`/api/admin/roles/${encodeURIComponent(role)}/approver`, {
      method: "PUT", body: { approver_id: approverId },
    });
    toast(`审批人已变更为 ${result.approver_name}：重算 ${result.recomputed.length} 条路径`, "ok");
    await afterAdminChange();
  } catch (err) { toast(err.message, "err"); }
}

async function afterAdminChange() {
  await loadAdmin();
  await loadEvents();
  await loadBootstrap();
  if (state.tab === "board") {
    await loadRequisitions();
    if (state.selectedReqId) await loadDetail();
  }
}

async function loadEvents({ silent = false } = {}) {
  try {
    const data = await api("/api/events?limit=80");
    state.events = data.events || [];
    const wrap = $("#eventList");
    if (!wrap) return;
    wrap.innerHTML = state.events.map((ev) => `
      <div class="event-item">
        <span class="event-time">${timeText(ev.at)}</span>
        <span class="event-type">${esc(ev.type)}</span>
        <span>${esc(ev.message)}${ev.requisition_id ? ` <b>${esc(ev.requisition_id)}</b>` : ""}</span>
      </div>`).join("") || '<p class="muted">暂无事件</p>';
  } catch (err) {
    if (!silent) toast(`加载事件失败：${err.message}`, "err");
  }
}
