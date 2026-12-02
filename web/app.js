"use strict";

const $ = (id) => document.getElementById(id);

const EXAMPLES = [
  "华东地区，员工超过 500 人，最近 30 天未活跃的重点客户",
  "高价值客户，SaaS 或 金融行业，健康度低于 70",
  "负责人是周宁的流失风险客户，年度收入超过 500 万",
];

const state = {
  bootstrap: null,
  fields: [],
  tree: null,
  originalTree: null,
  interpretation: null,
  preview: null,
  ambiguities: [],
  selectedAmbiguity: {},
  busy: false,
  activeView: "composer",
  activeFilterID: null,
  detail: null,
  taskTimer: null,
  previewTimer: null,
};

class APIError extends Error {
  constructor(message, code, status) {
    super(message);
    this.name = "APIError";
    this.code = code;
    this.status = status;
  }
}

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindStaticEvents();
  try {
    await loadBootstrap();
    $("queryInput").value = EXAMPLES[0];
    await interpretQuery();
  } catch (error) {
    showToast("初始化失败", error.message, "error");
  }
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const detail = payload.error || {};
    throw new APIError(detail.message || "请求失败，请稍后重试", detail.code || "request_failed", response.status);
  }
  return payload;
}

async function loadBootstrap() {
  const data = await api("/api/bootstrap");
  state.bootstrap = data;
  state.fields = data.fields;
  $("viewerInitials").textContent = data.viewer.initials;
  $("viewerName").textContent = data.viewer.name;
  $("viewerRole").textContent = data.viewer.role;
  $("sourceRevision").textContent = `v${data.sourceRevision}`;
  $("savedCount").textContent = data.filters.length;
  $("savedRailCount").textContent = data.filters.length;
  $("drawerStateTitle").textContent = data.summary;
  $("drawerStateMeta").textContent = `资料版本 v${data.sourceRevision} · 权限版本 ${data.state.permissionVersion}`;
  renderExamples();
  renderSavedFilters();
  renderDemoControls();
}

function renderExamples() {
  const list = $("exampleList");
  list.querySelectorAll(".example-chip").forEach((node) => node.remove());
  EXAMPLES.forEach((example, index) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "example-chip";
    button.textContent = index === 0 ? "华东 · 500 人 · 30 天未活跃" : index === 1 ? "高价值 · SaaS / 金融" : "周宁 · 流失风险";
    button.addEventListener("click", () => {
      $("queryInput").value = example;
      interpretQuery();
    });
    list.appendChild(button);
  });
}

function bindStaticEvents() {
  $("interpretBtn").addEventListener("click", interpretQuery);
  $("queryInput").addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
      event.preventDefault();
      interpretQuery();
    }
  });
  document.querySelectorAll(".nav-tab").forEach((tab) => {
    tab.addEventListener("click", () => setView(tab.dataset.view));
  });
  $("newFilterBtn").addEventListener("click", () => setView("composer"));
  $("emptyCreateBtn").addEventListener("click", () => setView("composer"));
  $("addConditionBtn").addEventListener("click", () => addCondition(state.tree));
  $("addGroupBtn").addEventListener("click", () => addGroup(state.tree));
  $("resetTreeBtn").addEventListener("click", resetTree);
  $("confirmBtn").addEventListener("click", confirmExecution);
  $("editFilterBtn").addEventListener("click", editActiveFilter);
  $("rerunBtn").addEventListener("click", rerunActiveFilter);
  $("demoToggle").addEventListener("click", openDemo);
  $("drawerClose").addEventListener("click", closeDemo);
  $("drawerBackdrop").addEventListener("click", closeDemo);
  $("restorePermissionsBtn").addEventListener("click", restorePermissions);
  $("treeRoot").addEventListener("click", handleTreeClick);
  $("treeRoot").addEventListener("change", handleTreeChange);
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !$("demoDrawer").hidden) {
      closeDemo();
    }
  });
}

function setView(view) {
  state.activeView = view;
  document.querySelectorAll(".nav-tab").forEach((tab) => {
    tab.classList.toggle("is-active", tab.dataset.view === view);
  });
  $("composerView").hidden = view !== "composer";
  $("resultsView").hidden = view !== "results";
  if (view === "results") {
    renderSavedFilters();
    if (!state.activeFilterID && state.bootstrap?.filters?.length) {
      loadFilter(state.bootstrap.filters[0].id);
    }
  }
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function showToast(title, message, type = "info") {
  const toast = document.createElement("div");
  toast.className = `toast ${type === "error" ? "is-error" : type === "success" ? "is-success" : ""}`;
  toast.innerHTML = `
    <span class="toast-icon">${type === "error" ? "!" : type === "success" ? "✓" : "i"}</span>
    <div class="toast-copy"><strong>${escapeHTML(title)}</strong><p>${escapeHTML(message)}</p></div>
  `;
  $("toastStack").appendChild(toast);
  window.setTimeout(() => {
    toast.classList.add("is-leaving");
    window.setTimeout(() => toast.remove(), 220);
  }, 4200);
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function deepClone(value) {
  return value ? JSON.parse(JSON.stringify(value)) : value;
}

function formatNumber(value) {
  return new Intl.NumberFormat("zh-CN").format(Number(value) || 0);
}

function formatPercent(value) {
  return `${Number(value || 0).toFixed(1).replace(".0", "")}%`;
}

function formatDate(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

function fieldByKey(key) {
  return state.fields.find((field) => field.key === key);
}

function nodeByID(node, id) {
  if (!node) return null;
  if (node.id === id) return node;
  for (const child of node.children || []) {
    const found = nodeByID(child, id);
    if (found) return found;
  }
  return null;
}

function allConditions(node) {
  if (!node) return [];
  if (node.kind === "condition") return [node];
  return (node.children || []).flatMap(allConditions);
}

function createID(prefix) {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
}

async function interpretQuery() {
  if (state.busy) return;
  const query = $("queryInput").value.trim();
  if (!query) {
    showToast("缺少描述", "请先用一句自然语言描述要筛选的资料。", "error");
    $("queryInput").focus();
    return;
  }
  state.busy = true;
  setBusyButton($("interpretBtn"), true);
  try {
    const result = await api("/api/interpret", {
      method: "POST",
      body: JSON.stringify({ query }),
    });
    state.interpretation = result;
    state.tree = deepClone(result.tree);
    state.originalTree = deepClone(result.tree);
    state.ambiguities = result.ambiguities || [];
    state.selectedAmbiguity = {};
    for (const ambiguity of state.ambiguities) {
      state.selectedAmbiguity[ambiguity.id] = ambiguity.selectedId;
    }
    state.preview = {
      valid: (result.issues || []).length === 0,
      issues: result.issues || [],
      estimate: result.estimate,
      previewToken: result.previewToken,
      expiresAt: result.expiresAt,
      tree: deepClone(result.tree),
    };
    $("workbench").hidden = false;
    $("interpretSummary").textContent = result.interpretation;
    renderWorkbench(true);
    setView("composer");
    if (!state.preview.valid) {
      showToast("条件需要修正", result.issues[0]?.message || "请检查条件树。", "error");
    }
  } catch (error) {
    showToast("解析失败", error.message, "error");
  } finally {
    state.busy = false;
    setBusyButton($("interpretBtn"), false);
    updateConfirmState();
  }
}

function renderWorkbench(scrollIntoView = false) {
  renderTree();
  renderValidation();
  renderAmbiguities();
  renderEstimate();
  updateConfirmState();
  if (scrollIntoView) {
    window.setTimeout(() => $("workbench").scrollIntoView({ behavior: "smooth", block: "start" }), 60);
  }
}

function schedulePreview() {
  window.clearTimeout(state.previewTimer);
  state.previewTimer = window.setTimeout(syncPreview, 280);
}

let previewSequence = 0;

async function syncPreview() {
  if (!state.tree || state.busy) return;
  const sequence = ++previewSequence;
  try {
    const result = await api("/api/preview", {
      method: "POST",
      body: JSON.stringify({ tree: state.tree }),
    });
    if (sequence !== previewSequence) return;
    state.preview = result;
    if (result.valid && result.tree) {
      state.tree = result.tree;
    }
    renderWorkbench(false);
  } catch (error) {
    if (sequence !== previewSequence) return;
    state.preview = { valid: false, issues: [{ message: error.message }], estimate: null };
    renderWorkbench(false);
    showToast("预览失败", error.message, "error");
  }
}

function renderValidation() {
  const box = $("validationBox");
  const issues = state.preview?.issues || [];
  if (issues.length === 0) {
    box.hidden = true;
    box.innerHTML = "";
    return;
  }
  box.hidden = false;
  box.innerHTML = `
    <div>
      <strong>还有 ${issues.length} 处条件需要修正</strong>
      <span>${escapeHTML(issues[0].message)}</span>
    </div>
  `;
}

function renderEstimate() {
  const estimate = state.preview?.estimate;
  const valid = state.preview?.valid && estimate;
  $("estimateMatched").textContent = valid ? formatNumber(estimate.matched) : "—";
  $("estimateTotal").textContent = valid ? formatNumber(estimate.total) : "—";
  $("estimatePercent").textContent = valid ? `预计命中率 ${formatPercent(estimate.percent)}` : "预计命中率 —";
  $("estimateRevision").textContent = valid ? `资料版本 v${estimate.sourceRevision}` : "资料版本 —";
  $("scopeBar").style.width = valid ? `${Math.max(1, estimate.percent)}%` : "0%";
  renderBreakdown();
}

function renderBreakdown() {
  const container = $("conditionBreakdown");
  const estimate = state.preview?.estimate;
  if (!state.preview?.valid || !estimate) {
    container.innerHTML = `<div class="breakdown-item"><span>等待有效条件</span><span class="breakdown-mini-track"><i style="width:0"></i></span><strong>—</strong></div>`;
    return;
  }
  const maxTotal = Math.max(1, estimate.total);
  container.innerHTML = (estimate.conditionStats || []).map((stat) => {
    const node = nodeByID(state.tree, stat.nodeId);
    const field = node ? fieldByKey(node.field) : null;
    const label = field?.label || "未知字段";
    const width = Math.min(100, (stat.matched / maxTotal) * 100);
    return `
      <div class="breakdown-item">
        <span title="${escapeHTML(label)}">${escapeHTML(label)}</span>
        <span class="breakdown-mini-track"><i style="width:${width}%"></i></span>
        <strong>${formatNumber(stat.matched)}</strong>
      </div>
    `;
  }).join("");
}

function renderAmbiguities() {
  const section = $("ambiguitySection");
  if (!state.ambiguities.length) {
    section.hidden = true;
    return;
  }
  section.hidden = false;
  $("ambiguityList").innerHTML = state.ambiguities.map((ambiguity) => {
    const selected = state.selectedAmbiguity[ambiguity.id] || ambiguity.selectedId;
    return `
      <div class="ambiguity-item">
        <p class="ambiguity-explanation">${escapeHTML(ambiguity.explanation)}</p>
        <div class="ambiguity-options">
          ${ambiguity.options.map((option) => `
            <button type="button" class="ambiguity-option ${option.id === selected ? "is-selected" : ""}"
              data-ambiguity="${escapeHTML(ambiguity.id)}" data-option="${escapeHTML(option.id)}">
              <strong>${escapeHTML(option.label)}</strong>
              <small>${escapeHTML(option.description)}</small>
            </button>
          `).join("")}
        </div>
      </div>
    `;
  }).join("");
  $("ambiguityList").querySelectorAll(".ambiguity-option").forEach((button) => {
    button.addEventListener("click", () => selectAmbiguity(button.dataset.ambiguity, button.dataset.option));
  });
}

function selectAmbiguity(ambiguityID, optionID) {
  const ambiguity = state.ambiguities.find((item) => item.id === ambiguityID);
  const option = ambiguity?.options.find((item) => item.id === optionID);
  const node = ambiguity ? nodeByID(state.tree, ambiguity.nodeId) : null;
  if (!option || !node) return;
  state.selectedAmbiguity[ambiguityID] = optionID;
  node.field = option.field;
  node.operator = option.operator;
  node.value = option.value;
  renderWorkbench(false);
  schedulePreview();
}

function updateConfirmState() {
  const ready = Boolean(state.preview?.valid && state.preview?.previewToken && !state.busy);
  $("confirmBtn").disabled = !ready;
  $("scopeChecks").classList.toggle("is-invalid", !state.preview?.valid);
  if (ready) {
    $("confirmCaption").textContent = `预览已签认 · 资料版本 v${state.preview.estimate?.sourceRevision ?? "—"}`;
  } else if (state.preview && !state.preview.valid) {
    $("confirmCaption").textContent = "修正条件后才能确认执行";
  } else {
    $("confirmCaption").textContent = "确认条件后才会开始扫描";
  }
}

function setBusyButton(button, busy) {
  button.disabled = busy;
  button.classList.toggle("is-loading", busy);
  const label = button.querySelector("span");
  if (!label) return;
  if (!button.dataset.label) button.dataset.label = label.textContent;
  label.textContent = busy ? "正在解析…" : button.dataset.label;
}

const OPERATOR_LABELS = {
  eq: "等于",
  neq: "不等于",
  in: "属于任一",
  gt: "大于",
  gte: "大于等于",
  lt: "小于",
  lte: "小于等于",
};

function renderTree() {
  const root = $("treeRoot");
  root.innerHTML = "";
  if (!state.tree) return;
  const counter = { value: 0 };
  root.appendChild(renderGroupElement(state.tree, true, counter));
}

function renderGroupElement(node, isRoot, counter) {
  if (node.kind === "condition") {
    node = { id: createID("group"), kind: "group", logic: "AND", children: [node] };
  }
  const group = document.createElement("div");
  group.className = `tree-group${isRoot ? " tree-root-group" : ""}`;
  group.dataset.nodeId = node.id;

  const head = document.createElement("div");
  head.className = "tree-group-head";
  head.innerHTML = `
    <div class="group-title"><b>${node.logic}</b><span>${node.logic === "AND" ? "全部满足" : "任一满足"}</span></div>
    <div class="logic-seg" role="group" aria-label="条件组逻辑">
      <button type="button" class="logic-btn ${node.logic === "AND" ? "is-active" : ""}"
        data-action="set-logic" data-logic="AND" data-node-id="${node.id}">AND</button>
      <button type="button" class="logic-btn ${node.logic === "OR" ? "is-active" : ""}"
        data-action="set-logic" data-logic="OR" data-node-id="${node.id}">OR</button>
    </div>
    <div class="group-actions">
      <button class="mini-action" type="button" title="添加条件" aria-label="添加条件"
        data-action="add-child-condition" data-node-id="${node.id}">
        <svg viewBox="0 0 20 20"><path d="M10 4v12M4 10h12"></path></svg>
      </button>
      <button class="mini-action" type="button" title="添加分组" aria-label="添加分组"
        data-action="add-child-group" data-node-id="${node.id}">
        <svg viewBox="0 0 20 20"><path d="M4 5.5h12M4 10h12M4 14.5h7"></path></svg>
      </button>
      ${isRoot ? "" : `
        <button class="mini-action danger" type="button" title="删除分组" aria-label="删除分组"
          data-action="remove-group" data-node-id="${node.id}">
          <svg viewBox="0 0 20 20"><path d="M5 6h10M8 6V4h4v2M7 9v6M10 9v6M13 9v6M6 6l.6 10h6.8L14 6"></path></svg>
        </button>
      `}
    </div>
  `;
  group.appendChild(head);

  const children = document.createElement("div");
  children.className = "tree-children";
  if (!node.children || node.children.length === 0) {
    children.innerHTML = `<div class="saved-empty">这个分组还没有条件，点击右上角 + 添加。</div>`;
  } else {
    for (const child of node.children) {
      if (child.kind === "group") {
        children.appendChild(renderGroupElement(child, false, counter));
      } else {
        counter.value += 1;
        children.appendChild(renderConditionElement(child, counter.value));
      }
    }
  }
  group.appendChild(children);
  return group;
}

function renderConditionElement(node, index) {
  const condition = document.createElement("div");
  const issue = state.preview?.issues?.find((item) => item.nodeId === node.id);
  const stat = state.preview?.estimate?.conditionStats?.find((item) => item.nodeId === node.id);
  const field = fieldByKey(node.field);
  const fieldPermitted = !field || field.permitted !== false;
  let statusClass = "";
  if (stat?.status === "source_updated") statusClass = "is-stale";
  if (stat?.status === "permission_revoked" || stat?.status === "field_missing") statusClass = "is-denied";
  condition.className = `tree-condition${issue ? " has-error" : ""}`;
  condition.dataset.nodeId = node.id;

  const fieldOptions = state.fields.map((item) => {
    const disabled = item.permitted === false && item.key !== node.field;
    const lock = item.permitted === false ? " · 无权限" : "";
    return `<option value="${escapeHTML(item.key)}" ${item.key === node.field ? "selected" : ""} ${disabled ? "disabled" : ""}>
      ${escapeHTML(item.label + lock)}
    </option>`;
  }).join("");

  const operators = field?.operators || ["eq"];
  const operatorOptions = operators.map((operator) => `
    <option value="${operator}" ${operator === node.operator ? "selected" : ""}>
      ${escapeHTML(OPERATOR_LABELS[operator] || operator)}
    </option>
  `).join("");

  const valueHTML = valueEditorHTML(field, node);
  condition.innerHTML = `
    <span class="condition-index">${String(index).padStart(2, "0")}</span>
    <select data-role="field" aria-label="筛选字段">${fieldOptions}</select>
    <select data-role="operator" class="operator-select" aria-label="筛选算子">${operatorOptions}</select>
    <div class="value-control">${valueHTML}</div>
    <div class="condition-tail">
      <span class="condition-stat ${statusClass}" title="${stat ? `单条件命中 ${stat.matched}` : "等待预览"}">
        <i></i>${stat ? formatNumber(stat.matched) : "—"}
      </span>
      <button type="button" class="condition-remove" data-action="remove-condition" data-node-id="${node.id}"
        title="删除条件" aria-label="删除条件">
        <svg viewBox="0 0 20 20"><path d="M5 5l10 10M15 5 5 15"></path></svg>
      </button>
    </div>
    ${issue ? `<p class="condition-error">${escapeHTML(issue.message)}</p>` : ""}
    ${!fieldPermitted && !issue ? `<p class="condition-error">该字段当前无读取权限。</p>` : ""}
  `;
  return condition;
}

function valueEditorHTML(field, node) {
  if (!field) {
    return `<input type="text" data-role="value" value="${escapeHTML(node.value ?? "")}" aria-label="筛选值">`;
  }
  if (field.type === "number") {
    return `
      <input type="number" step="any" data-role="value" value="${escapeHTML(String(node.value ?? 0))}" aria-label="筛选值">
      <span class="condition-unit">${escapeHTML(field.unit || "")}</span>
    `;
  }
  if (field.type === "enum") {
    const selectedValues = Array.isArray(node.value) ? node.value.map(String) : [String(node.value ?? "")];
    if (node.operator === "in") {
      return `
        <select data-role="value" multiple aria-label="筛选值">
          ${(field.options || []).map((option) => `
            <option value="${escapeHTML(option)}" ${selectedValues.includes(option) ? "selected" : ""}>${escapeHTML(option)}</option>
          `).join("")}
        </select>
      `;
    }
    return `
      <select data-role="value" aria-label="筛选值">
        ${(field.options || []).map((option) => `
          <option value="${escapeHTML(option)}" ${String(node.value) === option ? "selected" : ""}>${escapeHTML(option)}</option>
        `).join("")}
      </select>
    `;
  }
  return `<input type="text" data-role="value" value="${escapeHTML(node.value ?? "")}" aria-label="筛选值">`;
}

function handleTreeClick(event) {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  const action = button.dataset.action;
  const nodeID = button.dataset.nodeId;
  if (action === "set-logic") {
    const node = nodeByID(state.tree, nodeID);
    if (node) node.logic = button.dataset.logic;
  } else if (action === "remove-condition" || action === "remove-group") {
    removeNode(nodeID);
  } else if (action === "add-child-condition") {
    const node = nodeByID(state.tree, nodeID);
    if (node) addCondition(node);
    return;
  } else if (action === "add-child-group") {
    const node = nodeByID(state.tree, nodeID);
    if (node) addGroup(node);
    return;
  }
  renderWorkbench(false);
  schedulePreview();
}

function handleTreeChange(event) {
  const control = event.target.closest("[data-role]");
  const conditionElement = event.target.closest(".tree-condition");
  if (!control || !conditionElement) return;
  const node = nodeByID(state.tree, conditionElement.dataset.nodeId);
  if (!node) return;
  const role = control.dataset.role;
  if (role === "field") {
    const field = fieldByKey(control.value);
    node.field = control.value;
    node.operator = field?.operators?.[0] || "eq";
    node.value = defaultValue(field, node.operator);
  } else if (role === "operator") {
    node.operator = control.value;
    const field = fieldByKey(node.field);
    if (node.operator === "in" && !Array.isArray(node.value)) {
      node.value = [node.value].filter(Boolean);
    } else if (node.operator !== "in" && Array.isArray(node.value)) {
      node.value = node.value[0] ?? defaultValue(field, node.operator);
    }
  } else if (role === "value") {
    const field = fieldByKey(node.field);
    if (control.multiple) {
      node.value = Array.from(control.selectedOptions).map((option) => option.value);
    } else if (field?.type === "number") {
      node.value = control.value === "" ? 0 : Number(control.value);
    } else {
      node.value = control.value;
    }
  }
  renderWorkbench(false);
  schedulePreview();
}

function defaultValue(field, operator) {
  if (!field) return "";
  if (field.type === "number") return 0;
  if (operator === "in") return field.options?.[0] ? [field.options[0]] : [];
  return field.options?.[0] || "";
}

function firstUsableField() {
  return state.fields.find((field) => field.permitted !== false) || state.fields[0];
}

function newCondition() {
  const field = firstUsableField();
  const operator = field?.operators?.[0] || "eq";
  return {
    id: createID("condition"),
    kind: "condition",
    field: field?.key || "status",
    operator,
    value: defaultValue(field, operator),
  };
}

function addCondition(parent) {
  if (!state.tree) {
    state.tree = { id: "root", kind: "group", logic: "AND", children: [] };
  }
  const target = parent?.kind === "group" ? parent : state.tree;
  if (target.kind !== "group") return;
  target.children = target.children || [];
  target.children.push(newCondition());
  renderWorkbench(false);
  schedulePreview();
}

function addGroup(parent) {
  if (!state.tree) {
    state.tree = { id: "root", kind: "group", logic: "AND", children: [] };
  }
  const target = parent?.kind === "group" ? parent : state.tree;
  if (target.kind !== "group") return;
  target.children = target.children || [];
  target.children.push({
    id: createID("group"),
    kind: "group",
    logic: "OR",
    children: [newCondition()],
  });
  renderWorkbench(false);
  schedulePreview();
}

function removeNode(nodeID) {
  const remove = (node) => {
    if (!node?.children) return false;
    const index = node.children.findIndex((child) => child.id === nodeID);
    if (index >= 0) {
      node.children.splice(index, 1);
      return true;
    }
    return node.children.some(remove);
  };
  remove(state.tree);
  renderWorkbench(false);
  schedulePreview();
}

function resetTree() {
  if (!state.originalTree) return;
  state.tree = deepClone(state.originalTree);
  state.selectedAmbiguity = {};
  for (const ambiguity of state.ambiguities) {
    state.selectedAmbiguity[ambiguity.id] = ambiguity.selectedId;
  }
  renderWorkbench(false);
  schedulePreview();
  showToast("已恢复", "条件树已恢复为本地 mock 的解释结果。", "success");
}

async function confirmExecution() {
  if (state.busy || !state.preview?.valid || !state.preview?.previewToken) return;
  state.busy = true;
  updateConfirmState();
  setBusyButton($("confirmBtn"), true);
  const buttonLabel = $("confirmBtn").querySelector("span");
  if (buttonLabel) buttonLabel.textContent = "正在创建任务…";
  try {
    const result = await api("/api/executions", {
      method: "POST",
      body: JSON.stringify({
        title: state.interpretation?.title || "",
        query: state.interpretation?.query || $("queryInput").value.trim(),
        tree: state.tree,
        previewToken: state.preview.previewToken,
      }),
    });
    state.activeFilterID = result.filter.id;
    state.detail = null;
    setView("results");
    showTaskBanner(result.task);
    $("emptyResult").hidden = true;
    $("resultContent").hidden = true;
    if (result.deduplicated) {
      showToast("已合并任务", "相同条件正在执行，本次复用了同一个任务。", "success");
    }
    pollTask(result.task.id);
  } catch (error) {
    if (error.code === "source_version_changed" || error.code === "preview_mismatch") {
      showToast("预览已过期", "资料或条件发生变化，正在重新计算预计范围。", "error");
      state.preview = null;
      await syncPreview();
    } else {
      showToast("执行失败", error.message, "error");
    }
  } finally {
    state.busy = false;
    setBusyButton($("confirmBtn"), false);
    if (buttonLabel) buttonLabel.textContent = "确认并执行";
    updateConfirmState();
  }
}

function showTaskBanner(task) {
  const banner = $("taskBanner");
  banner.hidden = false;
  banner.classList.toggle("is-failed", task.status === "failed");
  const failed = task.status === "failed";
  banner.innerHTML = `
    <span class="task-spinner">${failed ? "!" : ""}</span>
    <div class="task-banner-copy">
      <strong>${escapeHTML(failed ? "任务执行失败" : task.status === "succeeded" ? "快照已生成" : "正在执行筛选")}</strong>
      <small>${escapeHTML(task.message || task.stage || "准备中")}</small>
    </div>
    <div class="task-track"><i style="width:${Math.max(4, task.progress || 5)}%"></i></div>
  `;
}

async function pollTask(taskID) {
  window.clearTimeout(state.taskTimer);
  try {
    const task = await api(`/api/executions/${encodeURIComponent(taskID)}`);
    showTaskBanner(task);
    if (task.status === "succeeded") {
      await loadBootstrap();
      await loadFilter(task.filterId, { scroll: false });
      $("taskBanner").dataset.taskId = taskID;
      window.setTimeout(() => {
        if ($("taskBanner").dataset.taskId === taskID) $("taskBanner").hidden = true;
      }, 1100);
      return;
    }
    if (task.status === "failed") {
      await loadBootstrap();
      showToast("筛选失败", task.message || task.error || "请重新预览后执行。", "error");
      if (task.filterId) {
        state.activeFilterID = task.filterId;
        await loadFilter(task.filterId, { scroll: false });
      }
      return;
    }
    state.taskTimer = window.setTimeout(() => pollTask(taskID), 320);
  } catch (error) {
    state.taskTimer = window.setTimeout(() => pollTask(taskID), 900);
  }
}

function renderSavedFilters() {
  const filters = state.bootstrap?.filters || [];
  $("savedCount").textContent = filters.length;
  $("savedRailCount").textContent = filters.length;
  const list = $("savedFilterList");
  if (!filters.length) {
    list.innerHTML = `<div class="saved-empty">还没有保存的条件。<br>完成一次解析并确认执行后，会出现在这里。</div>`;
    return;
  }
  list.innerHTML = filters.map((filter) => `
    <button type="button" class="saved-item ${filter.id === state.activeFilterID ? "is-active" : ""}"
      data-filter-id="${escapeHTML(filter.id)}">
      <div class="saved-item-top">
        <strong title="${escapeHTML(filter.title)}">${escapeHTML(filter.title)}</strong>
        ${statusChip(filter.status)}
      </div>
      <p>${escapeHTML(filter.query || "无原始描述")}</p>
      <div class="saved-item-meta">
        <span><b>${formatNumber(filter.matchedCount)}</b> 命中 · ${formatDate(filter.updatedAt)}</span>
        ${filter.invalidConditionCount > 0 ? `<span>${filter.invalidConditionCount} 项失效</span>` : filter.recalculatedCount > 0 ? `<span>${filter.recalculatedCount} 项重算</span>` : ""}
      </div>
    </button>
  `).join("");
  list.querySelectorAll("[data-filter-id]").forEach((button) => {
    button.addEventListener("click", () => loadFilter(button.dataset.filterId));
  });
}

function statusChip(status) {
  const labels = {
    ready: "可执行",
    updated: "已增量更新",
    needs_attention: "需处理",
    running: "执行中",
  };
  return `<span class="status-chip ${escapeHTML(status)}"><i></i>${labels[status] || status}</span>`;
}

async function loadFilter(filterID, options = {}) {
  if (!filterID) return;
  try {
    const detail = await api(`/api/filters/${encodeURIComponent(filterID)}`);
    state.activeFilterID = filterID;
    state.detail = detail;
    renderSavedFilters();
    renderResultDetail(detail);
    if (options.scroll !== false) {
      window.scrollTo({ top: 0, behavior: "smooth" });
    }
  } catch (error) {
    showToast("无法打开结果", error.message, "error");
  }
}

function editActiveFilter() {
  if (!state.detail?.filter?.tree) return;
  const filter = state.detail.filter;
  state.tree = deepClone(filter.tree);
  state.originalTree = deepClone(filter.tree);
  state.ambiguities = [];
  state.selectedAmbiguity = {};
  state.interpretation = { title: filter.title, query: filter.query };
  state.preview = null;
  $("queryInput").value = filter.query;
  $("interpretSummary").textContent = "已从保存条件载入。修改后将重新签发预览，确认前不会覆盖原快照。";
  $("workbench").hidden = false;
  renderWorkbench(false);
  setView("composer");
  syncPreview();
}

async function rerunActiveFilter() {
  if (!state.activeFilterID) return;
  try {
    const result = await api(`/api/filters/${encodeURIComponent(state.activeFilterID)}/execute`, {
      method: "POST",
      body: "{}",
    });
    setView("results");
    showTaskBanner(result.task);
    if (result.deduplicated) {
      showToast("已合并任务", "相同条件正在执行，没有创建重复任务。", "success");
    }
    pollTask(result.task.id);
  } catch (error) {
    showToast("重新执行失败", error.message, "error");
  }
}

function renderResultDetail(detail) {
  const snapshot = detail?.snapshot;
  const filter = detail?.filter;
  if (!filter || !snapshot) {
    $("resultContent").hidden = true;
    $("emptyResult").hidden = false;
    $("emptyResult").querySelector("h2").textContent = filter?.status === "running" ? "任务正在执行" : "还没有结果快照";
    $("emptyResult").querySelector("p").textContent = filter?.status === "running"
      ? "任务完成后，条件与结果会固定为一份可追溯快照。"
      : "从左侧选择已执行的条件，或先创建一个新的自然语言筛选。";
    return;
  }

  $("emptyResult").hidden = true;
  $("resultContent").hidden = false;
  $("resultTitle").textContent = filter.title;
  $("resultQuery").textContent = filter.query ? `“${filter.query}”` : "无原始自然语言描述";
  $("resultBadges").innerHTML = `
    ${statusChip(filter.status)}
    <span class="status-chip ready"><i></i>资料 v${snapshot.sourceRevision}</span>
    <span class="status-chip ready"><i></i>${snapshot.invalidations?.length || 0} 条变更记录</span>
  `;

  $("metricMatched").textContent = formatNumber(snapshot.matchedCount);
  $("metricTotal").textContent = formatNumber(snapshot.totalCount);
  $("metricPercent").textContent = snapshot.totalCount
    ? formatPercent((snapshot.matchedCount / snapshot.totalCount) * 100)
    : "0%";
  $("metricConditions").textContent = String(allConditions(snapshot.tree).length);
  $("metricRevision").textContent = `v${snapshot.sourceRevision}`;
  $("metricSnapshotTime").textContent = formatDate(snapshot.updatedAt || snapshot.createdAt);

  renderInvalidations(filter, snapshot);
  renderResultTable(detail);
  $("hiddenFieldsNote").hidden = !(detail.hiddenFields || []).length;
  if ((detail.hiddenFields || []).length) {
    $("hiddenFieldsNote").textContent = `以下字段权限已撤销，结果中不返回其值：${detail.hiddenFields.join("、")}`;
  }

  $("snapshotID").textContent = snapshot.id;
  $("conditionHash").textContent = snapshot.conditionHash.slice(0, 16);
  $("runMeta").textContent = `保存于 ${formatDate(filter.createdAt)} · 已执行 ${filter.runCount} 次 · ${filter.status === "needs_attention" ? "部分条件失效" : "条件与快照已锁定"}`;
}

function renderInvalidations(filter, snapshot) {
  const panel = $("invalidationPanel");
  const invalidLeaves = snapshot.leafResults.filter((leaf) => leaf.status === "permission_revoked" || leaf.status === "field_missing");
  const recalculated = snapshot.recalculatedNodeIds || [];
  const changes = snapshot.invalidations || [];
  if (changes.length === 0 && recalculated.length === 0 && invalidLeaves.length === 0) {
    panel.hidden = true;
    return;
  }
  panel.hidden = false;
  panel.classList.toggle("is-danger", invalidLeaves.length > 0);
  $("invalidationTitle").textContent = invalidLeaves.length
    ? `${invalidLeaves.length} 个条件已失效`
    : "源资料已更新，结果已增量重算";
  $("invalidationDescription").textContent = invalidLeaves.length
    ? "相关字段权限已撤销，旧快照中的条件逐项标出；总结果仅使用仍有效条件重新组合。"
    : `旧快照失效条件已逐项重算，未受影响条件直接复用上次命中，共重算 ${recalculated.length} 项。`;
  $("recalcPill").textContent = invalidLeaves.length
    ? `失效 ${invalidLeaves.length} 项`
    : `重算 ${recalculated.length} 项`;

  $("invalidationList").innerHTML = changes.map((change) => {
    const denied = change.kind === "permission_revoked" || change.kind === "field_missing";
    const version = change.currentFieldVersion
      ? `v${change.previousFieldVersion} → v${change.currentFieldVersion}`
      : `v${change.previousFieldVersion} → 已下线`;
    return `
      <div class="invalidation-item ${denied ? "is-danger" : ""}">
        <span class="invalidation-item-icon">${denied ? "!" : "↻"}</span>
        <div class="invalidation-item-copy">
          <strong>${escapeHTML(fieldLabelForNode(snapshot.tree, change.nodeId))} · ${denied ? "条件失效" : "已重算"}</strong>
          <small>${escapeHTML(change.message)}</small>
        </div>
        <span class="invalidation-item-version">${escapeHTML(version)}</span>
      </div>
    `;
  }).join("") || `<div class="invalidation-item"><span class="invalidation-item-icon">↻</span><div class="invalidation-item-copy"><strong>条件状态已更新</strong><small>本次仅更新受影响条件。</small></div></div>`;

  $("conditionStatuses").innerHTML = snapshot.leafResults.map((leaf) => {
    const node = nodeByID(snapshot.tree, leaf.nodeId);
    const label = fieldByKey(node?.field)?.label || leaf.field || "未知条件";
    const statusClass = leaf.status === "source_updated"
      ? "is-updated"
      : leaf.status === "permission_revoked" || leaf.status === "field_missing"
        ? "is-denied"
        : "";
    const statusText = leaf.status === "source_updated"
      ? "已重算"
      : leaf.status === "permission_revoked"
        ? "权限失效"
        : leaf.status === "field_missing"
          ? "字段失效"
          : "有效";
    return `<span class="condition-status ${statusClass}" title="${escapeHTML(leaf.message || "")}">
      <i></i>${escapeHTML(label)} · ${statusText}
    </span>`;
  }).join("");
}

function fieldLabelForNode(tree, nodeID) {
  const node = nodeByID(tree, nodeID);
  return fieldByKey(node?.field)?.label || node?.field || "条件";
}

function renderResultTable(detail) {
  const columns = detail.columns || [];
  const records = detail.records || [];
  $("resultsHead").innerHTML = `<th>资料</th>${columns.map((field) => `<th>${escapeHTML(field.label)}</th>`).join("")}`;
  if (!records.length) {
    $("resultsBody").innerHTML = `<tr><td colspan="${columns.length + 1}" class="table-empty">当前有效条件没有命中资料。</td></tr>`;
  } else {
    $("resultsBody").innerHTML = records.map((record) => `
      <tr>
        <td>
          <div class="record-name">
            <span class="record-avatar">${escapeHTML((record.name || "?").slice(0, 1))}</span>
            <div>${escapeHTML(record.name)}
              <div class="record-id">${escapeHTML(record.id)}</div>
            </div>
          </div>
        </td>
        ${columns.map((field) => `<td>${formatCell(field, record[field.key])}</td>`).join("")}
      </tr>
    `).join("");
  }
  const snapshot = detail.snapshot;
  $("tableCaption").textContent = `基于资料 v${snapshot.sourceRevision} 的固定快照，共 ${snapshot.matchedCount} 份命中资料。`;
  $("snapshotTag").textContent = `SNAPSHOT · ${formatDate(snapshot.createdAt)}`;
}

function formatCell(field, value) {
  if (value === undefined || value === null) return "—";
  if (field.key === "employees") return `${formatNumber(value)} 人`;
  if (field.key === "revenue") return `¥${formatNumber(value)} 万`;
  if (field.key === "health") return `${escapeHTML(String(value))} 分`;
  if (field.key === "lastActiveDays") return `${escapeHTML(String(value))} 天前`;
  if (field.key === "status") {
    const cls = value === "流失风险" ? "risk" : value === "跟进中" ? "active" : "";
    return `<span class="status-word ${cls}">${escapeHTML(value)}</span>`;
  }
  return escapeHTML(String(value));
}

function renderDemoControls() {
  const controls = state.bootstrap?.demoControls || [];
  const sourceControls = controls.filter((control) => control.kind === "source");
  const permissionControls = controls.filter((control) => control.kind === "permission");

  $("sourceControls").innerHTML = sourceControls.map((control) => `
    <button type="button" class="demo-action" data-demo-kind="source" data-demo-id="${escapeHTML(control.id)}">
      <span class="demo-action-icon">
        <svg viewBox="0 0 20 20"><path d="M4 10a6 6 0 0 1 10.3-4.2M16 10a6 6 0 0 1-10.3 4.2M14.5 3v3.2h-3.2M5.5 17v-3.2h3.2"></path></svg>
      </span>
      <span class="demo-action-copy">
        <strong>${escapeHTML(control.label)}</strong>
        <small>${escapeHTML(control.description)}</small>
      </span>
      <span class="demo-action-tail">执行</span>
    </button>
  `).join("");

  $("permissionControls").innerHTML = permissionControls.map((control) => `
    <button type="button" class="demo-action" data-demo-kind="permission" data-demo-id="${escapeHTML(control.id)}"
      ${control.revoked ? "disabled" : ""}>
      <span class="demo-action-icon is-danger">
        <svg viewBox="0 0 20 20"><rect x="4.5" y="8.5" width="11" height="8" rx="2"></rect><path d="M7 8.5V6.8a3 3 0 0 1 6 0v1.7M9 12.2h2"></path></svg>
      </span>
      <span class="demo-action-copy">
        <strong>${escapeHTML(control.label)}</strong>
        <small>${escapeHTML(control.description)}</small>
      </span>
      <span class="demo-action-tail">${control.revoked ? "已撤销" : "撤销"}</span>
    </button>
  `).join("");

  document.querySelectorAll("[data-demo-kind]").forEach((button) => {
    button.addEventListener("click", () => runDemoAction(button));
  });
  $("restorePermissionsBtn").disabled = !(state.bootstrap?.state?.revokedPermissions || []).length;
}

function openDemo() {
  renderDemoControls();
  $("demoDrawer").hidden = false;
  document.body.style.overflow = "hidden";
  $("drawerClose").focus();
}

function closeDemo() {
  $("demoDrawer").hidden = true;
  document.body.style.overflow = "";
  $("demoToggle").focus();
}

async function runDemoAction(button) {
  if (button.disabled) return;
  const kind = button.dataset.demoKind;
  const control = (state.bootstrap?.demoControls || []).find((item) => item.id === button.dataset.demoId);
  if (!control) return;
  const allButtons = document.querySelectorAll("[data-demo-kind]");
  allButtons.forEach((item) => { item.disabled = true; });
  button.querySelector(".demo-action-tail").textContent = "执行中";
  try {
    let response;
    if (kind === "source") {
      response = await api("/api/demo/source-update", {
        method: "POST",
        body: JSON.stringify({ field: control.field }),
      });
    } else {
      response = await api("/api/demo/permission-revoke", {
        method: "POST",
        body: JSON.stringify({ permission: control.permission }),
      });
    }
    await refreshAfterMutation(response);
  } catch (error) {
    showToast("演示变更失败", error.message, "error");
    renderDemoControls();
  }
}

async function restorePermissions() {
  const button = $("restorePermissionsBtn");
  button.disabled = true;
  button.textContent = "正在恢复…";
  try {
    const response = await api("/api/demo/permission-restore", { method: "POST", body: "{}" });
    await refreshAfterMutation(response);
  } catch (error) {
    showToast("恢复失败", error.message, "error");
  } finally {
    button.textContent = "恢复全部演示权限";
    renderDemoControls();
  }
}

async function refreshAfterMutation(response) {
  await loadBootstrap();
  if (state.activeFilterID) {
    await loadFilter(state.activeFilterID, { scroll: false });
  }
  if (state.tree && state.interpretation) {
    await syncPreview();
  }
  const report = response.report || {};
  const affected = report.affectedFilters || 0;
  const recalculated = report.recalculatedConditions || 0;
  const detail = affected
    ? `影响 ${affected} 个已保存筛选，重算 ${recalculated} 个受影响条件。`
    : "当前没有已保存筛选使用该字段；草稿预览已同步更新。";
  showToast(response.message || "演示数据已更新", detail, "success");
}
