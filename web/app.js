const $ = (id) => document.getElementById(id);

const SOURCE_LABELS = {
  web_feedback: "样本审核页",
  mobile_app: "移动客户端",
  api_gateway: "API 网关",
  support_ticket: "客服工单",
  internal_review: "内部审核",
};

const STATUS_LABELS = {
  pending: "待审核",
  approved: "已提升为正式样本",
  review_rejected: "审核驳回",
  withdrawn: "已撤回并失效",
};

const state = {
  sources: {},
  candidates: [],
  distribution: null,
  snapshot: null,
};

function sourceLabel(source) {
  return state.sources[source] || SOURCE_LABELS[source] || source;
}

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[char]));
}

function formatTime(value) {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleString("zh-CN", { hour12: false });
}

function shortId(id) {
  return id && id.length > 18 ? `${id.slice(0, 10)}…${id.slice(-6)}` : id || "-";
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  let data = null;
  try {
    data = await response.json();
  } catch (_) {
    data = null;
  }
  if (!response.ok) {
    const error = new Error(data?.message || data?.error || `HTTP ${response.status}`);
    error.status = response.status;
    error.data = data;
    throw error;
  }
  return data;
}

function showResult(element, value) {
  element.hidden = false;
  element.textContent = typeof value === "string" ? value : JSON.stringify(value, null, 2);
}

async function loadHealth() {
  const badge = $("health");
  try {
    const health = await api("/api/health");
    badge.className = "health ok";
    badge.textContent = `服务正常 · ${health.responder} · ${health.privacy_version}`;
  } catch (error) {
    badge.className = "health error";
    badge.textContent = `服务不可用：${error.message}`;
  }
}

async function loadSources() {
  const data = await api("/api/sources");
  state.sources = Object.fromEntries((data.items || []).map((item) => [item.name, item.label]));
  const filter = $("filter-source");
  const current = filter.value;
  filter.innerHTML = '<option value="all">全部来源</option>';
  for (const item of data.items || []) {
    const option = document.createElement("option");
    option.value = item.name;
    option.textContent = `${item.name} · ${item.label}`;
    filter.appendChild(option);
  }
  filter.value = current || "all";
}

async function loadDistribution() {
  const data = await api("/api/source-distribution");
  state.distribution = data;
  const tbody = $("distribution-table").querySelector("tbody");
  const sources = Object.values(data.sources || {}).sort((a, b) => b.Incoming - a.Incoming);
  if (sources.length === 0) {
    tbody.innerHTML = '<tr><td colspan="7">暂无来源记录</td></tr>';
    return;
  }
  tbody.innerHTML = sources
    .map((source) => `
      <tr>
        <td><strong>${escapeHtml(sourceLabel(source.Source))}</strong><br><span class="mono">${escapeHtml(source.Source)}</span></td>
        <td>${source.Incoming}</td>
        <td>${source.Accepted}</td>
        <td>${source.Duplicates}</td>
        <td>${source.InvalidSource}</td>
        <td class="mono">待 ${source.Pending} / 升 ${source.Approved}<br>驳 ${source.ReviewRejected} / 撤 ${source.Withdrawn}</td>
        <td class="mono">采 ${source.ByAction?.accepted || 0}<br>改 ${source.ByAction?.modified || 0}<br>拒 ${source.ByAction?.rejected || 0}</td>
      </tr>
    `)
    .join("");
}

async function loadSnapshot() {
  const snapshot = await api("/api/snapshot");
  state.snapshot = snapshot;
  const invalidated = snapshot.InvalidatedIDs || [];
  $("snapshot-info").innerHTML = `
    <div>快照 <code>${escapeHtml(snapshot.SnapshotID)}</code> · version ${snapshot.Version} · ${formatTime(snapshot.GeneratedAt)}</div>
    <div>当前有效样本 <strong>${(snapshot.Samples || []).length}</strong> · 同步失效 ID <strong>${invalidated.length}</strong></div>
    <div class="meta">${invalidated.map((id) => `<span class="chip">${escapeHtml(id)}</span>`).join("") || '<span class="chip">暂无撤回</span>'}</div>
  `;
}

async function loadWithdrawals() {
  const data = await api("/api/withdrawals");
  const tbody = $("withdrawals-table").querySelector("tbody");
  const records = data.items || [];
  if (records.length === 0) {
    tbody.innerHTML = '<tr><td colspan="6">暂无撤回记录</td></tr>';
    return;
  }
  tbody.innerHTML = records
    .map((record) => `
      <tr>
        <td class="mono">${escapeHtml(shortId(record.ID))}</td>
        <td class="mono">${escapeHtml(shortId(record.SampleID))}</td>
        <td>${escapeHtml(sourceLabel(record.Source))}<br><span class="mono">${escapeHtml(record.Source)}</span></td>
        <td>${escapeHtml(record.WithdrawnBy)}</td>
        <td>${escapeHtml(record.Reason)}</td>
        <td>${formatTime(record.WithdrawnAt)}</td>
      </tr>
    `)
    .join("");
}

async function refreshAll() {
  await Promise.allSettled([loadCandidates(), loadDistribution(), loadSnapshot(), loadWithdrawals(), loadHealth()]);
}

function readFeedbackForm() {
  return {
    source: $("source").value,
    action: $("action").value,
    event_id: $("event_id").value.trim(),
    source_ref: $("source_ref").value.trim(),
    subject_id: $("subject_id").value.trim(),
    prompt: $("prompt").value,
    answer: $("answer").value,
    revised_answer: $("revised_answer").value,
    comment: $("comment").value,
  };
}

function bindFeedbackForm() {
  const form = $("feedback-form");
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const output = $("ingest-result");
    showResult(output, "正在执行来源校验、隐私清理与去重…");
    try {
      const result = await api("/api/feedback", {
        method: "POST",
        body: JSON.stringify(readFeedbackForm()),
      });
      showResult(output, result);
      if (!result.duplicate) form.reset();
      await refreshAll();
    } catch (error) {
      showResult(output, `提交失败：${error.message}\n${JSON.stringify(error.data || {}, null, 2)}`);
    }
  });

  $("btn-reset-form").addEventListener("click", () => {
    form.reset();
    $("ingest-result").hidden = true;
  });

  $("btn-fill-demo").addEventListener("click", () => {
    $("source").value = "web_feedback";
    $("action").value = "accepted";
    $("event_id").value = `evt-page-demo-${Date.now()}`;
    $("source_ref").value = "review-page-demo";
    $("subject_id").value = "demo-user-42";
    $("prompt").value = "如何导出我的数据？";
    $("answer").value = "可以在设置-隐私中申请导出。联系邮箱 privacy@example.com，手机 13800138000。";
    $("revised_answer").value = "";
    $("comment").value = "页面演示：提交后应看到邮箱和手机号被脱敏。";
    $("ingest-result").hidden = true;
  });
}

document.addEventListener("DOMContentLoaded", () => {
  bindFeedbackForm();
  bindCandidateControls();
  bindSnapshotControls();
  refreshAll();
});

async function loadCandidates() {
  const params = new URLSearchParams();
  const status = $("filter-status").value;
  const source = $("filter-source").value;
  const query = $("filter-q").value.trim();
  if (status && status !== "all") params.set("status", status);
  if (source && source !== "all") params.set("source", source);
  if (query) params.set("q", query);
  const data = await api(`/api/candidates?${params.toString()}`);
  state.candidates = data.items || [];
  renderCandidateStats();
  renderCandidates();
}

function renderCandidateStats() {
  const counts = { pending: 0, approved: 0, review_rejected: 0, withdrawn: 0 };
  for (const candidate of state.candidates) {
    if (Object.prototype.hasOwnProperty.call(counts, candidate.status)) counts[candidate.status] += 1;
  }
  $("stats").innerHTML = `
    <span class="stat">当前列表 <strong>${state.candidates.length}</strong></span>
    <span class="stat">待审核 <strong>${counts.pending}</strong></span>
    <span class="stat">已提升 <strong>${counts.approved}</strong></span>
    <span class="stat">审核驳回 <strong>${counts.review_rejected}</strong></span>
    <span class="stat">已撤回 <strong>${counts.withdrawn}</strong></span>
  `;
}

function renderCandidates() {
  const list = $("candidate-list");
  if (state.candidates.length === 0) {
    list.innerHTML = '<div class="card" style="box-shadow:none">没有符合条件的候选样本。</div>';
    return;
  }
  list.innerHTML = state.candidates.map(candidateCardHTML).join("");
}

function candidateCardHTML(candidate) {
  const redactions = (candidate.redactions || [])
    .map((item) => `<span class="chip">脱敏 ${escapeHtml(item.kind)} ×${item.count}</span>`)
    .join("");
  const withdrawal = candidate.withdrawal
    ? `<div class="text-block"><span class="label">撤回记录</span><p>${escapeHtml(candidate.withdrawal.reason)}（${escapeHtml(candidate.withdrawal.withdrawn_by)}，${formatTime(candidate.withdrawal.withdrawn_at)}）</p></div>`
    : "";
  const review = candidate.reviewed_by
    ? `<span class="chip">审核人 ${escapeHtml(candidate.reviewed_by)} · ${formatTime(candidate.reviewed_at)}</span>`
    : "";
  return `
    <article class="sample-card" data-id="${escapeHtml(candidate.id)}">
      <div class="sample-head">
        <span class="badge ${candidate.action}">${escapeHtml(candidate.action === "accepted" ? "采纳" : candidate.action === "modified" ? "修改" : "拒绝")}</span>
        <span class="badge status-${candidate.status}">${escapeHtml(STATUS_LABELS[candidate.status] || candidate.status)}</span>
        <span class="sample-id">${escapeHtml(candidate.id)}</span>
      </div>
      <h3>${escapeHtml(candidate.prompt)}</h3>
      <div class="text-block">
        <span class="label">模型回答（已去标识化）</span>
        <p>${escapeHtml(candidate.answer || "（无）")}</p>
      </div>
      ${candidate.revised_answer ? `
      <div class="text-block">
        <span class="label">用户修改后答案</span>
        <p>${escapeHtml(candidate.revised_answer)}</p>
      </div>` : ""}
      ${candidate.comment ? `
      <div class="text-block">
        <span class="label">反馈备注</span>
        <p>${escapeHtml(candidate.comment)}</p>
      </div>` : ""}
      ${withdrawal}
      <div class="meta">
        <span class="chip">来源：${escapeHtml(sourceLabel(candidate.source))} · ${escapeHtml(candidate.source)}</span>
        ${candidate.source_ref ? `<span class="chip">引用：${escapeHtml(candidate.source_ref)}</span>` : ""}
        ${candidate.subject_pseudonym ? `<span class="chip">假名：${escapeHtml(candidate.subject_pseudonym)}</span>` : ""}
        <span class="chip">指纹：${escapeHtml(shortId(candidate.dedup_key))}</span>
        <span class="chip">入集：${formatTime(candidate.created_at)}</span>
        ${review}
        ${redactions}
      </div>
      <div class="review-actions">
        <input class="card-note" placeholder="审核备注（可选；撤回时也可作为原因）" maxlength="1000">
        <button type="button" class="primary" data-action="approve">通过并提升</button>
        <button type="button" data-action="reject">审核驳回</button>
        <button type="button" class="danger" data-action="withdraw">撤回并失效快照</button>
        <button type="button" class="ghost" data-action="mock">Mock 回归</button>
      </div>
      <pre class="inline-result" hidden></pre>
    </article>
  `;
}

function renderInlineResult(card, value) {
  let box = card.querySelector(".inline-result");
  if (!box) {
    box = document.createElement("pre");
    box.className = "inline-result";
    card.appendChild(box);
  }
  box.hidden = false;
  box.textContent = typeof value === "string" ? value : JSON.stringify(value, null, 2);
}

function bindCandidateControls() {
  $("btn-refresh-candidates").addEventListener("click", loadCandidates);
  $("filter-status").addEventListener("change", loadCandidates);
  $("filter-source").addEventListener("change", loadCandidates);
  let searchTimer = null;
  $("filter-q").addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(loadCandidates, 250);
  });

  $("candidate-list").addEventListener("click", async (event) => {
    const button = event.target.closest("button[data-action]");
    if (!button) return;
    const card = button.closest(".sample-card");
    const id = card.dataset.id;
    const action = button.dataset.action;
    const note = card.querySelector(".card-note")?.value.trim() || "";
    const reviewer = $("reviewer-name").value.trim() || "reviewer-01";
    button.disabled = true;
    try {
      if (action === "approve" || action === "reject") {
        await api(`/api/candidates/${encodeURIComponent(id)}/review`, {
          method: "POST",
          body: JSON.stringify({ decision: action, reviewer, note }),
        });
        await refreshAll();
        return;
      }
      if (action === "withdraw") {
        const reason = $("withdraw-reason").value.trim() || note || "用户请求撤回";
        await api(`/api/candidates/${encodeURIComponent(id)}/withdraw`, {
          method: "POST",
          body: JSON.stringify({ reason, withdrawn_by: reviewer }),
        });
        await refreshAll();
        return;
      }
      if (action === "mock") {
        const result = await api(`/api/candidates/${encodeURIComponent(id)}/mock-run`, { method: "POST" });
        renderInlineResult(card, formatRegressionResult(result));
        button.disabled = false;
      }
    } catch (error) {
      renderInlineResult(card, { error: error.message, data: error.data });
      button.disabled = false;
    }
  });
}

function formatRegressionResult(result) {
  return [
    `样本：${result.sample_id}`,
    `反馈类型：${result.action}`,
    `判定：${result.pass ? "PASS" : "NEEDS_REVIEW"}（score=${result.score}，${result.verdict}）`,
    `本地 Mock 应答：${result.response.answer}`,
    `Mock 规则：${(result.response.rules || []).join(", ")}`,
    `执行时间：${result.evaluated_at}`,
  ].join("\n");
}

function renderRegressionReport(data) {
  const report = $("regression-report");
  const results = data.results || [];
  if (results.length === 0) {
    report.innerHTML = '<div class="snapshot-info">当前快照没有可运行样本。</div>';
    return;
  }
  report.innerHTML = `
    <div class="snapshot-info">Mock 回归完成：共 ${data.count} 个，通过 ${data.passed} 个，待人工复核 ${data.failed} 个。</div>
    ${results
      .map(
        (result) => `
      <div class="regression-item ${result.pass ? "pass" : "fail"}">
        <div class="sample-head">
          <strong class="mono">${escapeHtml(shortId(result.sample_id))}</strong>
          <span class="badge ${result.action}">${escapeHtml(result.action)}</span>
          <span class="score">${result.pass ? "PASS" : "REVIEW"} · ${result.score}</span>
          <span class="chip">${escapeHtml(result.verdict)}</span>
        </div>
        <p>${escapeHtml(result.response.answer)}</p>
        <details><summary>查看请求与评分依据</summary><pre>${escapeHtml(JSON.stringify(result.request, null, 2))}</pre></details>
      </div>
    `,
      )
      .join("")}
  `;
}

function bindSnapshotControls() {
  $("btn-refresh-distribution").addEventListener("click", loadDistribution);
  $("btn-refresh-withdrawals").addEventListener("click", loadWithdrawals);
  $("btn-run-all").addEventListener("click", async (event) => {
    const button = event.currentTarget;
    button.disabled = true;
    const originalText = button.textContent;
    button.textContent = "Mock 回归运行中…";
    try {
      const data = await api("/api/regression/run", { method: "POST" });
      renderRegressionReport(data);
    } catch (error) {
      $("regression-report").innerHTML = `<div class="snapshot-info">运行失败：${escapeHtml(error.message)}</div>`;
    } finally {
      button.disabled = false;
      button.textContent = originalText;
    }
  });
}
