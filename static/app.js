/* 例外申请与复审工作台 —— 纯原生 HTML/JavaScript，无任何第三方框架或 CDN。 */
"use strict";

const state = {
  boot: null,
  policyView: null,
  drafts: [],
  applications: [],
  exceptions: [],
  reviews: [],
  events: [],
  draftFilter: "",
  selectedDraftId: null,
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

const ESC_MAP = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ESC_MAP[ch]);
}

function fmtTime(value) {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return esc(value);
  return d.toLocaleString("zh-CN", { hour12: false });
}

function addDays(dateStr, days) {
  const d = new Date(dateStr + "T00:00:00");
  d.setDate(d.getDate() + days);
  return d.toISOString().slice(0, 10);
}

function topicLabel(id) {
  const t = (state.boot?.topics || []).find((x) => x.id === id);
  return t ? t.label : id;
}

const DRAFT_STATUS = {
  draft: { text: "草稿", cls: "badge-blue" },
  stale: { text: "已失效", cls: "badge-amber" },
  rebased: { text: "已重新引用", cls: "badge-green" },
  submitted: { text: "已提交", cls: "badge-gray" },
};
const APP_STATUS = {
  submitted: { text: "待审批", cls: "badge-amber" },
  approved: { text: "已批准", cls: "badge-green" },
  rejected: { text: "已驳回", cls: "badge-red" },
};
const EX_STATUS = {
  active: { text: "有效", cls: "badge-green" },
  re_review: { text: "复审中·中止有效", cls: "badge-red" },
  revoked: { text: "已撤销", cls: "badge-gray" },
  expired: { text: "已过期", cls: "badge-gray" },
};
const REVIEW_STATUS = {
  open: { text: "待复审", cls: "badge-amber" },
  approved: { text: "复审通过", cls: "badge-green" },
  rejected: { text: "复审驳回", cls: "badge-red" },
};
const POLICY_STATUS = {
  active: { text: "现行", cls: "badge-green" },
  scheduled: { text: "待生效", cls: "badge-amber" },
  superseded: { text: "已被替代", cls: "badge-gray" },
};

function badge(map, key) {
  const item = map[key] || { text: key, cls: "badge-muted" };
  return `<span class="badge ${item.cls}">${esc(item.text)}</span>`;
}

let toastTimer = null;
function toast(message, isError = false) {
  const el = $("#toast");
  el.textContent = message;
  el.className = "toast" + (isError ? " error" : "");
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, 3600);
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  let data = null;
  try { data = await res.json(); } catch { /* 非 JSON 响应 */ }
  if (!res.ok) {
    throw new Error(data && data.error ? data.error : `请求失败（HTTP ${res.status}）`);
  }
  return data;
}

function switchTab(name) {
  $$(".tab").forEach((t) => t.classList.toggle("active", t.dataset.tab === name));
  $$(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${name}`));
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function refGrid(ref) {
  if (!ref) return '<div class="empty">无引用快照</div>';
  const levels = Array.isArray(ref.authorityLevels) ? ref.authorityLevels.join(" → ") : "";
  return `
    <div class="ref-grid">
      <div><span>制度：</span><b>${esc(ref.policyCode)} ${esc(ref.policyVersion)}</b>（${esc(ref.policyTitle)}）</div>
      <div><span>生效期：</span><b>${esc(ref.effectiveFrom)} ~ ${esc(ref.effectiveTo)}</b></div>
      <div><span>审批有效期：</span><b>${esc(ref.exceptionValidityDays)} 天</b></div>
      <div><span>引用条款：</span>${esc(ref.clause || "—")}</div>
      <div><span>审批权限：</span><b>${esc(ref.authorityName)}</b>（${esc(ref.authorityCode)}）</div>
      <div><span>审批层级：</span>${esc(levels || ref.approverRole || "—")}</div>
      <div><span>权限有效期：</span>${esc(ref.authorityValidFrom)} ~ ${esc(ref.authorityValidTo)}</div>
      <div><span>快照时间：</span>${fmtTime(ref.snapshotAt)}</div>
    </div>`;
}

async function refreshAll() {
  const [policyData, drafts, apps, excs, reviews, events] = await Promise.all([
    api("/api/policies"),
    api("/api/drafts"),
    api("/api/applications"),
    api("/api/exceptions"),
    api("/api/reviews"),
    api("/api/events"),
  ]);
  state.policyView = policyData;
  state.drafts = drafts.drafts || [];
  state.applications = apps.applications || [];
  state.exceptions = excs.exceptions || [];
  state.reviews = reviews.reviews || [];
  state.events = events.events || [];
  renderPolicyCards();
  renderConditions();
  renderInheritPreview();
  renderDraftList();
  renderDraftDetail();
  renderApplications();
  renderExceptions();
  renderReviews();
  renderEvents();
}

function renderTopics() {
  const select = $("#topicSelect");
  select.innerHTML = (state.boot?.topics || [])
    .map((t) => `<option value="${esc(t.id)}">${esc(t.label)}</option>`)
    .join("");
}

function currentPolicyView() {
  const reg = state.policyView?.registry || state.boot?.registry;
  return (state.policyView?.policies || state.boot?.policies || [])
    .find((p) => p.id === reg?.policyId && p.version === reg?.policyVersion) || null;
}

function currentAuthority() {
  const reg = state.policyView?.registry || state.boot?.registry;
  return (state.boot?.approvalAuthorities || [])
    .find((a) => a.id === reg?.approvalAuthorityId) || null;
}

function renderInheritPreview() {
  const pv = currentPolicyView();
  const auth = currentAuthority();
  const box = $("#inheritPreview");
  if (!pv) { box.textContent = "继承引用加载中…"; return; }
  const planned = addDays(new Date().toISOString().slice(0, 10), pv.exceptionValidityDays || 0);
  box.innerHTML = `创建后自动继承：制度 <b>${esc(pv.code)} ${esc(pv.version)}</b>，
    生效期 <b>${esc(pv.effectiveFrom)} ~ ${esc(pv.effectiveTo)}</b>；
    审批有效期 <b>${esc(pv.exceptionValidityDays)} 天</b>（今日批准预计至 ${planned}）；
    审批权限 <b>${esc(auth ? auth.name : pv.approvalAuthorityId)}</b>。
    <br><span class="hint" style="margin:0">草稿引用为不可变快照；政策版本或审批权限变化时草稿失效，原引用保留。</span>`;
}

function renderPolicyCards() {
  const wrap = $("#policyCards");
  const views = state.policyView?.policies || state.boot?.policies || [];
  const reg = state.policyView?.registry || state.boot?.registry;
  wrap.innerHTML = views.map((p) => {
    const statusKey = p.effectiveStatus || p.status;
    const isCurrent = reg && p.id === reg.policyId && p.version === reg.policyVersion;
    const auth = p.authority || (state.boot?.approvalAuthorities || []).find((a) => a.id === p.approvalAuthorityId);
    const clauses = (p.clauseReferences || []).map((c) =>
      `<li><b>${esc(c.clause)}</b>：${esc(c.text)}</li>`).join("");
    return `
    <div class="card ${isCurrent ? "clickable" : ""}">
      <div class="card-head">
        <div>
          <p class="card-title">${esc(p.title)} <code>${esc(p.code)}</code></p>
          <div class="card-sub">版本 ${esc(p.version)}（修订 ${p.revision}）</div>
        </div>
        <div style="display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end">
          ${isCurrent ? '<span class="badge badge-blue">当前继承</span>' : ""}
          ${badge(POLICY_STATUS, statusKey)}
        </div>
      </div>
      <div class="card-meta">
        <span>生效期：<b>${esc(p.effectiveFrom)} ~ ${esc(p.effectiveTo)}</b></span>
        <span>审批有效期：<b>${esc(p.exceptionValidityDays)} 天</b></span>
        <span>配套权限：<b>${esc(auth ? auth.name : p.approvalAuthorityId)}</b></span>
      </div>
      ${p.changeNote ? `<p class="card-sub" style="margin-top:6px">${esc(p.changeNote)}</p>` : ""}
      <ul class="card-sub" style="margin:8px 0 0;padding-left:18px;display:grid;gap:4px">${clauses}</ul>
    </div>`;
  }).join("");
}

function renderConditions() {
  const list = state.boot?.reviewConditions || [];
  $("#conditionList").innerHTML = list.map((c) => `
    <div class="condition-item">
      <div class="ci-head">
        <span class="ci-name">${esc(c.name)} ${c.enabled ? "" : '<span class="badge badge-gray">未启用</span>'}</span>
        <span class="tag-trigger">${esc(c.trigger)}</span>
      </div>
      <p>${esc(c.description)}</p>
      <div class="card-meta" style="margin-top:6px">
        <span>编号：<b>${esc(c.id)}</b></span>
        <span>作用于：<b>${(c.appliesTo || []).map((x) => x === "draft" ? "草稿" : "已批准例外").join("、")}</b></span>
        ${c.threshold != null ? `<span>阈值：<b>${esc(c.metric)} ≥ ${esc(c.threshold)}</b></span>` : ""}
        ${c.intervalDays ? `<span>周期：<b>每 ${c.intervalDays} 天</b></span>` : ""}
      </div>
    </div>`).join("");
}
