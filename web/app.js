"use strict";

const EVENT_OPTIONS = [
  { value: "order.created", label: "订单创建", icon: "OR" },
  { value: "order.refunded", label: "订单退款", icon: "RF" },
  { value: "payment.failed", label: "支付失败", icon: "PY" },
  { value: "payment.succeeded", label: "支付成功", icon: "OK" },
  { value: "ticket.created", label: "工单创建", icon: "TK" },
  { value: "ticket.no_response", label: "工单超时未响应", icon: "SL" },
  { value: "inventory.low", label: "库存不足", icon: "IN" },
  { value: "customer.created", label: "客户注册", icon: "CU" },
  { value: "customer.updated", label: "客户资料变更", icon: "UP" },
];

const FIELD_OPTIONS = [
  { field: "amount", label: "订单金额", unit: "元", numeric: true },
  { field: "customer_tier", label: "客户等级", unit: "", numeric: false },
  { field: "region", label: "区域", unit: "", numeric: false },
  { field: "failure_count", label: "连续失败次数", unit: "次", numeric: true },
  { field: "waiting_hours", label: "未响应时长", unit: "小时", numeric: true },
  { field: "stock", label: "可售库存", unit: "件", numeric: true },
  { field: "channel", label: "来源渠道", unit: "", numeric: false },
  { field: "payment_method", label: "支付方式", unit: "", numeric: false },
  { field: "status", label: "业务状态", unit: "", numeric: false },
  { field: "content", label: "内容关键词", unit: "", numeric: false },
];

const OPERATOR_OPTIONS = [
  { value: "gt", label: "> 大于", numeric: true },
  { value: "gte", label: "≥ 不低于", numeric: true },
  { value: "lt", label: "< 小于", numeric: true },
  { value: "lte", label: "≤ 不超过", numeric: true },
  { value: "eq", label: "= 等于", numeric: false },
  { value: "neq", label: "≠ 不等于", numeric: false },
  { value: "contains", label: "包含", numeric: false },
];

const STATUS_META = {
  enabled: { label: "已启用", className: "enabled" },
  staged: { label: "待启用", className: "staged" },
  draft: { label: "草稿", className: "draft" },
};

const ACTION_LABELS = {
  notify: "通知",
  assign: "分配",
  escalate: "升级",
  tag: "打标签",
  create_ticket: "创建工单",
  email: "发送邮件",
  webhook: "调用 Webhook",
};

const state = {
  rules: [],
  events: [],
  archive: null,
  selectedId: "",
  candidate: null,
  analysis: null,
  parseResult: null,
  preview: null,
  versions: [],
  filter: "all",
  search: "",
  dirty: false,
  selectedEvents: new Set(["EVT-1001", "EVT-2001", "EVT-3001"]),
  analyzeTimer: null,
  analyzeSequence: 0,
  toastTimer: null,
};

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

async function api(path, options = {}) {
  const request = {
    method: options.method || "GET",
    headers: { Accept: "application/json" },
  };
  if (options.body !== undefined) {
    request.headers["Content-Type"] = "application/json";
    request.body = JSON.stringify(options.body);
  }
  const response = await fetch(path, request);
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(payload.error || `请求失败 (${response.status})`);
    error.status = response.status;
    error.payload = payload;
    throw error;
  }
  return payload;
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function formatTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  }).format(date);
}

function eventLabel(value) {
  return EVENT_OPTIONS.find((event) => event.value === value)?.label || "未识别事件";
}

function fieldMeta(field) {
  return FIELD_OPTIONS.find((item) => item.field === field) || {
    field, label: field || "自定义字段", unit: "", numeric: false,
  };
}

function statusMeta(status) {
  return STATUS_META[status] || STATUS_META.draft;
}

function actionLabel(type) {
  return ACTION_LABELS[type] || "待补充动作";
}

function blankRule() {
  return {
    id: "",
    name: "",
    description: "",
    status: "draft",
    priority: 50,
    trigger: { event: "order.created", eventLabel: "订单创建", conditions: [] },
    action: { type: "notify", target: "", detail: "" },
    version: 0,
    createdAt: "",
    updatedAt: "",
  };
}

function showToast(message, kind = "") {
  const toast = $("#toast");
  toast.textContent = message;
  toast.className = `toast visible ${kind}`;
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => {
    toast.className = "toast";
  }, 3400);
}

function setButtonsDisabled(disabled) {
  ["#parseButton", "#saveDraft", "#saveStaged", "#enableRule", "#previewButton"].forEach((selector) => {
    const button = $(selector);
    if (button) button.disabled = disabled;
  });
}

function renderStatus() {
  const meta = statusMeta(state.candidate?.status);
  $("#editorStatus").textContent = meta.label;
  $("#editorStatus").className = `status-pill ${meta.className}`;
  $("#dirtyFlag").hidden = !state.dirty;
  $("#breadcrumbName").textContent = state.candidate?.name || "新规则";
}

function renderLibrary() {
  const container = $("#ruleList");
  const query = state.search.trim().toLowerCase();
  const filtered = state.rules.filter((rule) => {
    const matchesFilter = state.filter === "all" || rule.status === state.filter;
    const haystack = `${rule.name} ${rule.description} ${rule.action?.target || ""} ${eventLabel(rule.trigger?.event)}`.toLowerCase();
    return matchesFilter && (!query || haystack.includes(query));
  });
  if (!filtered.length) {
    container.innerHTML = `<div class="rule-empty">没有匹配的规则。<br>点击右上角 ＋ 创建一条。</div>`;
    return;
  }
  container.innerHTML = filtered.map((rule) => {
    const meta = statusMeta(rule.status);
    const active = rule.id === state.selectedId ? " active" : "";
    return `
      <button class="rule-card${active}" type="button" data-rule-id="${escapeHTML(rule.id)}">
        <div class="rule-card-top">
          <span class="rule-card-name">${escapeHTML(rule.name || "未命名规则")}</span>
          <span class="status-dot ${meta.className}" title="${meta.label}"></span>
        </div>
        <div class="rule-card-meta">
          <span>${escapeHTML(eventLabel(rule.trigger?.event))}</span>
          <span class="meta-dot"></span>
          <span>${escapeHTML(actionLabel(rule.action?.type))}</span>
          <span class="meta-dot"></span>
          <span>P${rule.priority}</span>
        </div>
      </button>`;
  }).join("");
}

function renderEditor() {
  const candidate = state.candidate;
  if (!candidate) return;
  $("#ruleTitle").value = candidate.name || "";
  $("#ruleSubline").textContent = candidate.description
    ? candidate.description
    : "用自然语言描述业务意图，或直接调整结构。";
  $("#nlInput").value = candidate.description || "";
  $("#eventSelect").innerHTML = EVENT_OPTIONS.map((event) => (
    `<option value="${event.value}"${candidate.trigger?.event === event.value ? " selected" : ""}>${event.label} · ${event.value}</option>`
  )).join("");
  $("#priorityRange").value = candidate.priority;
  $("#priorityNumber").value = candidate.priority;
  renderPriorityWord(candidate.priority);
  $("#actionType").value = candidate.action?.type || "notify";
  $("#actionTarget").value = candidate.action?.target || "";
  $("#actionDetail").value = candidate.action?.detail || "";
  renderConditions();
  renderParseTrace();
  renderStatus();
}

function renderPriorityWord(priority) {
  const value = Number(priority) || 50;
  let label = "标准";
  if (value >= 85) label = "紧急";
  else if (value >= 65) label = "优先";
  else if (value <= 35) label = "低优";
  $("#priorityWord").textContent = `${label} · ${value}`;
}

function renderConditions() {
  const conditions = state.candidate?.trigger?.conditions || [];
  const list = $("#conditionList");
  $("#conditionEmpty").classList.toggle("visible", conditions.length === 0);
  list.innerHTML = conditions.map((condition, index) => {
    const meta = fieldMeta(condition.field);
    return `
      <div class="condition-row" data-index="${index}">
        <select class="condition-field" aria-label="条件字段">
          ${FIELD_OPTIONS.map((item) => `<option value="${item.field}"${condition.field === item.field ? " selected" : ""}>${item.label}</option>`).join("")}
        </select>
        <select class="condition-operator" aria-label="比较方式">
          ${operatorOptions(condition.operator, meta.numeric)}
        </select>
        <input class="condition-value" aria-label="条件值" value="${escapeHTML(condition.value)}">
        <input class="unit-input" aria-label="单位" value="${escapeHTML(condition.unit ?? meta.unit)}" placeholder="单位">
        <button class="remove-condition" type="button" aria-label="删除条件">×</button>
      </div>`;
  }).join("");
}

function operatorOptions(selected, numeric) {
  return OPERATOR_OPTIONS.filter((operator) => (
    numeric ? operator.value !== "contains" : !operator.numeric
  ))
    .map((operator) => `<option value="${operator.value}"${selected === operator.value ? " selected" : ""}>${operator.label}</option>`)
    .join("");
}

function renderParseTrace() {
  const trace = $("#parseTrace");
  const result = state.parseResult;
  if (!result) {
    trace.hidden = true;
    return;
  }
  trace.hidden = false;
  const percent = Math.round((result.confidence || 0) * 100);
  $("#confidenceLabel").textContent = `置信度 ${percent}%`;
  $("#confidenceBar").style.width = `${percent}%`;
  $("#traceSteps").innerHTML = (result.steps || [])
    .map((step) => `<li>${escapeHTML(step)}</li>`).join("");
}

function renderAnalysis() {
  const analysis = state.analysis;
  const health = $("#healthCard");
  const issueList = $("#issueList");
  const badge = $("#issueBadge");
  if (!analysis) {
    health.className = "health-card";
    $("#healthScore").textContent = "—";
    $("#healthTitle").textContent = "检查中";
    $("#healthSummary").textContent = "正在比对已有规则…";
    issueList.innerHTML = `<div class="issue-empty">更新结构化字段后，这里会自动显示冲突与范围歧义。</div>`;
    badge.textContent = "0";
    return;
  }

  const conflicts = (analysis.conflicts || []).map((item) => ({
    severity: item.severity,
    title: item.message,
    suggestion: item.suggestion,
  }));
  const ambiguities = (analysis.ambiguities || []).map((item) => ({
    severity: item.severity,
    title: item.message,
    suggestion: item.suggestion,
  }));
  const items = [...conflicts, ...ambiguities];
  const errors = items.filter((item) => item.severity === "error").length;
  const warnings = items.filter((item) => item.severity === "warning").length;
  const score = Math.max(18, 100 - errors * 24 - warnings * 7);
  const tone = errors ? "bad" : warnings ? "warn" : "good";
  health.className = `health-card ${tone}`;
  $("#healthScore").textContent = score;
  $("#healthTitle").textContent = errors
    ? "存在阻断项"
    : warnings ? "可启用，需确认" : "准备就绪";
  $("#healthSummary").textContent = analysis.summary || "规则检查完成。";
  badge.textContent = items.length;
  $("#issueCountLabel").textContent = `${items.length} 项`;

  if (!items.length) {
    issueList.innerHTML = `
      <div class="issue-empty">
        <div style="font-size:18px;margin-bottom:5px;color:#4c9b6d">✓</div>
        未发现事件、条件区间或动作冲突。<br>规则范围清晰，可以启用。
      </div>`;
    return;
  }
  issueList.innerHTML = items.map((item) => {
    const severity = item.severity === "error" ? "error" : item.severity === "warning" ? "warning" : "info";
    const symbol = severity === "error" ? "!" : severity === "warning" ? "?" : "i";
    return `
      <article class="issue-card ${severity}">
        <div class="issue-top">
          <span class="issue-symbol ${severity}">${symbol}</span>
          <b>${escapeHTML(item.title)}</b>
        </div>
        ${item.suggestion ? `<p class="issue-suggestion">${escapeHTML(item.suggestion)}</p>` : ""}
      </article>`;
  }).join("");
}

function renderEventPicker() {
  const picker = $("#eventPicker");
  picker.innerHTML = state.events.map((event) => {
    const selected = state.selectedEvents.has(event.id);
    return `
      <label class="event-option${selected ? " selected" : ""}" data-event-id="${escapeHTML(event.id)}">
        <input class="event-check" type="checkbox" value="${escapeHTML(event.id)}"${selected ? " checked" : ""}>
        <span class="event-main">
          <b>${escapeHTML(event.name)}</b>
          <small>${escapeHTML(event.description)}</small>
        </span>
        <span class="event-id">${escapeHTML(event.id)}</span>
      </label>`;
  }).join("");
  updateSelectedEventCount();
}

function updateSelectedEventCount() {
  $("#selectedEventCount").textContent = `${state.selectedEvents.size} / ${state.events.length}`;
}

function renderPreview() {
  const summary = $("#previewSummary");
  const results = $("#previewResults");
  if (!state.preview) {
    summary.hidden = true;
    results.innerHTML = `<div class="version-empty">选择示例事件并运行预览，系统会展示命中规则与优先级裁决。</div>`;
    return;
  }
  summary.hidden = false;
  summary.textContent = state.preview.summary;
  results.innerHTML = state.preview.matches.map((match) => {
    const matched = match.matched;
    const winning = match.winningAction;
    const hitCount = (match.hits || []).filter((hit) => hit.matched).length;
    const reason = (match.hits || []).find((hit) => hit.isCandidate)?.reason || "";
    return `
      <article class="preview-result${matched ? " matched" : ""}">
        <div class="preview-result-head">
          <span class="match-icon ${matched ? "yes" : "no"}">${matched ? "✓" : "–"}</span>
          <b>${escapeHTML(match.eventName)}</b>
          <small>${escapeHTML(match.eventId)}</small>
        </div>
        ${matched ? `
          <div class="preview-action">
            <span>FINAL ACTION · ${hitCount} 条命中</span>
            <b>${escapeHTML(actionLabel(winning?.type))}${winning?.target ? ` → ${escapeHTML(winning.target)}` : ""}</b>
            <p>${escapeHTML(winning?.detail || "规则动作已执行")}</p>
          </div>
          <p class="priority-explain"><b>优先级解释：</b>${escapeHTML(match.priorityExplanation)}</p>
        ` : `
          <p class="priority-explain">${escapeHTML(reason || match.priorityExplanation || "未命中候选规则")}</p>
        `}
      </article>`;
  }).join("");
}

function renderVersions() {
  const candidate = state.candidate;
  const versions = [...state.versions].reverse();
  $("#currentVersion").textContent = `v${candidate?.version || 0}`;
  $("#versionStatus").textContent = candidate?.status === "enabled"
    ? `已启用 · 当前 v${candidate.version}`
    : candidate?.status === "staged" ? "待启用 · 尚未进入线上版本" : "尚未启用";
  $("#versionListCount").textContent = `${versions.length} 条`;
  if (!versions.length) {
    $("#versionList").innerHTML = `<div class="version-empty">暂无可归档版本。首次启用后会生成完整快照。</div>`;
  } else {
    $("#versionList").innerHTML = versions.map((version) => `
      <div class="version-item">
        <b>v${version.version} · ${escapeHTML(version.rule.name)}</b>
        <p>${formatTime(version.enabledAt)} · P${version.rule.priority}</p>
        <span>${escapeHTML(actionLabel(version.rule.action.type))} · ${escapeHTML(version.rule.trigger.eventLabel || eventLabel(version.rule.trigger.event))}</span>
      </div>`).join("");
  }
  renderHits();
}

function renderHits() {
  const hits = (state.archive?.hits || []).filter((hit) => {
    return !state.selectedId || hit.ruleId === state.selectedId;
  });
  if (!hits.length) {
    $("#hitList").innerHTML = `<div class="hit-empty">运行一次模拟预览后，命中记录会归档到 hits.json。</div>`;
    return;
  }
  $("#hitList").innerHTML = [...hits].reverse().slice(0, 6).map((hit) => {
    const event = state.events.find((item) => item.id === hit.eventId);
    return `
      <div class="hit-item">
        <span class="hit-state"></span>
        <div>
          <b>${escapeHTML(event?.name || hit.eventId)}</b>
          <small>${formatTime(hit.at)} · ${hit.matchedRuleIds?.length || 0} 条命中</small>
        </div>
      </div>`;
  }).join("");
}

function updateArchiveCounts() {
  const counts = state.archive?.counts || {};
  $("#versionCount").textContent = counts.versions ?? 0;
  $("#hitCount").textContent = counts.hits ?? 0;
  renderArchiveDialog();
}

function renderArchiveDialog() {
  const counts = state.archive?.counts || {};
  const files = ["rules.json", "versions.json", "hits.json"];
  $("#archiveFiles").innerHTML = files.map((file) => `
    <div class="archive-file"><code>${file}</code><small>${file === "rules.json" ? "工作副本" : file === "versions.json" ? "启用快照" : "并发命中"}</small></div>
  `).join("");
  $("#archiveStats").innerHTML = [
    ["规则", counts.rules ?? 0],
    ["版本", counts.versions ?? 0],
    ["命中", counts.hits ?? 0],
  ].map(([label, value]) => `<div class="archive-stat"><b>${value}</b><span>${label}</span></div>`).join("");
}

function switchInspectorTab(tab) {
  $$(".inspector-tab").forEach((button) => {
    button.classList.toggle("active", button.dataset.tab === tab);
  });
  $$(".inspector-panel").forEach((panel) => {
    panel.classList.toggle("active", panel.id === `panel-${tab}`);
  });
}

async function refreshArchive() {
  try {
    state.archive = await api("/api/archive");
    updateArchiveCounts();
    renderHits();
  } catch {
    showToast("读取本地归档失败", "error");
  }
}

async function refreshVersions() {
  if (!state.selectedId) {
    state.versions = [];
    renderVersions();
    return;
  }
  const expectedId = state.selectedId;
  try {
    const payload = await api(`/api/rules/${encodeURIComponent(expectedId)}/versions`);
    if (state.selectedId === expectedId) {
      state.versions = payload.versions || [];
      renderVersions();
    }
  } catch {
    state.versions = [];
    renderVersions();
  }
}

function markDirty() {
  state.dirty = true;
  renderStatus();
  renderLibrary();
  clearTimeout(state.analyzeTimer);
  state.analyzeTimer = setTimeout(() => analyzeCandidate(), 550);
}

async function analyzeCandidate(showFailure = false) {
  if (!state.candidate) return;
  const sequence = ++state.analyzeSequence;
  const candidate = clone(state.candidate);
  try {
    const analysis = await api("/api/rules/analyze", {
      method: "POST",
      body: { rule: candidate },
    });
    if (sequence !== state.analyzeSequence) return;
    state.analysis = analysis;
    renderAnalysis();
  } catch (error) {
    if (showFailure) showToast(error.message, "error");
  }
}

async function selectRule(id) {
  if (state.dirty && !window.confirm("当前修改尚未保存，确定切换规则吗？")) return;
  const rule = state.rules.find((item) => item.id === id);
  if (!rule) return;
  state.selectedId = id;
  state.candidate = clone(rule);
  state.analysis = null;
  state.parseResult = null;
  state.preview = null;
  state.versions = [];
  state.dirty = false;
  renderLibrary();
  renderEditor();
  renderAnalysis();
  renderPreview();
  renderVersions();
  switchInspectorTab("analysis");
  await Promise.all([analyzeCandidate(), refreshVersions(), refreshArchive()]);
}

function createNewRule() {
  if (state.dirty && !window.confirm("当前修改尚未保存，确定新建规则吗？")) return;
  state.selectedId = "";
  state.candidate = blankRule();
  state.analysis = null;
  state.parseResult = null;
  state.preview = null;
  state.versions = [];
  state.dirty = false;
  renderLibrary();
  renderEditor();
  renderAnalysis();
  renderPreview();
  renderVersions();
  switchInspectorTab("analysis");
  analyzeCandidate();
  window.setTimeout(() => $("#nlInput").focus(), 50);
}

async function handleParse() {
  const text = $("#nlInput").value.trim();
  if (!text) {
    showToast("先输入一段自然语言规则", "error");
    $("#nlInput").focus();
    return;
  }
  const button = $("#parseButton");
  button.disabled = true;
  button.innerHTML = `<span class="spark">✦</span> 正在解析…`;
  try {
    const result = await api("/api/rules/parse", { method: "POST", body: { text } });
    const parsed = result.rule;
    if (state.candidate?.id) {
      parsed.id = state.candidate.id;
      parsed.status = state.candidate.status;
      parsed.version = state.candidate.version;
      parsed.createdAt = state.candidate.createdAt;
    }
    state.candidate = parsed;
    state.parseResult = result;
    state.dirty = true;
    renderEditor();
    renderLibrary();
    markDirty();
    showToast(`解析完成，置信度 ${Math.round(result.confidence * 100)}%`, "success");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    button.disabled = false;
    button.innerHTML = `<span class="spark">✦</span> 解析为规则`;
  }
}

function validateCandidate() {
  const candidate = state.candidate;
  if (!candidate) return "请先选择或新建规则";
  if (!candidate.name?.trim() && !candidate.description?.trim()) return "请填写规则名称或自然语言描述";
  if (!candidate.action?.target?.trim()) return "请补充执行目标";
  if (!candidate.trigger?.event) return "请选择触发事件";
  for (const condition of candidate.trigger.conditions || []) {
    if (!condition.field || !String(condition.value).trim()) return "请完整填写每个条件的字段和值";
  }
  return "";
}

async function saveRule(mode) {
  const validationError = validateCandidate();
  if (validationError) {
    showToast(validationError, "error");
    switchInspectorTab("analysis");
    renderAnalysis();
    return;
  }
  setButtonsDisabled(true);
  const activate = mode === "enabled";
  const status = mode === "draft" ? "draft" : "staged";
  try {
    const response = await api("/api/rules/save", {
      method: "POST",
      body: { rule: state.candidate, activate, status },
    });
    const saved = response.rule;
    const existingIndex = state.rules.findIndex((item) => item.id === saved.id);
    if (existingIndex >= 0) state.rules[existingIndex] = saved;
    else state.rules.push(saved);
    state.selectedId = saved.id;
    state.candidate = clone(saved);
    state.analysis = response.analysis;
    state.dirty = false;
    renderLibrary();
    renderEditor();
    renderAnalysis();
    switchInspectorTab("analysis");
    await Promise.all([refreshVersions(), refreshArchive()]);
    const messages = {
      draft: "草稿已保存",
      staged: "规则已暂存，可继续检查后启用",
      enabled: `规则已启用，归档为 v${saved.version}`,
    };
    showToast(messages[mode] || "规则已保存", "success");
  } catch (error) {
    if (error.status === 409 && error.payload?.analysis) {
      state.analysis = error.payload.analysis;
      renderAnalysis();
      switchInspectorTab("analysis");
    }
    showToast(error.message, "error");
  } finally {
    setButtonsDisabled(false);
  }
}

async function previewCandidate() {
  const validationError = validateCandidate();
  if (validationError) {
    showToast(validationError, "error");
    return;
  }
  if (!state.selectedEvents.size) {
    showToast("至少选择一个示例事件", "error");
    return;
  }
  setButtonsDisabled(true);
  try {
    const result = await api("/api/rules/preview", {
      method: "POST",
      body: { rule: state.candidate, eventIds: [...state.selectedEvents] },
    });
    state.preview = result;
    renderPreview();
    switchInspectorTab("preview");
    showToast(`预览完成，命中 ${result.matchedCount} 个示例事件`, "success");
    await refreshArchive();
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    setButtonsDisabled(false);
  }
}

async function loadInitialData() {
  const [rulesPayload, eventPayload, archivePayload] = await Promise.all([
    api("/api/rules"),
    api("/api/mock/events"),
    api("/api/archive"),
  ]);
  state.rules = rulesPayload.rules || [];
  state.events = eventPayload.events || [];
  state.archive = archivePayload;
  renderEventPicker();
  updateArchiveCounts();
  renderLibrary();
  if (state.rules.length) {
    await selectRule(state.rules[0].id);
  } else {
    createNewRule();
  }
}

$(".filter-tabs").addEventListener("click", (event) => {
  const button = event.target.closest(".filter-tab");
  if (!button) return;
  state.filter = button.dataset.filter;
  $$(".filter-tab").forEach((tab) => tab.classList.toggle("active", tab === button));
  renderLibrary();
});

$("#ruleSearch").addEventListener("input", (event) => {
  state.search = event.target.value;
  renderLibrary();
});

$("#ruleList").addEventListener("click", (event) => {
  const card = event.target.closest(".rule-card");
  if (!card) return;
  selectRule(card.dataset.ruleId);
});

$("#newRuleButton").addEventListener("click", createNewRule);
$("#parseButton").addEventListener("click", handleParse);
$("#recheckButton").addEventListener("click", () => {
  analyzeCandidate(true);
  showToast("正在重新比对规则…");
});
$("#saveDraft").addEventListener("click", () => saveRule("draft"));
$("#saveStaged").addEventListener("click", () => saveRule("staged"));
$("#enableRule").addEventListener("click", () => saveRule("enabled"));
$("#previewButton").addEventListener("click", previewCandidate);

$("#sampleRow").addEventListener("click", (event) => {
  const button = event.target.closest(".sample-chip");
  if (!button) return;
  $("#nlInput").value = button.dataset.sample;
  state.candidate.description = button.dataset.sample;
  markDirty();
  $("#nlInput").focus();
});

$("#ruleTitle").addEventListener("input", (event) => {
  state.candidate.name = event.target.value;
  renderStatus();
  renderLibrary();
  markDirty();
});

$("#nlInput").addEventListener("input", (event) => {
  state.candidate.description = event.target.value;
  markDirty();
});

$("#eventSelect").addEventListener("change", (event) => {
  state.candidate.trigger.event = event.target.value;
  state.candidate.trigger.eventLabel = eventLabel(event.target.value);
  markDirty();
});

function updatePriority(value) {
  const numeric = Math.max(1, Math.min(100, Number(value) || 50));
  state.candidate.priority = numeric;
  $("#priorityRange").value = numeric;
  $("#priorityNumber").value = numeric;
  renderPriorityWord(numeric);
  markDirty();
}

$("#priorityRange").addEventListener("input", (event) => updatePriority(event.target.value));
$("#priorityNumber").addEventListener("input", (event) => {
  if (event.target.value !== "") updatePriority(event.target.value);
});

$("#actionType").addEventListener("change", (event) => {
  state.candidate.action.type = event.target.value;
  markDirty();
});
$("#actionTarget").addEventListener("input", (event) => {
  state.candidate.action.target = event.target.value;
  markDirty();
});
$("#actionDetail").addEventListener("input", (event) => {
  state.candidate.action.detail = event.target.value;
  markDirty();
});

$("#addCondition").addEventListener("click", () => {
  state.candidate.trigger.conditions.push({
    field: "amount", label: "订单金额", operator: "gt", value: "500", unit: "元",
  });
  renderConditions();
  markDirty();
});

$("#conditionList").addEventListener("click", (event) => {
  const button = event.target.closest(".remove-condition");
  if (!button) return;
  const row = button.closest(".condition-row");
  state.candidate.trigger.conditions.splice(Number(row.dataset.index), 1);
  renderConditions();
  markDirty();
});

$("#conditionList").addEventListener("change", (event) => {
  const row = event.target.closest(".condition-row");
  if (!row) return;
  const condition = state.candidate.trigger.conditions[Number(row.dataset.index)];
  if (!condition) return;
  if (event.target.classList.contains("condition-field")) {
    const meta = fieldMeta(event.target.value);
    condition.field = meta.field;
    condition.label = meta.label;
    condition.unit = meta.unit;
    const numericOperator = OPERATOR_OPTIONS.find((item) => item.value === condition.operator && item.numeric);
    if (meta.numeric && !numericOperator) condition.operator = "gte";
    if (!meta.numeric && (!["eq", "neq", "contains"].includes(condition.operator))) condition.operator = "eq";
    renderConditions();
  }
  if (event.target.classList.contains("condition-operator")) {
    condition.operator = event.target.value;
  }
  markDirty();
});

$("#conditionList").addEventListener("input", (event) => {
  const row = event.target.closest(".condition-row");
  if (!row) return;
  const condition = state.candidate.trigger.conditions[Number(row.dataset.index)];
  if (!condition) return;
  if (event.target.classList.contains("condition-value")) condition.value = event.target.value;
  if (event.target.classList.contains("unit-input")) condition.unit = event.target.value;
  markDirty();
});

$(".inspector-tabs").addEventListener("click", (event) => {
  const button = event.target.closest(".inspector-tab");
  if (!button) return;
  switchInspectorTab(button.dataset.tab);
});

$("#eventPicker").addEventListener("change", (event) => {
  if (!event.target.classList.contains("event-check")) return;
  const option = event.target.closest(".event-option");
  if (event.target.checked) state.selectedEvents.add(event.target.value);
  else state.selectedEvents.delete(event.target.value);
  option.classList.toggle("selected", event.target.checked);
  updateSelectedEventCount();
});

$("#toggleAllEvents").addEventListener("click", () => {
  if (state.selectedEvents.size === state.events.length) state.selectedEvents.clear();
  else state.events.forEach((event) => state.selectedEvents.add(event.id));
  renderEventPicker();
});

$("#archiveButton").addEventListener("click", () => {
  renderArchiveDialog();
  $("#archiveDialog").showModal();
});
$("#closeArchive").addEventListener("click", () => $("#archiveDialog").close());
$("#archiveDialog").addEventListener("click", (event) => {
  if (event.target === $("#archiveDialog")) $("#archiveDialog").close();
});

document.addEventListener("keydown", (event) => {
  if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
    event.preventDefault();
    handleParse();
  }
});

loadInitialData().catch((error) => {
  showToast(`初始化失败：${error.message}`, "error");
  console.error(error);
});
