"use strict";

const state = {
  schema: null,
  draftId: "demo",
  actor: "",
  pageId: "",
  page: null,
  overview: null,
  fields: new Map(),
  dirty: new Set(),
  conflicts: new Map(),
  resolveBases: new Map(),
  candidates: [],
  busy: false,
  locked: false,
  approvalStatus: "draft",
};

const dom = {};

class ApiError extends Error {
  constructor(message, status, code, details) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

function cacheDom() {
  const ids = [
    "actor-input", "draft-chip", "progress-label", "page-nav", "rail-status",
    "rail-revision", "new-draft-button", "page-kicker", "page-title",
    "page-description", "save-state", "global-notice", "application-form",
    "form-fields", "form-empty", "previous-button", "save-button",
    "confirm-button", "next-button", "approval-pill", "approval-summary",
    "approval-detail", "failure-line", "simulate-failure", "submit-button",
    "source-version", "refresh-source-button", "source-events", "prefill-button",
    "candidate-list", "history-list", "snapshot-dialog", "snapshot-title",
    "snapshot-body", "toast",
  ];
  for (const id of ids) {
    dom[id] = document.getElementById(id);
  }
}

function createEl(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text !== undefined) element.textContent = text;
  return element;
}

function makeId() {
  if (window.crypto && window.crypto.randomUUID) {
    return window.crypto.randomUUID().replaceAll("-", "");
  }
  return `${Date.now()}${Math.random().toString(16).slice(2)}`;
}

function idempotencyKey() {
  const storageKey = `assistant.idem.${state.draftId}`;
  let key = localStorage.getItem(storageKey);
  if (!key) {
    key = `submit-${makeId()}`;
    localStorage.setItem(storageKey, key);
  }
  return key;
}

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
  let payload;
  try {
    payload = await response.json();
  } catch {
    throw new ApiError("服务返回了无法解析的响应", response.status, "bad_response");
  }
  if (!response.ok) {
    const error = payload && payload.error ? payload.error : {};
    throw new ApiError(
      error.message || "请求失败",
      response.status,
      error.code || "request_failed",
      error.details,
    );
  }
  return payload;
}

function showNotice(message, isError = false) {
  dom["global-notice"].textContent = message;
  dom["global-notice"].classList.toggle("error", isError);
  dom["global-notice"].classList.remove("hidden");
}

function hideNotice() {
  dom["global-notice"].classList.add("hidden");
}

let toastTimer = 0;
function toast(message, isError = false) {
  window.clearTimeout(toastTimer);
  dom.toast.textContent = message;
  dom.toast.classList.toggle("error", isError);
  dom.toast.classList.remove("hidden");
  toastTimer = window.setTimeout(() => dom.toast.classList.add("hidden"), 3800);
}

function setBusy(busy, label) {
  state.busy = busy;
  for (const button of document.querySelectorAll("button")) {
    button.disabled = busy;
  }
  if (label) dom["save-state"].textContent = label;
  if (!busy) {
    refreshSaveState();
    if (state.page) configureNavigation(state.page);
    applyLockState();
    updateSubmitButton();
  }
}

function setSaveState(text, kind = "") {
  dom["save-state"].textContent = text;
  dom["save-state"].classList.remove("dirty", "saved");
  if (kind) dom["save-state"].classList.add(kind);
}

function refreshSaveState() {
  if (state.dirty.size > 0) {
    setSaveState("有未保存修改", "dirty");
  } else {
    setSaveState("草稿已保存", "saved");
  }
}

function statusLabel(status) {
  return {
    draft: "草稿",
    submitting: "提交中",
    failed: "提交失败",
    pending_approval: "待审批",
    approved: "已通过",
    rejected: "已驳回",
    needs_attention: "待完善",
  }[status] || status || "未知";
}

function statusClass(status) {
  if (status === "pending_approval") return "pending";
  if (status === "approved") return "approved";
  if (status === "failed" || status === "rejected") return "failed";
  return "";
}

function valueText(value) {
  if (value === null || value === undefined || value === "") return "（空）";
  if (typeof value === "boolean") return value ? "是" : "否";
  return String(value);
}

function formatTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  }).format(date);
}

function pageStorageKey() {
  return `assistant.page.${state.draftId}`;
}

function writeUrl(pageId) {
  const url = new URL(window.location.href);
  url.searchParams.set("draft", state.draftId);
  url.searchParams.set("page", pageId);
  window.history.replaceState({}, "", url);
}

function renderNavigation() {
  dom["page-nav"].replaceChildren();
  for (const page of state.schema.pages) {
    const button = createEl("button", "step-item");
    button.type = "button";
    button.dataset.page = page.id;
    if (page.id === state.pageId) button.classList.add("active");
    const number = createEl("span", "step-number");
    const progress = state.overview?.pageProgress?.find((entry) => entry.id === page.id);
    const done = progress && progress.total > 0 && progress.confirmed === progress.total;
    number.textContent = done ? "✓" : String(state.schema.pages.indexOf(page) + 1);
    if (done && page.id !== state.pageId) button.classList.add("done");
    const copy = createEl("span");
    copy.append(
      createEl("span", "step-label", page.title),
      createEl("span", "step-count", progress ? `${progress.completed}/${progress.total} 项` : "未开始"),
    );
    button.append(number, copy);
    button.addEventListener("click", () => navigate(page.id));
    dom["page-nav"].append(button);
  }
  const overview = state.overview;
  dom["progress-label"].textContent = overview
    ? `${overview.completedFields} / ${overview.totalFields}`
    : "0 / 0";
}

function applyOverview(overview) {
  state.overview = overview;
  dom["rail-status"].textContent = statusLabel(overview.approval.status);
  dom["rail-revision"].textContent = `版本 ${overview.revision}`;
  renderNavigation();
  renderApproval(overview.approval);
}

function renderApproval(approval) {
  const status = approval?.status || "draft";
  state.approvalStatus = status;
  dom["approval-pill"].textContent = statusLabel(status);
  dom["approval-pill"].className = `status-pill ${statusClass(status)}`;
  if (approval?.failure) {
    dom["approval-summary"].textContent = approval.failure;
  } else if (status === "pending_approval") {
    dom["approval-summary"].textContent = "审批已创建。重试提交只会返回同一条审批。";
  } else if (status === "approved" || status === "rejected") {
    dom["approval-summary"].textContent = "审批状态已更新。";
  } else if (status === "failed") {
    dom["approval-summary"].textContent = "上次尝试失败，审批尚未创建，可直接重试。";
  } else {
    dom["approval-summary"].textContent = "逐页确认后即可提交。";
  }
  dom["approval-detail"].replaceChildren();
  if (approval?.approvalId) {
    dom["approval-detail"].append(createEl("p", "", `审批号：${approval.approvalId}`));
  }
  if (approval?.submittedAt) {
    dom["approval-detail"].append(createEl("p", "", `提交时间：${formatTime(approval.submittedAt)}`));
  }
  const lastAttempt = approval?.attempts?.slice(-1)[0];
  if (lastAttempt) {
    dom["approval-detail"].append(
      createEl("p", "", `最后尝试：${formatTime(lastAttempt.at)} · ${lastAttempt.outcome}`),
    );
  }
  const finalStatus = status === "pending_approval" || status === "approved" || status === "rejected";
  state.locked = finalStatus || status === "submitting";
  applyLockState();
  updateSubmitButton();
}

function applyLockState() {
  for (const control of dom["application-form"].querySelectorAll("input, select, textarea")) {
    control.disabled = state.locked;
  }
  for (const id of ["save-button", "confirm-button", "refresh-source-button", "prefill-button"]) {
    dom[id].disabled = state.busy || state.locked;
  }
}

function updateSubmitButton() {
  const status = state.approvalStatus || "draft";
  const finalStatus = status === "pending_approval" || status === "approved" || status === "rejected";
  dom["submit-button"].disabled = state.busy || finalStatus;
  dom["submit-button"].textContent = finalStatus ? "审批已创建" : "提交审批";
}

async function loadOverview() {
  const overview = await api(`/api/drafts/${encodeURIComponent(state.draftId)}`);
  applyOverview(overview);
}

async function loadPage(pageId, options = {}) {
  if (options.saveFirst && state.dirty.size > 0) {
    const saved = await saveCurrentPage({ silent: true });
    if (!saved) return;
  }
  hideNotice();
  setBusy(true, "正在读取草稿");
  try {
    const page = await api(
      `/api/drafts/${encodeURIComponent(state.draftId)}/pages/${encodeURIComponent(pageId)}?revealSensitive=1`,
    );
    state.pageId = pageId;
    state.page = page;
    state.fields = new Map(page.fields.map((field) => [field.key, field]));
    state.dirty.clear();
    state.conflicts.clear();
    state.resolveBases.clear();
    state.candidates = [];
    localStorage.setItem(pageStorageKey(), pageId);
    writeUrl(pageId);
    document.title = `${page.page.title} · 分步申请助手`;
    dom["page-kicker"].textContent = `第 ${page.pageNumber} 页 / 共 ${page.totalPages} 页`;
    dom["page-title"].textContent = page.page.title;
    dom["page-description"].textContent = page.page.description;
    dom["draft-chip"].textContent = `草稿 ${state.draftId}`;
    renderNavigation();
    renderFields();
    renderSource(page);
    renderApproval(page.approval);
    configureNavigation(page);
    await Promise.all([loadOverview(), loadHistory(), loadSourceVersions()]);
    refreshSaveState();
  } finally {
    setBusy(false);
  }
}

function configureNavigation(page) {
  dom["previous-button"].disabled = !page.previousPage;
  dom["next-button"].textContent = page.nextPage ? "保存并继续" : "保存本页";
  dom["next-button"].disabled = !page.nextPage;
}

async function navigate(pageId) {
  if (state.busy || !pageId || pageId === state.pageId) return;
  if (state.dirty.size > 0) {
    const saved = await saveCurrentPage({ silent: true });
    if (!saved) {
      toast("请先处理字段冲突再切换页面", true);
      return;
    }
  }
  await loadPage(pageId);
}

function bindStaticControls() {
  dom["actor-input"].addEventListener("input", () => {
    state.actor = dom["actor-input"].value.trim() || "匿名编辑者";
    localStorage.setItem("assistant.actor", state.actor);
  });
  dom["previous-button"].addEventListener("click", () => navigate(state.page?.previousPage));
  dom["next-button"].addEventListener("click", () => navigate(state.page?.nextPage));
  dom["save-button"].addEventListener("click", () => saveCurrentPage());
  dom["confirm-button"].addEventListener("click", confirmCurrentPage);
  dom["refresh-source-button"].addEventListener("click", refreshSource);
  dom["prefill-button"].addEventListener("click", loadPrefill);
  dom["submit-button"].addEventListener("click", submitApplication);
  dom["new-draft-button"].addEventListener("click", createNewDraft);
  dom["application-form"].addEventListener("submit", (event) => event.preventDefault());
  window.addEventListener("beforeunload", (event) => {
    if (state.dirty.size > 0) event.preventDefault();
  });
}

async function init() {
  cacheDom();
  bindStaticControls();
  state.actor = localStorage.getItem("assistant.actor") || `编辑者-${makeId().slice(0, 4)}`;
  dom["actor-input"].value = state.actor;
  localStorage.setItem("assistant.actor", state.actor);
  const params = new URLSearchParams(window.location.search);
  state.draftId = params.get("draft") || "demo";
  try {
    state.schema = await api("/api/schema");
    const savedPage = localStorage.getItem(pageStorageKey());
    const requestedPage = params.get("page") || savedPage;
    state.pageId = state.schema.pages.some((page) => page.id === requestedPage)
      ? requestedPage
      : state.schema.pages[0].id;
    await loadPage(state.pageId);
  } catch (error) {
    showNotice(error.message || "初始化失败", true);
    setSaveState("加载失败");
  }
}

init();

function renderFields() {
  dom["form-fields"].replaceChildren();
  const fields = state.page?.fields || [];
  dom["form-empty"].hidden = fields.length > 0;
  for (const field of fields) {
    const row = createEl("div", "field");
    row.id = `field-row-${field.key}`;
    if (field.type === "textarea" || field.type === "checkbox") {
      row.classList.add("span-2");
    }
    const head = createEl("div", "field-head");
    const label = createEl("label", "field-label");
    label.htmlFor = `field-${field.key}`;
    label.append(document.createTextNode(field.label));
    if (field.required) {
      label.append(createEl("span", "required-mark", "*"));
    }
    if (field.sensitive) {
      label.append(createEl("span", "field-badge", "敏感 · 仅本页"));
    }
    const confirmState = createEl("span", "confirm-state");
    confirmState.id = `confirm-${field.key}`;
    head.append(label, confirmState);
    row.append(head);

    if (field.type === "checkbox") {
      const checkboxRow = createEl("div", "checkbox-row");
      const input = createEl("input");
      input.type = "checkbox";
      input.id = `field-${field.key}`;
      input.name = field.key;
      input.checked = Boolean(field.value);
      input.addEventListener("change", () => markDirty(field.key));
      const copy = createEl("span", "checkbox-copy", field.help || "勾选以确认此项。");
      copy.htmlFor = input.id;
      checkboxRow.append(input, copy);
      row.append(checkboxRow);
    } else {
      let control;
      if (field.type === "textarea") {
        control = createEl("textarea", "textarea");
        control.value = field.value ?? "";
      } else if (field.type === "select") {
        control = createEl("select", "select");
        const empty = createEl("option", "", "请选择");
        empty.value = "";
        control.append(empty);
        for (const option of field.options || []) {
          const item = createEl("option", "", option.label);
          item.value = option.value;
          control.append(item);
        }
        control.value = field.value ?? "";
      } else {
        control = createEl("input", "input");
        const allowedTypes = ["text", "email", "tel", "date", "number"];
        control.type = allowedTypes.includes(field.type) ? field.type : "text";
        if (field.type === "number") control.step = "any";
        control.value = field.masked ? "" : (field.value ?? "");
        if (field.masked) control.placeholder = "重新载入当前页后显示";
      }
      control.id = `field-${field.key}`;
      control.name = field.key;
      control.addEventListener("input", () => markDirty(field.key));
      control.addEventListener("change", () => markDirty(field.key));
      row.append(control);
    }
    if (field.help && field.type !== "checkbox") {
      row.append(createEl("p", "field-help", field.help));
    }
    const conflictSlot = createEl("div");
    conflictSlot.id = `conflict-${field.key}`;
    row.append(conflictSlot);
    dom["form-fields"].append(row);
    updateFieldMeta(field.key);
    renderConflict(field.key);
  }
}

function getControl(key) {
  return document.getElementById(`field-${key}`);
}

function currentControlValue(key) {
  const field = state.fields.get(key);
  const control = getControl(key);
  if (!field || !control) return null;
  if (field.type === "checkbox") return control.checked;
  if (field.type === "number") {
    return control.value === "" ? null : control.value;
  }
  return control.value;
}

function valuesEqual(left, right) {
  if (left === null || left === undefined) return right === null || right === undefined || right === "";
  if (typeof left === "number") return Number(left) === Number(right);
  if (typeof left === "boolean") return Boolean(left) === Boolean(right);
  return String(left) === String(right ?? "");
}

function markDirty(key) {
  state.dirty.add(key);
  updateFieldMeta(key);
  refreshSaveState();
}

function updateFieldMeta(key) {
  const field = state.fields.get(key);
  const badge = document.getElementById(`confirm-${key}`);
  const row = document.getElementById(`field-row-${key}`);
  if (!field || !badge) return;
  const dirty = state.dirty.has(key);
  const conflict = state.conflicts.has(key);
  badge.textContent = dirty ? "待保存" : (field.confirmed ? "已确认" : "未确认");
  badge.classList.toggle("confirmed", !dirty && field.confirmed);
  if (row) row.classList.toggle("has-conflict", conflict || (dirty && field.conflicted));
}

function renderConflict(key) {
  const slot = document.getElementById(`conflict-${key}`);
  if (!slot) return;
  slot.replaceChildren();
  const conflict = state.conflicts.get(key);
  if (!conflict) return;
  const box = createEl("div", "conflict-box");
  box.append(createEl("strong", "", "其他编辑者已修改此字段"));
  box.append(createEl(
    "div",
    "",
    `${conflict.currentUpdatedBy || "另一位编辑者"} · ${formatTime(conflict.currentUpdatedAt)} · 字段版本 ${conflict.currentRevision}`,
  ));
  if (conflict.sensitive) {
    box.append(createEl("div", "", "敏感值已隐藏，仅显示冲突范围。"));
  } else {
    box.append(createEl("div", "", `服务器当前值：${valueText(conflict.currentValue)}`));
  }
  const actions = createEl("div", "conflict-actions");
  const keep = createEl("button", "mini-button", "保留我的修改");
  keep.type = "button";
  keep.addEventListener("click", () => resolveConflictWithMine(key));
  const useServer = createEl("button", "mini-button", conflict.sensitive ? "重新载入" : "采用服务器值");
  useServer.type = "button";
  useServer.addEventListener("click", () => resolveConflictWithServer(key));
  actions.append(keep, useServer);
  box.append(actions);
  slot.append(box);
}

async function resolveConflictWithMine(key) {
  const conflict = state.conflicts.get(key);
  if (!conflict) return;
  state.resolveBases.set(key, conflict.currentRevision);
  state.conflicts.delete(key);
  updateFieldMeta(key);
  renderConflict(key);
  const saved = await saveCurrentPage({ silent: true });
  if (saved) toast("已保留你的版本");
}

async function resolveConflictWithServer(key) {
  const conflict = state.conflicts.get(key);
  const field = state.fields.get(key);
  if (!conflict || !field) return;
  if (conflict.sensitive) {
    state.dirty.clear();
    state.conflicts.clear();
    await loadPage(state.pageId);
    toast("已重新载入当前页的服务器值");
    return;
  }
  const control = getControl(key);
  if (control) {
    if (field.type === "checkbox") control.checked = Boolean(conflict.currentValue);
    else control.value = conflict.currentValue ?? "";
  }
  field.revision = conflict.currentRevision;
  field.confirmed = false;
  state.conflicts.delete(key);
  state.dirty.delete(key);
  updateFieldMeta(key);
  renderConflict(key);
  refreshSaveState();
}

function reasonLabel(reason) {
  if (reason === "created") return "创建草稿";
  if (reason === "demo-seeded") return "演示资料初始化";
  if (reason === "source_refresh") return "来源资料更新";
  if (reason === "submit_started") return "开始提交";
  if (reason === "submit_failed") return "提交失败";
  if (reason === "submitted") return "审批已创建";
  if (reason?.startsWith("save_page:")) return `保存 ${reason.split(":")[1]}`;
  if (reason?.startsWith("confirm_page:")) return `确认 ${reason.split(":")[1]}`;
  if (reason?.startsWith("unconfirm_page:")) return `取消确认 ${reason.split(":")[1]}`;
  if (reason?.startsWith("approval_")) return "审批状态更新";
  return reason || "版本更新";
}

async function loadHistory() {
  try {
    const payload = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/history`);
    dom["history-list"].replaceChildren();
    if (!payload.versions.length) {
      dom["history-list"].append(createEl("li", "loading-line", "尚无版本快照"));
      return;
    }
    for (const entry of payload.versions.slice(0, 12)) {
      const button = createEl("button", "history-item");
      button.type = "button";
      const copy = createEl("span");
      copy.append(
        createEl("strong", "", `v${entry.version} · ${reasonLabel(entry.reason)}`),
        createEl("span", "tiny muted", `${formatTime(entry.createdAt)} · ${entry.actor}`),
      );
      button.append(copy, createEl("span", "mini-badge", statusLabel(entry.approvalStatus)));
      button.addEventListener("click", () => openSnapshot(entry.version));
      dom["history-list"].append(button);
    }
  } catch (error) {
    dom["history-list"].replaceChildren(createEl("li", "loading-line", error.message));
  }
}

async function openSnapshot(version) {
  try {
    const snapshot = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/history/${version}`);
    dom["snapshot-title"].textContent = `版本 ${snapshot.version} · ${reasonLabel(snapshot.reason)}`;
    dom["snapshot-body"].replaceChildren();
    for (const [key, field] of Object.entries(snapshot.fields)) {
      const item = createEl("div", "snapshot-field");
      item.append(
        createEl("span", "", `${field.label}${field.sensitive ? " · 敏感已脱敏" : ""}`),
        createEl("strong", "", valueText(field.value)),
      );
      item.dataset.key = key;
      dom["snapshot-body"].append(item);
    }
    dom["snapshot-dialog"].showModal();
  } catch (error) {
    toast(error.message, true);
  }
}

function renderSource(page) {
  dom["source-version"].textContent = `v${page.source.version || 0}`;
}

async function loadSourceVersions() {
  try {
    const payload = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/sources`);
    dom["source-events"].replaceChildren();
    for (const version of payload.versions.slice(-4).reverse()) {
      const item = createEl("li", "event-item");
      const changeKeys = Object.keys(version.changes || {});
      item.append(
        createEl("strong", "", `来源 v${version.version}`),
        createEl("div", "tiny muted", `${formatTime(version.createdAt)} · ${changeKeys.length} 个变化`),
      );
      dom["source-events"].append(item);
    }
  } catch (error) {
    dom["source-events"].replaceChildren(createEl("li", "loading-line", error.message));
  }
}

async function saveCurrentPage(options = {}) {
  if (state.busy) return false;
  if (state.locked) {
    toast("审批已创建，草稿已锁定", true);
    return false;
  }
  if (state.dirty.size === 0) {
    if (!options.silent) toast("当前没有需要保存的修改");
    return true;
  }
  const edits = {};
  const sentValues = new Map();
  for (const key of state.dirty) {
    const field = state.fields.get(key);
    if (!field) continue;
    const value = currentControlValue(key);
    edits[key] = {
      value,
      baseRevision: state.resolveBases.get(key) ?? field.revision,
    };
    sentValues.set(key, value);
  }
  if (Object.keys(edits).length === 0) {
    state.dirty.clear();
    refreshSaveState();
    return true;
  }
  setBusy(true, "正在保存草稿");
  try {
    const result = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/save`, {
      method: "POST",
      body: { page: state.pageId, actor: state.actor, fields: edits, confirm: {} },
    });
    if (state.page) state.page.revision = result.revision;
    for (const saved of result.savedFields || []) {
      const field = state.fields.get(saved.key);
      if (!field) continue;
      field.revision = saved.revision;
      field.confirmed = saved.confirmed;
      field.conflicted = false;
      state.resolveBases.delete(saved.key);
      if (valuesEqual(sentValues.get(saved.key), currentControlValue(saved.key))) {
        state.dirty.delete(saved.key);
      }
    }
    for (const conflict of result.conflicts || []) {
      state.conflicts.set(conflict.key, conflict);
      state.resolveBases.delete(conflict.key);
      const field = state.fields.get(conflict.key);
      if (field) field.conflicted = true;
    }
    for (const key of state.fields.keys()) {
      updateFieldMeta(key);
      renderConflict(key);
    }
    refreshSaveState();
    await Promise.all([loadOverview(), loadHistory()]);
    if ((result.conflicts || []).length > 0) {
      showNotice(
        `有 ${result.conflicts.length} 个字段发生并发冲突，其他字段已保存。请逐字段选择保留哪一版。`,
        true,
      );
      toast("保存完成，但存在字段冲突", true);
      return false;
    }
    if (!options.silent) toast("草稿已保存，已生成版本快照");
    return true;
  } catch (error) {
    showNotice(error.message, true);
    toast(error.message, true);
    return false;
  } finally {
    setBusy(false);
  }
}

async function confirmCurrentPage() {
  if (state.busy) return;
  if (state.locked) {
    toast("审批已创建，草稿已锁定", true);
    return;
  }
  if (state.dirty.size > 0) {
    const saved = await saveCurrentPage({ silent: true });
    if (!saved) {
      toast("请先处理字段冲突", true);
      return;
    }
  }
  const confirmed = window.confirm("确认本页所有字段？之后来源资料更新不会覆盖这些已确认值。");
  if (!confirmed) return;
  setBusy(true, "正在确认字段");
  try {
    const result = await api(
      `/api/drafts/${encodeURIComponent(state.draftId)}/pages/${encodeURIComponent(state.pageId)}/confirm`,
      { method: "POST", body: { actor: state.actor, confirmed: true } },
    );
    await loadPage(state.pageId);
    toast(`本页已确认 ${result.savedFields.length} 个字段`);
  } catch (error) {
    showNotice(error.message, true);
    toast(error.message, true);
  } finally {
    setBusy(false);
  }
}

async function refreshSource() {
  if (state.busy) return;
  if (state.locked) {
    toast("审批已创建，草稿已锁定", true);
    return;
  }
  if (state.dirty.size > 0) {
    const saved = await saveCurrentPage({ silent: true });
    if (!saved) {
      toast("请先处理字段冲突后再刷新来源", true);
      return;
    }
  }
  setBusy(true, "正在刷新本地资料");
  try {
    const result = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/sources/refresh`, {
      method: "POST",
      body: { actor: state.actor },
    });
    await loadPage(state.pageId);
    const updated = result.updatedFields || [];
    const skippedConfirmed = result.skippedConfirmed || [];
    const skipped = skippedConfirmed.map((field) => field.label).join("、");
    showNotice(
      `来源已更新到 v${result.sourceVersion}：重算 ${updated.length} 个未确认字段`
      + `，保留 ${skippedConfirmed.length} 个已确认字段${skipped ? `（${skipped}）` : ""}。`,
    );
    toast(`来源 v${result.sourceVersion} 已写入 JSON`);
  } catch (error) {
    showNotice(error.message, true);
    toast(error.message, true);
  } finally {
    setBusy(false);
  }
}

async function loadPrefill() {
  if (state.busy) return;
  if (state.locked) {
    toast("审批已创建，草稿已锁定", true);
    return;
  }
  setBusy(true, "正在生成预填候选");
  try {
    const result = await api(
      `/api/drafts/${encodeURIComponent(state.draftId)}/prefill`
      + `?page=${encodeURIComponent(state.pageId)}&revealSensitive=1`,
    );
    state.candidates = result.candidates;
    renderCandidates(result);
  } catch (error) {
    toast(error.message, true);
  } finally {
    setBusy(false);
  }
}

function renderCandidates(result) {
  dom["candidate-list"].replaceChildren();
  if (!result.candidates.length) {
    dom["candidate-list"].append(createEl("li", "loading-line", "没有可预填的候选。"));
    return;
  }
  for (const candidate of result.candidates) {
    const item = createEl("li", "candidate-item");
    item.append(
      createEl("strong", "", candidate.label),
      createEl("div", "candidate-value", candidate.masked ? "••••••••（敏感值）" : valueText(candidate.value)),
      createEl("div", "candidate-reason", `${candidate.reason} · 置信度 ${Math.round(candidate.confidence * 100)}%`),
    );
    const use = createEl("button", "mini-button", "采用候选");
    use.type = "button";
    use.addEventListener("click", () => useCandidate(candidate));
    item.append(use);
    dom["candidate-list"].append(item);
  }
}

function useCandidate(candidate) {
  if (state.locked) {
    toast("审批已创建，草稿已锁定", true);
    return;
  }
  const field = state.fields.get(candidate.fieldKey);
  const control = getControl(candidate.fieldKey);
  if (!field || !control || candidate.masked) {
    toast("敏感候选需要重新载入当前页后再采用", true);
    return;
  }
  if (field.type === "checkbox") control.checked = Boolean(candidate.value);
  else control.value = candidate.value ?? "";
  markDirty(candidate.fieldKey);
  toast(`已采用“${candidate.label}”的本地 mock 候选`);
}

function renderValidationIssues(issues) {
  dom["approval-detail"].replaceChildren();
  const heading = createEl("p", "", `需处理 ${issues.length} 项：`);
  dom["approval-detail"].append(heading);
  for (const issue of issues.slice(0, 8)) {
    dom["approval-detail"].append(
      createEl("p", "tiny", `· ${issue.label}：${issue.message}`),
    );
  }
}

async function submitApplication() {
  if (state.busy) return;
  if (state.dirty.size > 0) {
    const saved = await saveCurrentPage({ silent: true });
    if (!saved) {
      toast("请先处理字段冲突再提交", true);
      return;
    }
  }
  setBusy(true, "正在提交审批");
  try {
    const result = await api(`/api/drafts/${encodeURIComponent(state.draftId)}/submit`, {
      method: "POST",
      body: {
        actor: state.actor,
        idempotencyKey: idempotencyKey(),
        simulateFailure: dom["simulate-failure"].checked,
      },
    });
    renderApproval(result.approval);
    dom["simulate-failure"].checked = false;
    await Promise.all([loadOverview(), loadHistory()]);
    toast(result.message || "审批已创建");
  } catch (error) {
    if (error.status === 422 && error.details?.validation) {
      renderValidationIssues(error.details.validation);
      showNotice("资料尚未补全或确认，提交未开始。", true);
      toast("请先完成必填与确认项", true);
    } else if (error.status === 503 && error.details?.approval) {
      renderApproval(error.details.approval);
      await loadOverview();
      showNotice(error.message + " 幂等键已保留，可直接再次提交。", true);
      toast(error.message, true);
    } else {
      showNotice(error.message, true);
      toast(error.message, true);
    }
  } finally {
    setBusy(false);
  }
}

async function createNewDraft() {
  if (state.busy) return;
  const accepted = window.confirm("创建一个新的空白申请草稿？当前演示草稿仍会保留。");
  if (!accepted) return;
  setBusy(true, "正在创建申请");
  try {
    const result = await api("/api/drafts", {
      method: "POST",
      body: { applicant: "新申请人", actor: state.actor, seed: true },
    });
    state.draftId = result.draftId;
    state.pageId = state.schema.pages[0].id;
    localStorage.removeItem(`assistant.idem.${state.draftId}`);
    writeUrl(state.pageId);
    await loadPage(state.pageId);
    toast("新申请已创建");
  } catch (error) {
    showNotice(error.message, true);
    toast(error.message, true);
  } finally {
    setBusy(false);
  }
}
