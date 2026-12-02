/* 申请审批、批准例外、复审任务、审计日志渲染，以及情景模拟事件。 */
"use strict";

function appCardHtml(a) {
  const decided = a.status !== "submitted";
  return `
  <div class="card ${a.status === "rejected" ? "rejected" : ""}">
    <div class="card-head">
      <div>
        <p class="card-title">${esc(a.title)}</p>
        <div class="card-sub">${esc(a.id)} · 草稿 ${esc(a.draftId)} · ${esc(a.applicant)}（${esc(a.department)}）· ${esc(topicLabel(a.topic))}</div>
      </div>
      ${badge(APP_STATUS, a.status)}
    </div>
    ${a.referenceStale ? `<div class="banner banner-stale" style="margin-top:10px"><strong>提交后政策/权限发生变化（引用快照保留）</strong>
      ${(a.staleReasons || []).map((r) => `<div>· ${esc(r)}</div>`).join("")}</div>` : ""}
    <div class="ref-box" style="margin-top:10px"><h4>政策引用（制度版本与生效期）</h4>${refGrid(a.policyReference)}</div>
    ${a.status === "submitted" ? `
    <div class="decision-row">
      <input class="app-approver" placeholder="审批人姓名" maxlength="40" aria-label="审批人">
      <input class="app-comment comment" placeholder="审批意见（可选）" maxlength="200" aria-label="审批意见">
      <button class="btn btn-ok btn-sm" data-action="decide-app" data-id="${esc(a.id)}" data-decision="approve">通过并生成例外</button>
      <button class="btn btn-danger btn-sm" data-action="decide-app" data-id="${esc(a.id)}" data-decision="reject">驳回</button>
    </div>` : `
    <div class="card-meta" style="margin-top:10px">
      <span>审批人：<b>${esc(a.approver || "—")}</b></span>
      <span>裁决时间：${fmtTime(a.decisionAt)}</span>
      ${a.exceptionId ? `<span>生成例外：<b>${esc(a.exceptionId)}</b></span>` : ""}
      ${a.decisionComment ? `<span>意见：${esc(a.decisionComment)}</span>` : ""}
    </div>
    <details class="mt8"><summary class="hint" style="cursor:pointer">申请记录</summary>${historyHtml(a.history)}</details>`}
  </div>`;
}

function renderApplications() {
  const wrap = $("#applicationList");
  if (!state.applications.length) {
    wrap.innerHTML = '<div class="empty">还没有例外申请。先在「例外草稿」中创建并提交草稿。</div>';
    return;
  }
  wrap.innerHTML = state.applications.slice().reverse().map(appCardHtml).join("");
}

function exceptionCardHtml(e) {
  const cardCls = e.status === "re_review" ? " re-review" : e.status === "revoked" ? " revoked" : "";
  const simButtons = e.status === "active" ? `
    <div class="card-actions">
      <span class="hint" style="margin:0">模拟条件变化触发复审：</span>
      <button class="btn btn-ghost btn-sm" data-action="sim-event" data-exception="${esc(e.id)}" data-type="risk_threshold">风险指标越限</button>
      <button class="btn btn-ghost btn-sm" data-action="sim-event" data-exception="${esc(e.id)}" data-type="scope_expanded">例外范围扩大</button>
      <button class="btn btn-ghost btn-sm" data-action="sim-event" data-exception="${esc(e.id)}" data-type="scheduled_review">定期复审到期</button>
    </div>` : "";
  const reviewHint = e.status === "re_review" ? `
    <div class="banner banner-danger"><strong>条件变化已触发复审，例外中止有效</strong>
      复审裁决通过前，该例外不再继续有效；请前往「复审任务」处理。
      <div class="card-actions" style="margin-bottom:0"><button class="btn btn-warn btn-sm" data-action="switch-tab" data-tab="reviews">前往复审</button></div>
    </div>` : "";
  return `
  <div class="card${cardCls}">
    <div class="card-head">
      <div>
        <p class="card-title">${esc(e.title)}</p>
        <div class="card-sub">${esc(e.id)} · 申请 ${esc(e.applicationId)} · ${esc(e.applicant)}（${esc(e.department)}）· ${esc(topicLabel(e.topic))}</div>
      </div>
      ${badge(EX_STATUS, e.status)}
    </div>
    <div class="card-meta">
      <span>审批有效期：<b>${esc(e.validFrom)} ~ ${esc(e.validUntil)}</b>（${e.validityDays} 天）</span>
      <span>创建：${fmtTime(e.createdAt)}</span>
      ${e.lastReviewAt ? `<span>最近复审：${fmtTime(e.lastReviewAt)}</span>` : ""}
    </div>
    ${reviewHint}
    <div class="ref-box" style="margin-top:10px"><h4>政策引用与生效期${e.lastReviewAt ? "（复审通过后已按当前制度刷新）" : ""}</h4>${refGrid(e.policyReference)}</div>
    ${simButtons}
    <details class="mt8"><summary class="hint" style="cursor:pointer">例外生命周期</summary>${historyHtml(e.history)}</details>
  </div>`;
}

function renderExceptions() {
  const wrap = $("#exceptionList");
  if (!state.exceptions.length) {
    wrap.innerHTML = '<div class="empty">尚无已批准例外。申请审批通过后会在此生成带审批有效期的例外。</div>';
    return;
  }
  wrap.innerHTML = state.exceptions.slice().reverse().map(exceptionCardHtml).join("");
}

function reviewCardHtml(r) {
  const open = r.status === "open";
  return `
  <div class="card ${open ? "re-review" : ""}">
    <div class="card-head">
      <div>
        <p class="card-title">${esc(r.conditionName)} <code>${esc(r.conditionId)}</code></p>
        <div class="card-sub">${esc(r.id)} · 例外 ${esc(r.exceptionId)} · 触发 ${esc(r.trigger)} · ${fmtTime(r.createdAt)}</div>
      </div>
      ${badge(REVIEW_STATUS, r.status)}
    </div>
    <p class="card-sub" style="margin-top:8px">${esc(r.reason)}</p>
    ${r.reviewRef ? `<div class="ref-box suggested" style="margin-top:8px"><h4>复审依据的当前引用</h4>${refGrid(r.reviewRef)}</div>` : ""}
    ${open ? `
    <div class="decision-row">
      <input class="review-approver" placeholder="复审审批人姓名" maxlength="40" aria-label="复审审批人">
      <input class="review-comment comment" placeholder="复审意见（可选）" maxlength="200" aria-label="复审意见">
      <button class="btn btn-ok btn-sm" data-action="resolve-review" data-id="${esc(r.id)}" data-decision="approve">复审通过（重置有效期）</button>
      <button class="btn btn-danger btn-sm" data-action="resolve-review" data-id="${esc(r.id)}" data-decision="reject">复审驳回（撤销例外）</button>
    </div>` : `
    <div class="card-meta" style="margin-top:8px">
      <span>裁决人：<b>${esc(r.approver || "—")}</b></span>
      <span>裁决时间：${fmtTime(r.resolvedAt)}</span>
      ${r.newValidUntil ? `<span>新有效期至：<b>${esc(r.newValidUntil)}</b></span>` : ""}
      ${r.comment ? `<span>意见：${esc(r.comment)}</span>` : ""}
    </div>`}
  </div>`;
}

function renderReviews() {
  const wrap = $("#reviewList");
  if (!state.reviews.length) {
    wrap.innerHTML = '<div class="empty">暂无复审任务。政策/权限变化或风险条件触发后会在此出现。</div>';
    return;
  }
  wrap.innerHTML = state.reviews.slice().reverse().map(reviewCardHtml).join("");
}

function renderEvents() {
  const wrap = $("#eventList");
  if (!state.events.length) {
    wrap.innerHTML = '<div class="empty">暂无审计事件。</div>';
    return;
  }
  wrap.innerHTML = state.events.map((ev) => `
    <div class="tl-item">
      <div class="tl-time">${fmtTime(ev.at)} · <code>${esc(ev.kind)}</code></div>
      <div class="tl-msg">${esc(ev.message)}</div>
    </div>`).join("");
}

function showControlResult(result, isError = false) {
  const box = $("#controlResult");
  if (!box) return;
  if (isError) { box.innerHTML = `<div class="err-line">${esc(result)}</div>`; return; }
  box.innerHTML = `<div class="ok-line"><strong>${esc(result.message)}</strong>
    <div class="card-meta" style="margin:6px 0 0">
      <span>失效/重算草稿：<b>${(result.invalidatedDrafts || []).join("、") || "无"}</b></span>
      <span>开立复审：<b>${(result.reviewsOpened || []).join("、") || "无"}</b></span>
    </div></div>`;
}

async function runControl(payload) {
  try {
    const result = await api("/api/control/events", { method: "POST", body: JSON.stringify(payload) });
    showControlResult(result);
    toast(result.message);
    await refreshAll();
    if (state.selectedDraftId) renderDraftDetail();
  } catch (err) {
    showControlResult(err.message, true);
    toast(err.message, true);
  }
}

document.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-action]");
  if (!btn) return;
  const action = btn.dataset.action;
  if (action === "decide-app") {
    const card = btn.closest(".card");
    const approver = card.querySelector(".app-approver").value.trim();
    const comment = card.querySelector(".app-comment").value.trim();
    if (!approver) { toast("请填写审批人姓名", true); return; }
    btn.disabled = true;
    api(`/api/applications/${encodeURIComponent(btn.dataset.id)}/decide`, {
      method: "POST", body: JSON.stringify({ approver, decision: btn.dataset.decision, comment }),
    }).then(async () => {
      toast(btn.dataset.decision === "approve" ? "审批通过，已生成带有效期的例外" : "申请已驳回");
      await refreshAll();
    }).catch((err) => { toast(err.message, true); btn.disabled = false; });
  } else if (action === "resolve-review") {
    const card = btn.closest(".card");
    const approver = card.querySelector(".review-approver").value.trim();
    const comment = card.querySelector(".review-comment").value.trim();
    if (!approver) { toast("请填写复审审批人姓名", true); return; }
    btn.disabled = true;
    api(`/api/reviews/${encodeURIComponent(btn.dataset.id)}/resolve`, {
      method: "POST", body: JSON.stringify({ approver, decision: btn.dataset.decision, comment }),
    }).then(async (data) => {
      toast(btn.dataset.decision === "approve"
        ? `复审通过，例外 ${data.exception.id} 有效期重置至 ${data.exception.validUntil}`
        : `复审驳回，例外 ${data.exception.id} 已撤销`);
      await refreshAll();
    }).catch((err) => { toast(err.message, true); btn.disabled = false; });
  } else if (action === "sim-event") {
    runControl({ type: btn.dataset.type, exceptionId: btn.dataset.exception });
  }
});

$("#btnPolicyChange")?.addEventListener("click", () => runControl({ type: "policy_version_changed" }));
$("#btnAuthorityChange")?.addEventListener("click", () => runControl({ type: "approval_authority_changed" }));
$("#btnReset")?.addEventListener("click", async () => {
  if (!window.confirm("重置将清空全部草稿、申请、例外与复审，并恢复 data/ JSON 的初始状态。确定继续？")) return;
  try {
    await api("/api/control/reset", { method: "POST" });
    state.selectedDraftId = null;
    $("#controlResult").innerHTML = "";
    toast("演示数据已重置");
    await refreshAll();
    renderDraftDetail();
  } catch (err) { toast(err.message, true); }
});
