(() => {
  "use strict";

  const STATUS_LABELS = {
    needs_review: "待确认",
    conflict: "有冲突",
    confirmed: "已确认",
    withdrawn: "已撤回",
  };
  const STATUS_CLASS = {
    needs_review: "review",
    conflict: "conflict",
    confirmed: "confirmed",
    withdrawn: "",
  };
  const FIELD_LABELS = {
    title: "标题",
    component: "业务模块",
    severity: "严重程度",
    frequency: "出现频率",
    environment: "环境",
    description: "缺陷描述",
    steps: "复现步骤",
    expected: "预期结果",
    actual: "实际结果",
    impactScope: "影响范围",
  };
  const FIELD_ORDER = Object.keys(FIELD_LABELS);
  const REASON_LABELS = {
    intake: "首次接收邮件",
    intake_duplicate: "合并重复邮件",
    supplement: "补充缺失字段",
    mock_enrich: "重新生成 mock 建议",
    evidence_added: "添加附件证据",
    source_withdrawn: "撤回来源",
  };

  const state = {
    reports: [],
    stats: null,
    selected: null,
    detail: null,
    loading: false,
    searchTimer: null,
  };
  const el = {
    stats: document.querySelector("#stats"),
    list: document.querySelector("#report-list"),
    detail: document.querySelector("#detail"),
    search: document.querySelector("#search"),
    status: document.querySelector("#status-filter"),
    refresh: document.querySelector("#refresh-list"),
    actor: document.querySelector("#actor"),
    intakeDialog: document.querySelector("#intake-dialog"),
    intakeForm: document.querySelector("#intake-form"),
    intakePreview: document.querySelector("#intake-preview"),
    editDialog: document.querySelector("#edit-dialog"),
    editForm: document.querySelector("#edit-form"),
    messageDialog: document.querySelector("#message-dialog"),
    messageTitle: document.querySelector("#message-title"),
    messageBody: document.querySelector("#message-body"),
    toast: document.querySelector("#toast"),
  };
  let toastTimer = 0;

  const escapeHTML = (value) =>
    String(value ?? "").replace(/[&<>"']/g, (char) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    }[char]));

  const fmtDate = (value) => {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
    }).format(date);
  };

  const fmtSize = (size) => {
    if (!size) return "—";
    if (size < 1024) return `${size} B`;
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
    return `${(size / 1024 / 1024).toFixed(1)} MB`;
  };

  const statusBadge = (status, extra = "") =>
    `<span class="badge ${STATUS_CLASS[status] || ""} ${extra}">${escapeHTML(STATUS_LABELS[status] || status)}</span>`;

  const reasonLabel = (reason) => {
    if (!reason) return "变更";
    if (REASON_LABELS[reason]) return REASON_LABELS[reason];
    if (reason.startsWith("review:")) return `逐项确认：${reason.slice(7)}`;
    if (reason.startsWith("resolve_conflict:")) return `解决冲突：${reason.slice(17)}`;
    return reason;
  };

  const getActor = () => (el.actor.value || "reviewer").trim().slice(0, 40) || "reviewer";
  const openDialog = (dialog) => {
    if (typeof dialog.showModal === "function") dialog.showModal();
    else dialog.setAttribute("open", "");
  };
  const closeDialog = (dialog) => {
    if (typeof dialog.close === "function") dialog.close();
    else dialog.removeAttribute("open");
  };

  function toast(message, isError = false) {
    window.clearTimeout(toastTimer);
    el.toast.textContent = message;
    el.toast.classList.toggle("error", isError);
    el.toast.classList.add("show");
    toastTimer = window.setTimeout(() => el.toast.classList.remove("show"), 3200);
  }

  async function request(path, options = {}) {
    const init = { ...options, headers: { ...(options.headers || {}) } };
    if (init.body && typeof init.body !== "string") {
      init.headers["content-type"] = "application/json";
      init.body = JSON.stringify(init.body);
    }
    const response = await fetch(path, init);
    const text = await response.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = { error: text }; }
    if (!response.ok) {
      const error = new Error(data?.error || `请求失败 (${response.status})`);
      error.status = response.status;
      error.code = data?.code;
      throw error;
    }
    return data;
  }
  const api = {
    get: (path) => request(path),
    post: (path, body) => request(path, { method: "POST", body }),
  };

  function renderStats(stats) {
    if (!stats) { el.stats.innerHTML = ""; return; }
    const cards = [
      ["报告", stats.reports],
      ["待确认", stats.needsReview],
      ["重复合并", stats.duplicates],
      ["开放冲突", stats.openConflicts],
      ["已确认", stats.confirmed],
      ["版本", stats.versions],
    ];
    el.stats.innerHTML = cards.map(([label, value]) =>
      `<div class="stat"><b>${Number(value) || 0}</b><span>${label}</span></div>`).join("");
  }

  function renderList() {
    if (!state.reports.length) {
      el.list.innerHTML = '<p class="hint">没有匹配的报告。可以投递一封模拟邮件。</p>';
      return;
    }
    el.list.innerHTML = state.reports.map((report) => {
      const badges = [
        statusBadge(report.status),
        report.duplicate ? `<span class="badge">重复 ×${report.activeSources}</span>` : "",
        report.openConflicts ? `<span class="badge conflict">冲突 ${report.openConflicts}</span>` : "",
        report.pendingSuggestions ? `<span class="badge review">建议 ${report.pendingSuggestions}</span>` : "",
      ].join("");
      return `
        <button type="button" class="report-item ${state.selected === report.id ? "active" : ""}" data-report-id="${escapeHTML(report.id)}">
          <span class="report-title">${escapeHTML(report.title || "（无标题）")}</span>
          <span class="badges">${badges}</span>
          <span class="report-meta">${escapeHTML(report.component || "未分类")} · v${report.version} · ${fmtDate(report.updatedAt)}</span>
        </button>`;
    }).join("");
  }

  async function loadList() {
    const params = new URLSearchParams();
    const query = el.search.value.trim();
    if (query) params.set("q", query);
    if (el.status.value) params.set("status", el.status.value);
    const data = await api.get(`/api/reports?${params.toString()}`);
    state.reports = data.reports || [];
    state.stats = data.stats;
    renderStats(state.stats);
    renderList();
  }

  async function loadDetail(reportId) {
    state.loading = true;
    state.detail = null;
    el.detail.innerHTML = '<div class="empty-state"><p>正在加载报告…</p></div>';
    try {
      state.detail = await api.get(`/api/reports/${encodeURIComponent(reportId)}`);
      renderDetail();
    } catch (error) {
      state.selected = null;
      el.detail.innerHTML = `<div class="empty-state"><h2>无法加载报告</h2><p>${escapeHTML(error.message)}</p></div>`;
    } finally {
      state.loading = false;
    }
  }

  async function refreshAll() {
    try {
      await loadList();
      if (state.selected && !state.reports.some((item) => item.id === state.selected)) {
        state.selected = state.reports[0]?.id || null;
      }
      if (!state.selected && state.reports.length) state.selected = state.reports[0].id;
      if (state.selected) await loadDetail(state.selected);
      else {
        el.detail.innerHTML = '<div class="empty-state"><h2>选择一份报告开始复核</h2><p>系统会合并重复邮件、标记字段冲突，并给出本地 mock 补全建议。</p></div>';
      }
    } catch (error) {
      toast(error.message, true);
    }
  }

  function showMessage(title, html) {
    el.messageTitle.textContent = title;
    el.messageBody.innerHTML = html;
    openDialog(el.messageDialog);
  }

  async function runMutation(action, successMessage) {
    try {
      const result = await action();
      if (successMessage) toast(successMessage);
      await refreshAll();
      return result;
    } catch (error) {
      toast(error.message || "操作失败", true);
      return null;
    }
  }

  async function review(field, decisionAction, extra = {}) {
    if (!state.selected) return;
    const actor = getActor();
    const decision = { field, action: decisionAction, ...extra };
    return runMutation(
      () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/review`, { actor, decisions: [decision] }),
      `已${decisionAction === "accept" ? "接受建议" : decisionAction === "lock" ? "锁定字段" : "更新字段"}`,
    );
  }

  window.addEventListener("DOMContentLoaded", () => {
    const storedActor = localStorage.getItem("defect-review-actor");
    if (storedActor) el.actor.value = storedActor;
    el.actor.addEventListener("change", () => localStorage.setItem("defect-review-actor", getActor()));
    el.refresh.addEventListener("click", () => refreshAll());
    el.search.addEventListener("input", () => {
      window.clearTimeout(state.searchTimer);
      state.searchTimer = window.setTimeout(async () => {
        try { await loadList(); } catch (error) { toast(error.message, true); }
      }, 220);
    });
    el.status.addEventListener("change", () => loadList().catch((error) => toast(error.message, true)));
    el.list.addEventListener("click", (event) => {
      const button = event.target.closest("[data-report-id]");
      if (!button) return;
      state.selected = button.dataset.reportId;
      renderList();
      loadDetail(state.selected);
    });
    document.querySelector("#open-intake").addEventListener("click", () => {
      el.intakePreview.hidden = true;
      openDialog(el.intakeDialog);
    });
    document.querySelectorAll("[data-close-dialog]").forEach((button) => {
      button.addEventListener("click", () => closeDialog(button.closest("dialog")));
    });
    bindIntake();
    bindEdit();
    bindDetail();
    refreshAll();
  });

  function bindIntake() {
    el.intakeForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      const form = new FormData(el.intakeForm);
      let fields = {};
      const rawFields = String(form.get("fields") || "").trim();
      if (rawFields) {
        try { fields = JSON.parse(rawFields); }
        catch { toast("结构化字段不是合法 JSON", true); return; }
      }
      const payload = {
        from: String(form.get("from") || "").trim(),
        subject: String(form.get("subject") || "").trim(),
        body: String(form.get("body") || "").trim(),
        fields,
      };
      try {
        const result = await api.post("/api/intake", payload);
        closeDialog(el.intakeDialog);
        el.intakeForm.reset();
        const bits = [
          result.created ? "已创建新报告。" : `已合并到重复报告（${result.strategy === "similarity" ? "相似度" : "匹配键"} ${(result.matchScore * 100).toFixed(0)}%）。`,
          result.mergedFields?.length ? `合并缺项：${result.mergedFields.map((name) => FIELD_LABELS[name] || name).join("、")}。` : "",
          result.conflicts?.length ? `产生 ${result.conflicts.length} 个字段冲突，请在报告内处理。` : "",
        ].filter(Boolean).join(" ");
        toast(bits);
        state.selected = result.reportId;
        await refreshAll();
      } catch (error) {
        toast(error.message, true);
      }
    });
    document.querySelector("#preview-intake").addEventListener("click", async () => {
      const form = new FormData(el.intakeForm);
      let fields = {};
      const rawFields = String(form.get("fields") || "").trim();
      if (rawFields) {
        try { fields = JSON.parse(rawFields); }
        catch { toast("结构化字段不是合法 JSON", true); return; }
      }
      try {
        const result = await api.post("/api/preview", {
          title: String(form.get("subject") || ""),
          description: String(form.get("body") || ""),
          fields,
        });
        const candidates = result.candidates || [];
        el.intakePreview.hidden = false;
        el.intakePreview.innerHTML = `
          <p><b>服务端匹配键</b> <code>${escapeHTML(result.matchKey)}</code></p>
          <p class="hint">${candidates.length ? `可能重复 ${candidates.length} 份：${candidates.map((item) => `${escapeHTML(item.title)} (${(item.score * 100).toFixed(0)}%)`).join("；")}` : "当前没有相似报告，将创建新报告。"}</p>
          <p class="hint">mock 将补全 ${Object.keys(result.suggestions || {}).length} 个缺项。</p>`;
      } catch (error) {
        toast(error.message, true);
      }
    });
  }

  function bindEdit() {
    el.editForm.addEventListener("submit", async (event) => {
      event.preventDefault();
      const field = document.querySelector("#edit-field").value;
      const value = document.querySelector("#edit-value").value.trim();
      if (!value) { toast("字段值不能为空", true); return; }
      const result = await review(field, "edit", {
        value,
        lock: document.querySelector("#edit-lock").checked,
      });
      if (result) closeDialog(el.editDialog);
    });
  }

  function openEdit(field) {
    if (!state.detail) return;
    const current = state.detail.report.fields[field]?.value || "";
    document.querySelector("#edit-field").value = field;
    document.querySelector("#edit-field-label").textContent = FIELD_LABELS[field] || field;
    document.querySelector("#edit-value").value = current;
    document.querySelector("#edit-lock").checked = Boolean(state.detail.report.fields[field]?.locked);
    openDialog(el.editDialog);
    document.querySelector("#edit-value").focus();
  }

  function sourceLabel(source) {
    if (!source) return "未知来源";
    if (source.startsWith("email")) return "邮件";
    if (source.startsWith("mock")) return "mock 建议";
    if (source.startsWith("manual")) return "人工录入";
    if (source.startsWith("supplement")) return "多人补充";
    if (source.startsWith("conflict")) return "冲突解析";
    return source;
  }

  function renderFields(report) {
    return `<div class="field-list">${FIELD_ORDER.map((name) => {
      const field = report.fields[name] || {};
      const value = field.value || "";
      const suggestion = field.suggestion;
      const pending = suggestion && suggestion.status === "pending";
      const badges = [
        field.locked ? '<span class="badge locked">已锁定</span>' : "",
        value && field.confirmed ? '<span class="badge confirmed">已确认</span>' : "",
        value && !field.confirmed ? '<span class="badge review">待确认</span>' : "",
        !value ? '<span class="badge conflict">缺失</span>' : "",
      ].join("");
      const suggestionHTML = pending ? `
        <div class="suggestion">
          <div class="badges"><span class="badge">mock 建议</span><span class="badge">${Math.round((suggestion.confidence || 0) * 100)}%</span></div>
          <p>${escapeHTML(suggestion.value)}</p>
          <p class="hint">${escapeHTML(suggestion.reason || "")}</p>
          <div class="actions">
            <button type="button" class="small" data-action="accept" data-field="${name}">接受</button>
            <button type="button" class="small" data-action="accept" data-field="${name}" data-lock="true">接受并锁定</button>
            <button type="button" class="small ghost" data-action="reject" data-field="${name}">拒绝</button>
          </div>
        </div>` : "";
      const source = field.source ? `<span class="hint">来源：${sourceLabel(field.source)}</span>` : "";
      return `
        <article class="field-card">
          <div class="field-head">
            <span class="field-name">${FIELD_LABELS[name]}</span>
            <span class="badges">${badges}</span>
          </div>
          <p class="field-value ${value ? "" : "empty"}">${value ? escapeHTML(value) : "尚未填写"}</p>
          ${source}
          ${suggestionHTML}
          <div class="actions">
            <button type="button" class="small ghost" data-action="edit" data-field="${name}" ${field.locked ? "disabled" : ""}>编辑</button>
            ${value && !field.confirmed ? `<button type="button" class="small ghost" data-action="confirm" data-field="${name}">确认</button>` : ""}
            ${value && !field.locked ? `<button type="button" class="small ghost" data-action="lock" data-field="${name}">锁定</button>` : ""}
            ${field.locked ? `<button type="button" class="small ghost" data-action="unlock" data-field="${name}">解锁</button>` : ""}
            ${value && !field.locked ? `<button type="button" class="small ghost" data-action="clear" data-field="${name}">清空</button>` : ""}
          </div>
        </article>`;
    }).join("")}</div>`;
  }

  function renderConflicts(report) {
    const conflicts = (report.conflicts || []).filter((item) => item.status === "open");
    if (!conflicts.length) return '<p class="hint">没有开放字段冲突。服务端只合并缺项，差异会在这里显示。</p>';
    return `<div class="field-list">${conflicts.map((conflict) => `
      <article class="conflict-card">
        <div class="field-head">
          <strong>${FIELD_LABELS[conflict.field] || conflict.field}</strong>
          <span class="badges">
            <span class="badge conflict">${conflict.kind === "locked_field" ? "锁定字段被尝试覆盖" : "不同补充值"}</span>
          </span>
        </div>
        <div class="conflict-values">
          <div class="value-box"><div class="hint">当前值 · ${sourceLabel(conflict.existingSource)}</div><p>${escapeHTML(conflict.existingValue || "（空）")}</p></div>
          <div class="value-box"><div class="hint">补充值 · ${sourceLabel(conflict.incomingSource)}</div><p>${escapeHTML(conflict.incomingValue || "（空）")}</p></div>
        </div>
        <p class="hint">${escapeHTML(conflict.note || "")} · ${fmtDate(conflict.createdAt)}</p>
        <div class="actions">
          <button type="button" class="small ghost" data-action="conflict-keep" data-conflict-id="${escapeHTML(conflict.id)}">保留现有</button>
          <button type="button" class="small" data-action="conflict-use" data-conflict-id="${escapeHTML(conflict.id)}">采用补充</button>
          <button type="button" class="small ghost" data-action="conflict-manual" data-conflict-id="${escapeHTML(conflict.id)}">手工填写</button>
        </div>
      </article>`).join("")}</div>`;
  }

  function renderSources(report, withdrawals) {
    const role = { email: "邮件", supplement: "多人补充" };
    const sources = (report.sources || []).map((source) => `
      <article class="source-item ${source.withdrawn ? "withdrawn" : ""}">
        <div class="field-head">
          <strong>${escapeHTML(source.from || "未知发件人")}</strong>
          <span class="badges">
            <span class="badge">${role[source.kind] || source.kind || "来源"}</span>
            ${source.duplicateScore ? `<span class="badge">重复 ${Math.round(source.duplicateScore * 100)}%</span>` : ""}
            ${source.withdrawn ? '<span class="badge conflict">已撤回</span>' : ""}
          </span>
        </div>
        <p>${escapeHTML(source.subject || "（无主题）")}</p>
        <p class="hint">${fmtDate(source.receivedAt)}${source.withdrawn ? ` · 撤回原因：${escapeHTML(source.withdrawalReason || "未填写")}` : ""}</p>
        ${source.body ? `<details><summary class="hint">查看原文</summary><p class="field-value">${escapeHTML(source.body)}</p></details>` : ""}
        ${!source.withdrawn ? `<div class="actions"><button type="button" class="small ghost" data-action="withdraw-source" data-source-id="${escapeHTML(source.id)}">撤回此来源</button></div>` : ""}
      </article>`).join("");
    const withdrawalHTML = (withdrawals || []).length ? `
      <div class="section">
        <h3>撤回记录</h3>
        <div class="version-list">${withdrawals.map((item) => `
          <div class="version-item">
            <div class="field-head"><strong>${escapeHTML(item.sourceSubject || item.sourceId)}</strong><span class="hint">${fmtDate(item.createdAt)}</span></div>
            <p class="hint">${escapeHTML(item.actor)}：${escapeHTML(item.reason || "未填写原因")}</p>
            ${item.clearedFields?.length ? `<p class="hint">清除字段：${item.clearedFields.map((name) => FIELD_LABELS[name] || name).join("、")}</p>` : ""}
            ${item.protectedFields?.length ? `<p class="hint">锁定保留：${item.protectedFields.map((name) => FIELD_LABELS[name] || name).join("、")}</p>` : ""}
          </div>`).join("")}</div>
      </div>` : "";
    return `<div class="source-list">${sources || '<p class="hint">没有来源。</p>'}</div>${withdrawalHTML}`;
  }

  function renderEvidence(items) {
    const list = (items || []).map((item) => `
      <article class="evidence-item">
        <div class="field-head">
          <strong>${escapeHTML(item.name)}</strong>
          <span class="hint">${fmtSize(item.size)} · ${fmtDate(item.createdAt)}</span>
        </div>
        ${item.note ? `<p>${escapeHTML(item.note)}</p>` : ""}
        <p class="hint">${escapeHTML(item.addedBy || "")}${item.sha256 ? ` · sha256 ${escapeHTML(item.sha256.slice(0, 12))}…` : ""}</p>
        <div class="actions">
          ${item.storedPath ? `<a class="button-link small" href="/api/evidence/${encodeURIComponent(item.id)}/download">下载附件</a>` : ""}
          ${item.url ? `<a class="button-link small" href="${escapeHTML(item.url)}" target="_blank" rel="noopener noreferrer">打开链接</a>` : ""}
        </div>
      </article>`).join("");
    return `
      <div class="evidence-list">${list || '<p class="hint">暂无附件证据。</p>'}</div>
      <form id="evidence-form" class="inline-form spaced">
        <div class="form-grid">
          <input name="name" placeholder="证据名称（选文件时自动填写）">
          <input name="note" placeholder="说明，例如：控制台 504 截图">
        </div>
        <input name="url" type="url" placeholder="外部证据链接（可选）">
        <input name="file" type="file">
        <div><button type="submit" class="small">添加附件证据</button></div>
        <p class="hint">附件内容以 base64 上传，由 Go 服务写入 attachments 目录；元数据写入 evidence.json。</p>
      </form>`;
  }

  function renderVersions(versions) {
    const items = (versions || []).slice(0, 10).map((version) => `
      <div class="version-item">
        <div class="field-head">
          <span><b>v${version.number}</b> · ${escapeHTML(reasonLabel(version.reason))}</span>
          <span class="hint">${escapeHTML(version.actor || "")} · ${fmtDate(version.createdAt)}</span>
        </div>
        <div class="actions"><button type="button" class="small ghost" data-action="version" data-version-id="${escapeHTML(version.id)}">查看 JSON 快照</button></div>
      </div>`).join("");
    return `<div class="version-list">${items || '<p class="hint">暂无版本记录。</p>'}</div>`;
  }

  function renderDetail() {
    if (!state.detail) return;
    const report = state.detail.report;
    const fields = report.fields || {};
    const populated = FIELD_ORDER.filter((name) => fields[name]?.value).length;
    const confirmed = FIELD_ORDER.filter((name) => fields[name]?.value && fields[name]?.confirmed).length;
    const missingRequired = ["title", "description", "component", "severity", "impactScope"].filter((name) => !fields[name]?.value).length;
    const locked = FIELD_ORDER.filter((name) => fields[name]?.locked).length;
    const impact = fields.impactScope || {};
    const openConflicts = (report.conflicts || []).filter((item) => item.status === "open").length;
    const fallbackTitle = (report.sources || []).find((item) => !item.withdrawn)?.subject;
    const title = fields.title?.value || fallbackTitle || "（无标题）";
    el.detail.innerHTML = `
      <div class="detail-head">
        <div>
          <div class="badges">
            ${statusBadge(report.status)}
            ${report.sources?.length > 1 ? `<span class="badge">重复合并 ×${report.sources.filter((item) => !item.withdrawn).length}</span>` : ""}
            <span class="badge">v${report.version}</span>
            ${locked ? `<span class="badge locked">锁定 ${locked}</span>` : ""}
          </div>
          <h2>${escapeHTML(title)}</h2>
          <div class="keyline">匹配键 ${escapeHTML(report.matchKey)} · 依据 ${escapeHTML(report.matchBasis)} · ${escapeHTML(report.id)}</div>
        </div>
        <div class="actions">
          <button type="button" class="small ghost" data-action="regenerate">重新生成 mock 建议</button>
          <a class="button-link small" href="/api/reports/${encodeURIComponent(report.id)}/export">导出复核 JSON</a>
        </div>
      </div>
      <div class="summary-grid section">
        <div class="summary-card impact-card">
          <span class="hint">影响范围</span>
          <p class="${impact.value ? "" : "field-value empty"}">${escapeHTML(impact.value || impact.suggestion?.value || "尚未确认影响范围")}</p>
          ${!impact.value && impact.suggestion?.status === "pending" ? '<span class="badge review">mock 建议待确认</span>' : ""}
        </div>
        <div class="summary-card"><span class="hint">确认进度</span><p><b>${confirmed}</b> / ${populated || 0} 个已填字段</p><span class="hint">${missingRequired ? `还缺 ${missingRequired} 个必填项` : "必填项已齐"}</span></div>
        <div class="summary-card"><span class="hint">来源与冲突</span><p><b>${report.sources?.filter((item) => !item.withdrawn).length || 0}</b> 个有效来源</p><span class="hint">${openConflicts ? `${openConflicts} 个开放冲突待处理` : "没有开放冲突"}</span></div>
      </div>
      <section class="section">
        <h3>逐项确认</h3>
        ${renderFields(report)}
      </section>
      <section class="section">
        <h3>字段冲突 ${openConflicts ? `<span class="badge conflict">${openConflicts}</span>` : ""}</h3>
        ${renderConflicts(report)}
      </section>
      <div class="grid-2">
        <section class="section">
          <h3>附件证据</h3>
          ${renderEvidence(state.detail.evidence)}
        </section>
        <section class="section">
          <h3>多人补充</h3>
          <form id="supplement-form" class="inline-form">
            <select name="field">${FIELD_ORDER.map((name) => `<option value="${name}">${FIELD_LABELS[name]}</option>`).join("")}</select>
            <input name="value" placeholder="要补充的值" required>
            <input name="subject" placeholder="补充说明（可选）">
            <div><button type="submit" class="small">提交补充</button></div>
            <p class="hint">并发提交会串行合并：只填充空字段，不同值会保留为冲突。</p>
          </form>
        </section>
      </div>
      <section class="section">
        <h3>邮件来源</h3>
        ${renderSources(report, state.detail.withdrawals)}
      </section>
      <section class="section">
        <h3>版本记录</h3>
        ${renderVersions(state.detail.versions)}
      </section>`;
  }

  function bindDetail() {
    el.detail.addEventListener("click", async (event) => {
      const button = event.target.closest("[data-action]");
      if (!button || button.disabled) return;
      const action = button.dataset.action;
      const field = button.dataset.field;
      if (action === "accept") {
        await review(field, "accept", button.dataset.lock === "true" ? { lock: true } : {});
      } else if (action === "reject") {
        await review(field, "reject");
      } else if (action === "confirm") {
        await review(field, "confirm");
      } else if (action === "lock") {
        await review(field, "lock");
      } else if (action === "unlock") {
        await review(field, "unlock");
      } else if (action === "clear") {
        if (!window.confirm(`确定清空“${FIELD_LABELS[field] || field}”？`)) return;
        await review(field, "clear");
      } else if (action === "edit") {
        openEdit(field);
      } else if (action === "regenerate") {
        await runMutation(
          () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/enrich`, { actor: getActor() }),
          "mock 建议已重新生成",
        );
      } else if (action.startsWith("conflict-")) {
        await resolveConflict(action, button.dataset.conflictId);
      } else if (action === "withdraw-source") {
        await withdrawSource(button.dataset.sourceId);
      } else if (action === "version") {
        await showVersion(button.dataset.versionId);
      }
    });

    el.detail.addEventListener("submit", async (event) => {
      event.preventDefault();
      if (event.target.id === "supplement-form") {
        const form = new FormData(event.target);
        const field = String(form.get("field") || "");
        const value = String(form.get("value") || "").trim();
        if (!value) { toast("补充值不能为空", true); return; }
        await runMutation(
          () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/supplements`, {
            actor: getActor(),
            from: getActor(),
            subject: String(form.get("subject") || `人工补充：${FIELD_LABELS[field] || field}`),
            fields: { [field]: value },
          }),
          "补充已提交；若有差异会显示为冲突",
        );
      } else if (event.target.id === "evidence-form") {
        await addEvidence(event.target);
      }
    });
  }

  async function resolveConflict(action, conflictId) {
    let payload = { actor: getActor() };
    if (action === "conflict-keep") payload.action = "keep";
    else if (action === "conflict-use") payload.action = "use_incoming";
    else {
      const value = window.prompt("输入最终确认的字段值");
      if (!value || !value.trim()) return;
      payload = { actor: getActor(), action: "manual", value: value.trim() };
    }
    await runMutation(
      () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/conflicts/${encodeURIComponent(conflictId)}/resolve`, payload),
      "冲突已解决",
    );
  }

  async function withdrawSource(sourceId) {
    if (!window.confirm("撤回后，该来源提供的未锁定字段会被清空，操作会写入撤回记录。继续？")) return;
    const reason = window.prompt("撤回原因", "来源方要求撤回");
    if (reason === null) return;
    await runMutation(
      () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/sources/${encodeURIComponent(sourceId)}/withdraw`, {
        actor: getActor(),
        reason: reason.trim() || "未填写原因",
      }),
      "来源已撤回",
    );
  }

  async function showVersion(versionId) {
    try {
      const version = await api.get(`/api/versions/${encodeURIComponent(versionId)}`);
      showMessage(
        `版本 v${version.number} · ${reasonLabel(version.reason)}`,
        `<p class="hint">${escapeHTML(version.actor)} · ${fmtDate(version.createdAt)}</p><pre>${escapeHTML(JSON.stringify(version.snapshot, null, 2))}</pre>`,
      );
    } catch (error) {
      toast(error.message, true);
    }
  }

  function fileToBase64(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result || ""));
      reader.onerror = () => reject(new Error("读取文件失败"));
      reader.readAsDataURL(file);
    });
  }

  async function addEvidence(form) {
    const data = new FormData(form);
    const file = data.get("file");
    const payload = {
      name: String(data.get("name") || "").trim(),
      note: String(data.get("note") || "").trim(),
      url: String(data.get("url") || "").trim(),
      addedBy: getActor(),
    };
    if (file instanceof File && file.size > 0) {
      if (file.size > 10 * 1024 * 1024) { toast("附件不能超过 10 MB", true); return; }
      payload.name = payload.name || file.name;
      payload.contentType = file.type;
      payload.data = await fileToBase64(file);
    }
    if (!payload.name && !payload.note && !payload.url) {
      toast("请填写证据名称、说明或选择文件", true);
      return;
    }
    await runMutation(
      () => api.post(`/api/reports/${encodeURIComponent(state.selected)}/evidence`, payload),
      "附件证据已写入 JSON 记录",
    );
  }
})();
