"use strict";

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

const state = {
  bootstrap: null,
  comparison: null,
  history: [],
  filter: "all",
  busy: false,
  compareSeq: 0,
  toastTimer: null,
  selected: {
    specId: null,
    productId: null,
    baselineId: null,
  },
};

const STATUS_LABELS = {
  equal: "一致",
  different: "差异",
  missing_product: "缺少产品值",
  missing_baseline: "缺少基准值",
  missing_both: "双方缺失",
};

const VERDICT_LABELS = {
  confirmed_diff: "确认差异",
  not_a_diff: "判定一致",
  needs_review: "待复核",
};

const SEVERITY_LABELS = {
  high: "HIGH",
  medium: "MED",
  low: "LOW",
};

const escapeHTML = (value) => String(value ?? "").replace(/[&<>"']/g, (char) => ({
  "&": "&amp;",
  "<": "&lt;",
  ">": "&gt;",
  '"': "&quot;",
  "'": "&#039;",
}[char]));

function currentSpec() {
  return state.bootstrap?.specs.find((spec) => spec.id === state.selected.specId) || null;
}

function currentProduct() {
  return state.bootstrap?.products.find((product) => product.id === state.selected.productId) || null;
}

function currentBaseline() {
  return state.bootstrap?.baselines.find((baseline) => baseline.id === state.selected.baselineId) || null;
}

function specByID(id) {
  return state.bootstrap?.specs.find((spec) => spec.id === id) || null;
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function setBusy(busy) {
  state.busy = busy;
  const button = $("#compareButton");
  button.classList.toggle("is-busy", busy);
  button.disabled = busy;
  $("span", button).textContent = busy ? "计算中" : "生成对比";
}

async function api(path, options = {}) {
  const init = {
    method: options.method || "GET",
    headers: {},
  };
  if (options.body !== undefined) {
    init.headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(options.body);
  }
  const response = await fetch(path, init);
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    const error = new Error(payload?.error?.message || `请求失败（HTTP ${response.status}）`);
    error.code = payload?.error?.code || "request_failed";
    throw error;
  }
  return payload?.data;
}

function showToast(message, isError = false) {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.toggle("is-error", isError);
  toast.classList.add("is-visible");
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => toast.classList.remove("is-visible"), 4200);
}

async function loadBootstrap({ resetSpec = false, resetProduct = false, resetBaseline = false } = {}) {
  const previous = { ...state.selected };
  const bootstrap = await api("/api/bootstrap");
  state.bootstrap = bootstrap;

  const specExists = bootstrap.specs.some((spec) => spec.id === previous.specId);
  const productExists = bootstrap.products.some((product) => product.id === previous.productId);
  const baselineExists = bootstrap.baselines.some((baseline) => baseline.id === previous.baselineId);

  state.selected.specId = resetSpec || !specExists ? bootstrap.activeSpecId : previous.specId;
  state.selected.productId = resetProduct || !productExists ? bootstrap.products[0]?.id : previous.productId;
  const preferredBaseline = bootstrap.baselines.find((baseline) => baseline.manual) || bootstrap.baselines[0];
  state.selected.baselineId = resetBaseline || !baselineExists ? preferredBaseline?.id : previous.baselineId;

  renderBootstrap();
}

async function loadHistory() {
  state.history = await api("/api/history");
  renderHistory();
}

async function compare({ snapshotId = "" } = {}) {
  if (!state.bootstrap) return;
  const sequence = ++state.compareSeq;
  setBusy(true);
  try {
    const body = {
      productId: state.selected.productId,
      baselineId: state.selected.baselineId,
      specVersionId: state.selected.specId,
    };
    if (snapshotId) body.snapshotId = snapshotId;
    const result = await api("/api/compare", {
      method: "POST",
      body,
    });
    if (sequence !== state.compareSeq) return;
    state.comparison = result;
    renderComparison();
    await loadHistory();
  } catch (error) {
    if (sequence !== state.compareSeq) return;
    state.comparison = null;
    renderComparison();
    showToast(error.message, true);
  } finally {
    if (sequence === state.compareSeq) setBusy(false);
  }
}

async function reloadAll({ resetSpec = false, resetProduct = false, resetBaseline = false } = {}) {
  try {
    await loadBootstrap({ resetSpec, resetProduct, resetBaseline });
    await compare();
  } catch (error) {
    showToast(error.message, true);
  }
}

function bindEvents() {
  $("#specSelect").addEventListener("change", (event) => {
    state.selected.specId = event.target.value;
    state.filter = "all";
    renderBootstrap();
    compare();
  });
  $("#productSelect").addEventListener("change", (event) => {
    state.selected.productId = event.target.value;
    state.filter = "all";
    renderBootstrap();
    compare();
  });
  $("#baselineSelect").addEventListener("change", (event) => {
    state.selected.baselineId = event.target.value;
    state.filter = "all";
    renderBootstrap();
    compare();
  });
  document.addEventListener("click", handleClick);
  $("#conflictForm").addEventListener("submit", submitConflict);
  $("#conclusionForm").addEventListener("submit", submitConclusion);
  $("#baselineForm").addEventListener("submit", submitBaseline);
}

async function init() {
  bindEvents();
  try {
    await loadBootstrap({ resetSpec: true, resetProduct: true, resetBaseline: true });
    await compare();
  } catch (error) {
    $("#fieldList").innerHTML = `<div class="empty-state"><div><strong>无法连接服务</strong><p>${escapeHTML(error.message)}</p></div></div>`;
    showToast(error.message, true);
  }
}

init();

function handleClick(event) {
  const target = event.target.closest("[data-action]");
  if (!target) return;
  const action = target.dataset.action;
  switch (action) {
    case "reload":
      reloadAll().then(() => showToast("已重新读取本地 mock 与 JSON 状态"));
      break;
    case "compare":
      compare();
      break;
    case "filter":
      state.filter = target.dataset.filter || "all";
      renderFilterTabs();
      renderFieldList();
      break;
    case "conflict":
      openConflictDialog(target.dataset.field);
      break;
    case "conclusion":
      openConclusionDialog(target.dataset.field);
      break;
    case "resolve-conflict":
      resolveConflict(target.dataset.id);
      break;
    case "regenerate-baseline":
      regenerateBaseline();
      break;
    case "edit-baseline":
      openBaselineDialog();
      break;
    case "spec-update":
      moveSpec("update");
      break;
    case "spec-rollback":
      moveSpec("rollback");
      break;
    case "load-history":
      loadHistoricalSnapshot(target);
      break;
    case "close-dialog":
      target.closest("dialog")?.close();
      break;
    default:
      break;
  }
}

function renderBootstrap() {
  if (!state.bootstrap) return;
  const bootstrap = state.bootstrap;
  const spec = currentSpec();
  const product = currentProduct();
  const baseline = currentBaseline();

  $("#activeVersionBadge").textContent = `ACTIVE ${specByID(bootstrap.activeSpecId)?.label || "—"}`;
  $("#statSnapshots").textContent = bootstrap.stats.snapshots;
  $("#statConclusions").textContent = bootstrap.stats.activeConclusions;
  $("#statConflicts").textContent = bootstrap.stats.openConflicts;
  $("#statCandidates").textContent = bootstrap.candidateCount;

  $("#specSelect").innerHTML = bootstrap.specs.map((item) => (
    `<option value="${escapeHTML(item.id)}">${escapeHTML(item.label)}${item.id === bootstrap.activeSpecId ? " · 当前" : ""}</option>`
  )).join("");
  $("#productSelect").innerHTML = bootstrap.products.map((item) => (
    `<option value="${escapeHTML(item.id)}">${escapeHTML(item.name)} · ${escapeHTML(item.sku)}</option>`
  )).join("");
  $("#baselineSelect").innerHTML = bootstrap.baselines.map((item) => {
    const version = specByID(item.specVersionId)?.label || item.specVersionId;
    return `<option value="${escapeHTML(item.id)}">${escapeHTML(item.name)} · ${escapeHTML(version)}</option>`;
  }).join("");

  $("#specSelect").value = state.selected.specId;
  $("#productSelect").value = state.selected.productId;
  $("#baselineSelect").value = state.selected.baselineId;

  if (spec) {
    $("#specHint").textContent = `${spec.fields.length} 个字段 · ${spec.summary}`;
  }
  if (product && spec) {
    const hasFields = Boolean(product.fields?.[spec.id]);
    $("#productHint").textContent = hasFields
      ? `${product.sku} · 本地字段集可用`
      : `${product.name} 缺少 ${spec.label} 字段集`;
  }
  if (baseline) {
    $("#baselineHint").textContent = baseline.manual
      ? `人工锁定 · 基于 ${specByID(baseline.specVersionId)?.label || baseline.specVersionId}`
      : `生成基准 · revision ${baseline.revision}`;
  }

  renderSpecTimeline();
  renderBaselineCard();
}

function renderSpecTimeline() {
  if (!state.bootstrap) return;
  const bootstrap = state.bootstrap;
  const activeIndex = bootstrap.specs.findIndex((spec) => spec.id === bootstrap.activeSpecId);
  $("#specTimeline").innerHTML = bootstrap.specs.map((spec, index) => {
    const active = spec.id === bootstrap.activeSpecId;
    const stateClass = active ? "is-active" : index < activeIndex ? "is-past" : "";
    const flag = active ? "ACTIVE" : index < activeIndex ? "ARCHIVE" : "NEXT";
    return `
      <div class="spec-step ${stateClass}">
        <span class="spec-dot"></span>
        <div class="spec-version">
          <strong>${escapeHTML(spec.label)}</strong>
          <span>${escapeHTML(spec.releasedAt)} · ${escapeHTML(spec.status)}</span>
        </div>
        <span class="spec-flag">${flag}</span>
      </div>
    `;
  }).join("");

  const updateButton = $('[data-action="spec-update"]');
  const rollbackButton = $('[data-action="spec-rollback"]');
  updateButton.disabled = activeIndex < 0 || activeIndex >= bootstrap.specs.length - 1;
  rollbackButton.disabled = activeIndex <= 0;

  const events = bootstrap.runtime.events || [];
  $("#eventCount").textContent = `${events.length} event${events.length === 1 ? "" : "s"}`;
  if (!events.length) {
    $("#eventLog").textContent = "暂无规格事件。推进后只会让受影响结论过期。";
  } else {
    const event = events[events.length - 1];
    const type = event.type === "rollback" ? "ROLLBACK" : "UPDATE";
    $("#eventLog").innerHTML = `
      <b>${type} ${escapeHTML(specByID(event.fromSpecVersionId)?.label || event.fromSpecVersionId)} → ${escapeHTML(specByID(event.toSpecVersionId)?.label || event.toSpecVersionId)}</b><br>
      ${event.affectedFields?.length || 0} fields changed · ${event.expiredConclusionIds?.length || 0} expired · ${event.restoredDiffIds?.length || 0} restored
    `;
  }
}

function renderBaselineCard() {
  const baseline = currentBaseline();
  if (!baseline) return;
  const version = specByID(baseline.specVersionId);
  $("#baselineLock").textContent = baseline.manual ? "MANUAL LOCK" : "GENERATED";
  $("#baselineDetail").innerHTML = `
    <div class="baseline-summary">
      <p class="baseline-name">${escapeHTML(baseline.name)}</p>
      <div class="baseline-kind">
        <span class="${baseline.manual ? "is-manual" : ""}">${baseline.manual ? "人工基准" : "生成基准"}</span>
        <span>${baseline.locked ? "LOCKED" : "MUTABLE"}</span>
      </div>
    </div>
    <div class="baseline-meta">
      <div><span>VERSION</span><strong>${escapeHTML(version?.label || baseline.specVersionId)}</strong></div>
      <div><span>REVISION</span><strong>r${baseline.revision}</strong></div>
      <div><span>FIELDS</span><strong>${Object.keys(baseline.values || {}).length}</strong></div>
      <div><span>KIND</span><strong>${escapeHTML(baseline.kind || "—")}</strong></div>
    </div>
  `;
}

function renderComparison() {
  const result = state.comparison;
  const spec = currentSpec();
  const product = currentProduct();
  const baseline = currentBaseline();
  const mixed = result?.status === "incomparable" || result?.binding?.mixed;
  const binding = result?.binding;

  $("#bindingStrip").classList.toggle("is-mixed", Boolean(mixed));
  $("#boundSpec").textContent = binding ? `${binding.specVersionLabel} · ${binding.specVersionId}` : "—";
  $("#boundProduct").textContent = binding ? `${binding.productName} · ${binding.productSpecVersionId || "无字段集"}` : "—";
  $("#boundBaseline").textContent = binding ? `${binding.baselineName} · ${binding.baselineSpecVersionId}` : "—";
  $("#boundKey").textContent = result?.comparisonKey || "—";

  const banner = $("#mixedBanner");
  banner.hidden = !mixed;
  if (mixed) {
    $("#mixedMessage").textContent = "对比已标记为不可比。字段仍可定位，但不会生成差异候选或接受人工结论。";
    $("#mixedList").innerHTML = (binding?.mismatches || []).map((mismatch) => (
      `<li>${escapeHTML(mismatch.source)} · 期望 ${escapeHTML(mismatch.expected)} / 实际 ${escapeHTML(mismatch.actual)}</li>`
    )).join("");
  }

  const notice = $("#restoredNotice");
  notice.hidden = !result?.restored;
  if (result?.restored) {
    notice.innerHTML = `已恢复历史差异快照 <strong>${escapeHTML(result.id)}</strong> · 由回滚事件 <strong>${escapeHTML(result.restoredEventId)}</strong> 触发`;
  }

  if (!result) {
    $("#resultSummary").textContent = "当前条件无法生成对比。";
    $("#fieldList").innerHTML = `<div class="empty-state"><div><strong>没有可展示的对比</strong><p>调整规格、产品或比较基准后重试。</p></div></div>`;
    renderFilterTabs();
    return;
  }

  const fields = result.fields || [];
  const different = fields.filter((field) => field.status !== "equal").length;
  const equal = fields.length - different;
  if (mixed) {
    $("#resultSummary").textContent = `混用版本 · ${fields.length} 个字段仅用于定位来源，不参与差异判定`;
  } else {
    $("#resultSummary").textContent = `${spec?.label || ""} 规格 · ${fields.length} 个字段 · ${different} 处差异 · ${equal} 处一致 · 快照 ${result.snapshot?.id || result.id}`;
  }

  renderFilterTabs();
  renderFieldList();
  renderBaselineCard();
}

function renderFilterTabs() {
  const fields = state.comparison?.fields || [];
  const counts = {
    all: fields.length,
    different: fields.filter((field) => field.status !== "equal").length,
    equal: fields.filter((field) => field.status === "equal").length,
  };
  $$("#filterTabs [data-filter]").forEach((button) => {
    const filter = button.dataset.filter;
    button.classList.toggle("is-active", filter === state.filter);
    const label = filter === "all" ? "全部" : filter === "different" ? "差异" : "一致";
    button.textContent = `${label} ${counts[filter] ?? 0}`;
  });
}

function renderFieldList() {
  const fields = state.comparison?.fields || [];
  const filtered = fields.filter((field) => {
    if (state.filter === "different") return field.status !== "equal";
    if (state.filter === "equal") return field.status === "equal";
    return true;
  });
  if (!filtered.length) {
    $("#fieldList").innerHTML = `
      <div class="empty-state">
        <div><strong>${fields.length ? "此筛选下没有字段" : "没有字段数据"}</strong><p>${fields.length ? "切换筛选项查看其他字段。" : "当前规格版本与产品没有可用字段集。"}</p></div>
      </div>`;
    return;
  }
  $("#fieldList").innerHTML = filtered.map((field) => {
    const index = fields.indexOf(field);
    return renderFieldRow(field, index);
  }).join("");
}

function renderFieldRow(field, index) {
  const mixed = state.comparison?.status === "incomparable";
  const isDifferent = field.status === "different";
  const isMissing = field.status.startsWith("missing");
  const rowClass = isDifferent ? "is-different" : isMissing ? "is-missing" : "";
  const statusClass = isDifferent ? "different" : isMissing ? "missing" : "";
  const product = currentProduct();
  const baseline = currentBaseline();
  const unit = field.unit ? ` ${field.unit}` : "";
  const disabled = mixed ? "disabled" : "";
  const key = escapeHTML(field.key);

  return `
    <article class="field-row ${rowClass}" id="field-${key}">
      <div class="field-meta">
        <span class="field-number">${String(index + 1).padStart(2, "0")}</span>
        <h3>${escapeHTML(field.label)}</h3>
        <code class="field-key">${key} · def ${escapeHTML(field.fieldDefinitionHash.slice(0, 8))}</code>
      </div>
      <div class="value-cell">
        <span class="value-label">${escapeHTML(product?.name || "产品")}</span>
        <span class="value-raw ${field.productRaw ? "" : "is-empty"}">${field.productRaw ? escapeHTML(field.productRaw) : "未提供"}</span>
        <span class="value-norm">NORM <b>${escapeHTML(field.productNormalized || "—")}${escapeHTML(field.productNormalized ? unit : "")}</b></span>
      </div>
      <div class="value-cell">
        <span class="value-label">${escapeHTML(baseline?.name || "基准")}</span>
        <span class="value-raw ${field.baselineRaw ? "" : "is-empty"}">${field.baselineRaw ? escapeHTML(field.baselineRaw) : "未提供"}</span>
        <span class="value-norm">NORM <b>${escapeHTML(field.baselineNormalized || "—")}${escapeHTML(field.baselineNormalized ? unit : "")}</b></span>
      </div>
      <div class="field-side">
        <span class="status-pill ${statusClass}">${escapeHTML(STATUS_LABELS[field.status] || field.status)}</span>
        <div class="row-actions">
          <button type="button" class="row-action" data-action="conflict" data-field="${key}" ${disabled}>记录冲突</button>
          <button type="button" class="row-action" data-action="conclusion" data-field="${key}" ${disabled}>人工结论</button>
        </div>
      </div>
      ${renderFieldContext(field)}
    </article>
  `;
}

function renderFieldContext(field) {
  const parts = [];
  if (field.candidate) {
    const candidate = field.candidate;
    parts.push(`
      <div class="candidate-note">
        <span class="severity">${escapeHTML(SEVERITY_LABELS[candidate.severity] || candidate.severity)}</span>
        <div>
          <strong>${escapeHTML(candidate.title)}</strong>
          <p>${escapeHTML(candidate.description)}</p>
          <small>建议：${escapeHTML(candidate.suggestion)}</small>
        </div>
      </div>
    `);
  }
  if (field.conflict?.state === "open") {
    parts.push(`
      <div class="conflict-note">
        <div>
          <strong>冲突描述</strong>
          <p>${escapeHTML(field.conflict.description)}</p>
        </div>
        <button type="button" data-action="resolve-conflict" data-id="${escapeHTML(field.conflict.id)}">标记已解决</button>
      </div>
    `);
  }
  if (field.conclusion) {
    const conclusion = field.conclusion;
    const expired = conclusion.state === "expired";
    const detail = expired ? conclusion.expiredReason : conclusion.note;
    parts.push(`
      <div class="conclusion-note ${expired ? "is-expired" : ""}">
        <div>
          <strong>${expired ? "人工结论已过期" : escapeHTML(VERDICT_LABELS[conclusion.verdict] || conclusion.verdict)}</strong>
          <p>${escapeHTML(detail || "—")}</p>
        </div>
      </div>
    `);
  }
  if (field.warnings?.length) {
    parts.push(`<div class="warning-note">${field.warnings.map(escapeHTML).join("<br>")}</div>`);
  }
  return parts.length ? `<div class="field-context">${parts.join("")}</div>` : "";
}

function renderHistory() {
  const restoredIDs = new Set();
  for (const event of state.bootstrap?.runtime?.events || []) {
    if (event.type === "rollback") {
      for (const id of event.restoredDiffIds || []) restoredIDs.add(id);
    }
  }

  $("#historyCount").textContent = String(state.history.length);
  $("#statSnapshots").textContent = String(state.history.length);
  if (!state.history.length) {
    $("#historyList").innerHTML = `<div class="history-empty">尚无差异快照。生成对比后会写入 diffs.json。</div>`;
    return;
  }

  const visible = state.history.slice(0, 8);
  $("#historyList").innerHTML = visible.map((snapshot) => {
    const differences = snapshot.fields.filter((field) => field.status !== "equal").length;
    const current = state.comparison?.snapshot?.id === snapshot.id || state.comparison?.id === snapshot.id;
    const restored = restoredIDs.has(snapshot.id);
    return `
      <button
        type="button"
        class="history-item ${current ? "is-current" : ""}"
        data-action="load-history"
        data-snapshot="${escapeHTML(snapshot.id)}"
        data-product="${escapeHTML(snapshot.context.productId)}"
        data-baseline="${escapeHTML(snapshot.context.baselineId)}"
        data-spec="${escapeHTML(snapshot.context.specVersionId)}"
      >
        <span class="history-top">
          <span>${escapeHTML(snapshot.specVersionLabel)} · ${escapeHTML(snapshot.productName)}</span>
          <time>${escapeHTML(formatDate(snapshot.createdAt))}</time>
        </span>
        <strong>${escapeHTML(snapshot.baselineName)}</strong>
        <span class="history-bottom">
          <span>${differences} diff / ${snapshot.fields.length} fields ${restored ? '<i class="restore-tag">RESTORED</i>' : ""}</span>
          <code>${escapeHTML(snapshot.id)}</code>
        </span>
      </button>
    `;
  }).join("") + (state.history.length > visible.length
    ? `<div class="history-empty">另有 ${state.history.length - visible.length} 条快照保留在 diffs.json。</div>`
    : "");
}

function selectedField(key) {
  return state.comparison?.fields.find((field) => field.key === key) || null;
}

function fieldContextHTML(field) {
  const baseline = currentBaseline();
  return `
    <strong>${escapeHTML(field.label)}</strong><br>
    产品说明：${escapeHTML(field.productRaw || "未提供")}<br>
    比较基准：${escapeHTML(field.baselineRaw || "未提供")} · ${escapeHTML(baseline?.name || "")}
  `;
}

function openConflictDialog(fieldKey) {
  const field = selectedField(fieldKey);
  if (!field || state.comparison?.status !== "comparable") return;
  $("#conflictForm").reset();
  $("#conflictFieldKey").value = field.key;
  $("#conflictContext").innerHTML = fieldContextHTML(field);
  $("#conflictDialog").showModal();
  setTimeout(() => $("#conflictDescription").focus(), 20);
}

function openConclusionDialog(fieldKey) {
  const field = selectedField(fieldKey);
  if (!field || state.comparison?.status !== "comparable") return;
  $("#conclusionForm").reset();
  $("#conclusionFieldKey").value = field.key;
  $("#conclusionContext").innerHTML = fieldContextHTML(field);
  if (field.conclusion?.state === "active") {
    $("#conclusionVerdict").value = field.conclusion.verdict;
    $("#conclusionNote").value = field.conclusion.note;
  }
  $("#conclusionDialog").showModal();
  setTimeout(() => $("#conclusionNote").focus(), 20);
}

async function submitConflict(event) {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  try {
    await api("/api/conflicts", {
      method: "POST",
      body: {
        productId: state.selected.productId,
        baselineId: state.selected.baselineId,
        specVersionId: state.selected.specId,
        fieldKey: form.get("fieldKey"),
        description: form.get("description"),
      },
    });
    $("#conflictDialog").close();
    showToast("冲突描述已写入 conflicts.json");
    await reloadAll();
  } catch (error) {
    showToast(error.message, true);
  }
}

async function submitConclusion(event) {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  try {
    await api("/api/conclusions", {
      method: "POST",
      body: {
        productId: state.selected.productId,
        baselineId: state.selected.baselineId,
        specVersionId: state.selected.specId,
        fieldKey: form.get("fieldKey"),
        verdict: form.get("verdict"),
        note: form.get("note"),
      },
    });
    $("#conclusionDialog").close();
    showToast("人工结论已写入 conclusions.json");
    await reloadAll();
  } catch (error) {
    showToast(error.message, true);
  }
}

async function resolveConflict(id) {
  try {
    await api(`/api/conflicts/${encodeURIComponent(id)}/resolve`, { method: "POST", body: {} });
    showToast("冲突已标记为解决");
    await reloadAll();
  } catch (error) {
    showToast(error.message, true);
  }
}

function openBaselineDialog() {
  const spec = currentSpec();
  const baseline = currentBaseline();
  if (!spec || !baseline) return;
  $("#baselineForm").dataset.baselineId = baseline.id;
  $("#baselineForm").dataset.specId = spec.id;
  $("#baselineFormFields").innerHTML = spec.fields.map((field) => {
    const value = baseline.values?.[field.key] ?? "";
    return `
      <div class="baseline-input">
        <label for="baseline-${escapeHTML(field.key)}">${escapeHTML(field.label)} <span>${escapeHTML(field.key)}${field.unit ? ` · ${escapeHTML(field.unit)}` : ""}</span></label>
        <input id="baseline-${escapeHTML(field.key)}" name="field:${escapeHTML(field.key)}" value="${escapeHTML(value)}" autocomplete="off">
      </div>
    `;
  }).join("");
  $("#baselineDialog").showModal();
}

async function submitBaseline(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const values = {};
  for (const [key, value] of formData.entries()) {
    if (key.startsWith("field:")) values[key.slice(6)] = value;
  }
  try {
    await api(`/api/baselines/${encodeURIComponent(form.dataset.baselineId)}`, {
      method: "PUT",
      body: {
        specVersionId: form.dataset.specId,
        values,
      },
    });
    $("#baselineDialog").close();
    showToast("人工基准已锁定并写入 baselines.json");
    await reloadAll();
  } catch (error) {
    showToast(error.message, true);
  }
}

async function regenerateBaseline() {
  const baseline = currentBaseline();
  const spec = currentSpec();
  if (!baseline || !spec) return;
  try {
    const result = await api(`/api/baselines/${encodeURIComponent(baseline.id)}/regenerate`, {
      method: "POST",
      body: { specVersionId: spec.id },
    });
    showToast(result.preserved ? result.message : `${result.message} · revision ${result.baseline.revision}`);
    await reloadAll();
  } catch (error) {
    showToast(error.message, true);
  }
}

async function moveSpec(direction) {
  const action = direction === "rollback" ? "rollback" : "update";
  const updateButton = $('[data-action="spec-update"]');
  const rollbackButton = $('[data-action="spec-rollback"]');
  updateButton.disabled = true;
  rollbackButton.disabled = true;
  try {
    const result = await api(`/api/specs/${action}`, { method: "POST", body: {} });
    let message = "";
    if (action === "update") {
      message = `已推进至 ${result.activeSpec.label} · ${result.event.affectedFields.length} 个字段变化 · ${result.event.expiredConclusionIds.length} 条结论过期`;
    } else {
      message = `已回滚至 ${result.activeSpec.label} · 恢复 ${result.event.restoredDiffIds.length} 个旧差异`;
    }
    showToast(message);
    await loadBootstrap({ resetSpec: true });
    await compare();
  } catch (error) {
    showToast(error.message, true);
    renderSpecTimeline();
  }
}

async function loadHistoricalSnapshot(button) {
  const productID = button.dataset.product;
  const baselineID = button.dataset.baseline;
  const specID = button.dataset.spec;
  const snapshotID = button.dataset.snapshot;
  if (!state.bootstrap.products.some((product) => product.id === productID)
    || !state.bootstrap.baselines.some((baseline) => baseline.id === baselineID)
    || !state.bootstrap.specs.some((spec) => spec.id === specID)) {
    showToast("该历史快照引用的产品、基准或规格已不存在", true);
    return;
  }
  state.selected.productId = productID;
  state.selected.baselineId = baselineID;
  state.selected.specId = specID;
  $("#productSelect").value = productID;
  $("#baselineSelect").value = baselineID;
  $("#specSelect").value = specID;
  renderBootstrap();
  await compare({ snapshotId: snapshotID });
  if (state.comparison?.id === snapshotID) {
    showToast(`已载入历史差异 ${snapshotID}`);
  }
}
