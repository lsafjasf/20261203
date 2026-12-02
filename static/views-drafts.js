/* 草稿列表、详情（原引用/当前引用/建议引用/替代方案）与草稿操作。 */
"use strict";

const FEASIBILITY_TEXT = { high: "高", medium: "中", low: "低" };

function draftCardHtml(d) {
  const stale = d.status === "stale";
  const lastReason = (d.staleReasons || []).slice(-1)[0] || "政策版本或审批权限已变化";
  return `
  <div class="card clickable${stale ? " stale" : ""}" data-action="open-draft" data-id="${esc(d.id)}" role="button" tabindex="0">
    <div class="card-head">
      <div>
        <p class="card-title">${esc(d.title)}</p>
        <div class="card-sub">${esc(d.id)} · ${esc(d.applicant)}（${esc(d.department)}）· ${esc(topicLabel(d.topic))}</div>
      </div>
      ${badge(DRAFT_STATUS, d.status)}
    </div>
    <div class="card-meta">
      <span>引用：<b>${esc(d.ref.policyCode)} ${esc(d.ref.policyVersion)}</b>（生效期 ${esc(d.ref.effectiveFrom)} ~ ${esc(d.ref.effectiveTo)}）</span>
      <span>审批有效期：<b>${d.validityDays} 天</b></span>
      <span>更新：${fmtTime(d.updatedAt)}</span>
    </div>
    ${stale ? `<div class="banner banner-stale" style="margin:8px 0 0;padding:8px 12px"><strong>草稿已失效</strong>${esc(lastReason)}</div>` : ""}
  </div>`;
}

function renderDraftList() {
  const wrap = $("#draftList");
  const list = state.drafts.filter((d) => !state.draftFilter || d.status === state.draftFilter);
  $("#draftCount").textContent = `共 ${state.drafts.length} 份`;
  if (!list.length) {
    wrap.innerHTML = '<div class="empty">暂无符合筛选的草稿，在左侧创建第一条例外草稿</div>';
    return;
  }
  wrap.innerHTML = list.map(draftCardHtml).join("");
}

function altCardHtml(a) {
  const feasCls = a.feasibility === "high" ? "badge-green" : a.feasibility === "medium" ? "badge-amber" : "badge-red";
  const risk = a.impact?.riskLevel || "";
  return `
  <div class="alt-card ${a.recommended ? "recommended" : ""}">
    <div class="alt-title">${a.recommended ? "★ " : ""}${esc(a.title)}
      <span class="badge ${feasCls}">可行性：${esc(FEASIBILITY_TEXT[a.feasibility] || a.feasibility)}</span>
    </div>
    <p class="alt-summary">${esc(a.summary)}</p>
    <div class="impact">
      <div>合规影响：${esc(a.impact?.compliance || "—")}</div>
      <div>风险等级：<span class="risk-${esc(risk)}">${esc(risk || "—")}</span></div>
      <div>成本：${esc(a.impact?.cost || "—")}　周期：${esc(a.impact?.schedule || "—")}</div>
    </div>
  </div>`;
}

function historyHtml(list) {
  if (!list || !list.length) return "";
  const items = [...list].reverse().map((h) => `
    <div class="tl-item">
      <div class="tl-time">${fmtTime(h.at)} · ${esc(h.type)}</div>
      <div class="tl-msg">${esc(h.message)}${h.actor ? ` <span class="hint">（${esc(h.actor)}）</span>` : ""}</div>
    </div>`).join("");
  return `<div class="timeline">${items}</div>`;
}

function renderDraftDetail() {
  const panel = $("#draftDetailPanel");
  const d = state.drafts.find((x) => x.id === state.selectedDraftId);
  if (!d) { panel.hidden = true; panel.innerHTML = ""; return; }
  panel.hidden = false;
  const stale = d.status === "stale";
  const actions = [];
  if (stale) {
    actions.push(`<button class="btn btn-warn" data-action="rebase-draft" data-id="${esc(d.id)}">重新引用最新版本（保留原引用）</button>`);
  }
  if (d.status === "draft" || d.status === "rebased") {
    actions.push(`<button class="btn btn-primary" data-action="submit-draft" data-id="${esc(d.id)}">提交为例外申请</button>`);
  }
  if (d.status === "submitted") {
    actions.push(`<button class="btn btn-ghost" data-action="switch-tab" data-tab="applications">前往申请审批查看</button>`);
  }
  panel.innerHTML = `
    <div class="flex-between">
      <h2 style="margin:0">草稿详情 ${esc(d.id)} ${badge(DRAFT_STATUS, d.status)}</h2>
      <button class="btn btn-ghost btn-sm" data-action="close-draft">关闭详情</button>
    </div>
    ${stale ? `<div class="banner banner-stale"><strong>草稿已失效：政策版本或审批权限发生变化</strong>
      <ul style="margin:6px 0 0;padding-left:18px">${(d.staleReasons || []).map((r) => `<li>${esc(r)}</li>`).join("")}</ul>
      <div style="margin-top:8px">系统已按最新引用重算替代方案；下方“原引用”快照完整保留，未被覆盖。</div></div>` : ""}
    ${d.status === "rebased" ? `<div class="banner banner-info">已重新引用最新制度版本（${fmtTime(d.rebasedAt)}）；原始引用仍保留在下方。</div>` : ""}
    <h3 class="detail-section-title">原引用（继承快照 · 永久保留）</h3>
    <div class="ref-box original"><h4>🔒 原始制度版本与审批有效期引用</h4>${refGrid(d.originalRef)}</div>
    <h3 class="detail-section-title">当前工作引用</h3>
    <div class="ref-box current"><h4>📌 提交申请时将使用的引用</h4>${refGrid(d.ref)}</div>
    ${d.suggestedRef ? `<h3 class="detail-section-title">系统建议的新引用</h3>
      <div class="ref-box suggested"><h4>⚠ 变化后的最新制度 / 权限</h4>${refGrid(d.suggestedRef)}</div>` : ""}
    <div class="card-meta" style="margin-top:10px">
      <span>继承审批有效期：<b>${d.validityDays} 天</b></span>
      <span>若今日批准，预计有效期至：<b>${esc(d.plannedValidUntil)}</b></span>
      ${d.recomputedAt ? `<span>替代方案最近重算：${fmtTime(d.recomputedAt)}</span>` : ""}
    </div>
    <h3 class="detail-section-title">替代方案与影响说明（本地 mock）</h3>
    <p class="hint">${esc(d.impactNote || "")}　来源：<code>${esc(d.mockSource)}</code></p>
    <div class="alt-grid">${(d.alternatives || []).map(altCardHtml).join("")}</div>
    <div class="card-actions">${actions.join("")}</div>
    <h3 class="detail-section-title">生命周期记录</h3>
    ${historyHtml(d.history)}`;
}

function openDraft(id) {
  state.selectedDraftId = id;
  renderDraftDetail();
  $("#draftDetailPanel").scrollIntoView({ behavior: "smooth", block: "start" });
}

async function doRebaseDraft(id, btn) {
  btn.disabled = true;
  try {
    const d = await api(`/api/drafts/${encodeURIComponent(id)}/rebase`, {
      method: "POST", body: JSON.stringify({ actor: "申请人" }),
    });
    toast(`草稿 ${id} 已重新引用 ${d.ref.policyVersion}，原引用保留`);
    await refreshAll();
    openDraft(id);
  } catch (err) {
    toast(err.message, true);
    btn.disabled = false;
  }
}

async function doSubmitDraft(id, btn) {
  btn.disabled = true;
  try {
    const app = await api(`/api/drafts/${encodeURIComponent(id)}/submit`, {
      method: "POST", body: JSON.stringify({}),
    });
    toast(`申请 ${app.id} 已提交，引用 ${app.policyReference.policyVersion} / ${app.policyReference.effectiveFrom}~${app.policyReference.effectiveTo}`);
    state.selectedDraftId = id;
    await refreshAll();
    renderDraftDetail();
  } catch (err) {
    toast(err.message, true);
    btn.disabled = false;
  }
}

document.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-action]");
  if (!btn) return;
  const action = btn.dataset.action;
  if (action === "open-draft") openDraft(btn.dataset.id);
  else if (action === "close-draft") { state.selectedDraftId = null; renderDraftDetail(); }
  else if (action === "rebase-draft") doRebaseDraft(btn.dataset.id, btn);
  else if (action === "submit-draft") doSubmitDraft(btn.dataset.id, btn);
});

$("#draftFilters")?.addEventListener("click", (e) => {
  const chip = e.target.closest(".chip");
  if (!chip) return;
  state.draftFilter = chip.dataset.draftFilter || "";
  $$("#draftFilters .chip").forEach((c) => c.classList.toggle("active", c === chip));
  renderDraftList();
});

$("#draftForm")?.addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.target;
  const payload = {
    title: form.title.value.trim(),
    applicant: form.applicant.value.trim(),
    department: form.department.value.trim(),
    topic: form.topic.value,
    reason: form.reason.value.trim(),
    scope: form.scope.value.trim(),
  };
  const btn = form.querySelector('button[type="submit"]');
  btn.disabled = true;
  try {
    const d = await api("/api/drafts", { method: "POST", body: JSON.stringify(payload) });
    toast(`草稿 ${d.id} 已创建，继承 ${d.originalRef.policyVersion} 与 ${d.validityDays} 天审批有效期`);
    form.reset();
    renderTopics();
    state.draftFilter = "";
    $$("#draftFilters .chip").forEach((c) => c.classList.toggle("active", c.dataset.draftFilter === ""));
    await refreshAll();
    openDraft(d.id);
  } catch (err) {
    toast(err.message, true);
  } finally {
    btn.disabled = false;
  }
});
