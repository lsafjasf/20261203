(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

  const state = {
    session: null,
    traces: [],
    overview: null,
    selectedTraceId: "",
    selectedSpanId: "",
    detail: null,
    anomaly: null,
    validation: null,
    access: null,
    activeView: "traces",
    activeTab: "detail",
    filters: { q: "", status: "all" },
  };

  const viewMeta = {
    traces: ["调用链", "调用链观测", "检查模型调用链、失败 Span 与脱敏关联。"],
    failures: ["异常 Span", "异常 Span", "失败 Span 与哈希关联由本地 JSON 文件持久化。"],
    validation: ["脱敏校验", "脱敏校验", "由本地 mock 扫描已入库字段，确保没有明文敏感数据。"],
    access: ["访问策略", "访问策略", "配置异常排查人员可以查看的字段白名单。"],
  };

  const labels = {
    ok: "成功",
    failed: "失败",
    running: "运行中",
    chain: "编排",
    llm: "模型",
    tool: "工具",
    retrieval: "检索",
    api_key: "密钥",
    personal_data: "个人数据",
    tool_credential: "工具凭证",
  };

  const escapeHTML = (value) =>
    String(value ?? "").replace(/[&<>"']/g, (char) => ({
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;",
    }[char]));

  function formatMasked(value) {
    return escapeHTML(value).replace(
      /\[REDACTED:(api_key|personal_data|tool_credential):([0-9a-f]{12})\]/g,
      '<span class="redaction-token" data-kind="$1">[REDACTED:$1:$2]</span>',
    );
  }

  function formatJSON(value) {
    if (value === undefined || value === null) return "—";
    try {
      return formatMasked(JSON.stringify(value, null, 2));
    } catch {
      return escapeHTML(String(value));
    }
  }

  function statusPill(status) {
    const key = status || "unknown";
    return `<span class="status-pill ${escapeHTML(key)}">${escapeHTML(labels[key] || key)}</span>`;
  }

  function fmtDuration(ms) {
    if (typeof ms !== "number") return "—";
    if (ms < 1000) return `${ms} ms`;
    return `${(ms / 1000).toFixed(2)} s`;
  }

  function fmtTime(value) {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    }).format(date);
  }

  function fmtRelative(value) {
    if (!value) return "—";
    const delta = Date.now() - new Date(value).getTime();
    if (!Number.isFinite(delta)) return "—";
    const minutes = Math.max(0, Math.floor(delta / 60000));
    if (minutes < 1) return "刚刚";
    if (minutes < 60) return `${minutes} 分钟前`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours} 小时前`;
    return `${Math.floor(hours / 24)} 天前`;
  }

  function maskedCount(value) {
    return (String(value || "").match(/\[REDACTED:/g) || []).length;
  }

  function fieldLabel(path) {
    const field = (state.session?.all_fields || []).find((item) => item.path === path);
    return field?.label || path;
  }

  function hasField(path) {
    return (state.session?.allowed_fields || []).includes(path);
  }

  async function api(path, options = {}) {
    const request = {
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", ...(options.headers || {}) },
      ...options,
    };
    if (request.body && typeof request.body !== "string") {
      request.body = JSON.stringify(request.body);
    }
    const response = await fetch(path, request);
    const text = await response.text();
    let data = {};
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = { message: text };
      }
    }
    if (!response.ok) {
      if (response.status === 401 && path !== "/api/login") {
        state.session = null;
        showLogin();
      }
      const error = new Error(data.message || `请求失败 (${response.status})`);
      error.status = response.status;
      error.code = data.error;
      error.data = data;
      throw error;
    }
    return data;
  }

  function toast(title, message = "", type = "ok") {
    const region = $("#toast-region");
    const node = document.createElement("div");
    node.className = `toast ${type === "error" ? "error" : ""}`;
    node.innerHTML = `<strong>${escapeHTML(title)}</strong>${message ? escapeHTML(message) : ""}`;
    region.appendChild(node);
    window.setTimeout(() => node.remove(), 4200);
  }

  function showLogin() {
    $("#dashboard-view").classList.add("is-hidden");
    $("#login-view").classList.remove("is-hidden");
    $("#login-error").textContent = "";
    window.setTimeout(() => $("#login-user").focus(), 80);
  }

  function showDashboard() {
    $("#login-view").classList.add("is-hidden");
    $("#dashboard-view").classList.remove("is-hidden");
  }

  function applySession(session) {
    state.session = session;
    const admin = session.user.role === "admin";
    $("#user-name").textContent = session.user.username;
    $("#user-role").textContent = admin ? "管理员 · 全部字段" : "异常排查员 · 白名单";
    $("#user-avatar").textContent = admin ? "管" : "调";
    $$(".admin-only").forEach((node) => node.classList.toggle("is-hidden", !admin));
    if (!admin && state.activeView === "access") {
      switchView("traces");
    }
    renderMasking();
  }

  function renderMasking() {
    const banner = $("#masking-banner");
    const masking = state.session?.masking || { ready: true };
    if (masking.ready) {
      banner.classList.add("is-hidden");
      $("#masking-status-copy").textContent = "脱敏策略运行正常，链路写入已启用。";
      return;
    }
    const admin = state.session?.user?.role === "admin";
    const detail = admin && masking.error ? `：${masking.error}` : "。请联系管理员检查规则配置。";
    banner.classList.remove("is-hidden");
    banner.innerHTML = `<strong>脱敏策略配置错误</strong>，链路写入已暂停${escapeHTML(detail)} 修复后请重新加载脱敏策略。`;
    $("#masking-status-copy").textContent = "脱敏策略不可用，所有链路摄取已停止。";
  }

  async function login(username, password) {
    const button = $("#login-form button[type=submit]");
    button.disabled = true;
    $("#login-error").textContent = "";
    try {
      const session = await api("/api/login", { method: "POST", body: { username, password } });
      applySession(session);
      showDashboard();
      await loadDashboard();
    } catch (error) {
      $("#login-error").textContent = error.message;
    } finally {
      button.disabled = false;
    }
  }

  async function logout() {
    try {
      await api("/api/logout", { method: "POST", body: {} });
    } catch {
      // Session is local and can still be cleared in the browser.
    }
    state.session = null;
    state.traces = [];
    state.detail = null;
    state.selectedTraceId = "";
    state.selectedSpanId = "";
    state.access = null;
    showLogin();
  }

  async function loadDashboard() {
    try {
      const [overview, traceData] = await Promise.all([
        api("/api/overview"),
        api("/api/traces"),
      ]);
      state.overview = overview;
      state.traces = traceData.traces || [];
      if (overview.allowed_fields) state.session.allowed_fields = overview.allowed_fields;
      renderStats(overview);
      renderTraceList();
      $("#failure-count").textContent = String(overview.stats?.failed_spans || 0);
      if (!state.selectedTraceId && state.traces.length) {
        await selectTrace(state.traces[0].id);
      }
    } catch (error) {
      toast("加载失败", error.message, "error");
    }
  }

  function switchView(view) {
    if (!viewMeta[view]) return;
    if (view === "access" && state.session?.user?.role !== "admin") return;
    state.activeView = view;
    $$(".nav-item").forEach((item) => item.classList.toggle("active", item.dataset.view === view));
    $$(".view").forEach((node) => node.classList.add("is-hidden"));
    $(`#view-${view}`).classList.remove("is-hidden");
    const meta = viewMeta[view];
    $("#breadcrumb-current").textContent = meta[0];
    $("#page-title").textContent = meta[1];
    $("#page-subtitle").textContent = meta[2];
    if (view === "failures") loadFailures();
    if (view === "access") loadAccess();
    if (view === "validation") renderValidation();
  }

  async function refreshActive() {
    if (state.activeView === "traces") {
      await loadDashboard();
      toast("已刷新", "调用链与脱敏统计已更新。");
    } else if (state.activeView === "failures") {
      await loadFailures();
      toast("已刷新", "失败 Span 记录已更新。");
    } else if (state.activeView === "access") {
      await loadAccess();
    }
  }

  function wireEvents() {
    $("#login-form").addEventListener("submit", (event) => {
      event.preventDefault();
      login($("#login-user").value.trim(), $("#login-pass").value);
    });
    $$(".demo-account").forEach((button) => {
      button.addEventListener("click", () => {
        $("#login-user").value = button.dataset.user;
        $("#login-pass").value = button.dataset.pass;
        login(button.dataset.user, button.dataset.pass);
      });
    });
    $$(".nav-item").forEach((item) => {
      item.addEventListener("click", () => switchView(item.dataset.view));
    });
    $("#logout-btn").addEventListener("click", logout);
    $("#refresh-btn").addEventListener("click", refreshActive);
    $("#trace-search").addEventListener("input", debounce((event) => {
      state.filters.q = event.target.value.trim();
      loadTraces();
    }, 220));
    $("#trace-filter").addEventListener("change", (event) => {
      state.filters.status = event.target.value;
      loadTraces();
    });
    $("#trace-list").addEventListener("click", (event) => {
      const row = event.target.closest("[data-trace-id]");
      if (row) selectTrace(row.dataset.traceId);
    });
    $("#span-rail").addEventListener("click", (event) => {
      const item = event.target.closest("[data-span-id]");
      if (!item) return;
      if (item.dataset.spanId !== state.selectedSpanId) state.anomaly = null;
      state.selectedSpanId = item.dataset.spanId;
      renderDetail();
    });
    $$(".tab").forEach((tab) => {
      tab.addEventListener("click", () => {
        if (tab.dataset.tab === "anomaly" && !state.anomaly) {
          generateAnomaly();
          return;
        }
        setTab(tab.dataset.tab);
      });
    });
    $("#anomaly-btn").addEventListener("click", () => generateAnomaly());
    $("#detail-validate-btn").addEventListener("click", () => runValidation(state.selectedTraceId));
    $("#run-validation").addEventListener("click", () => runValidation(""));
    $("#failures-body").addEventListener("click", (event) => {
      const row = event.target.closest("[data-trace-id]");
      if (!row) return;
      switchView("traces");
      selectTrace(row.dataset.traceId, row.dataset.spanId);
    });
    $("#save-access").addEventListener("click", saveAccess);
    $("#preset-all").addEventListener("click", () => setAllFields(true));
    $("#preset-min").addEventListener("click", setMinimalFields);
    $("#reload-masker").addEventListener("click", reloadMasker);
    $("#field-groups").addEventListener("change", updateAccessCount);
    document.addEventListener("click", (event) => {
      const copy = event.target.closest("[data-copy]");
      if (!copy) return;
      navigator.clipboard?.writeText(copy.dataset.copy).then(
        () => toast("已复制", "完整哈希已复制到剪贴板。"),
        () => toast("复制失败", "浏览器未授权剪贴板访问。", "error"),
      );
    });
  }

  function debounce(fn, delay) {
    let timer = 0;
    return (...args) => {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => fn(...args), delay);
    };
  }

  function renderStats(payload) {
    const stats = payload.stats || {};
    const redaction = payload.redaction || { total: 0, by_kind: {} };
    const failed = stats.failed_spans || 0;
    const total = stats.trace_count || 0;
    const correlation = stats.correlations || 0;
    const kindCopy = [
      `${redaction.by_kind?.api_key || 0} 密钥`,
      `${redaction.by_kind?.personal_data || 0} 个人数据`,
      `${redaction.by_kind?.tool_credential || 0} 工具凭证`,
    ].join(" · ");
    $("#stats-grid").innerHTML = `
      <article class="stat-card teal">
        <div class="stat-top"><span>调用链总数</span><span class="stat-icon"><svg><use href="#i-trace"></use></svg></span></div>
        <div class="stat-value">${stats.trace_count || 0}<small>traces</small></div>
        <div class="stat-foot"><b>${stats.span_count || 0}</b> 个 Span 已观测</div>
      </article>
      <article class="stat-card red">
        <div class="stat-top"><span>失败 Span</span><span class="stat-icon"><svg><use href="#i-alert"></use></svg></span></div>
        <div class="stat-value">${failed}<small>failed</small></div>
        <div class="stat-foot"><b>${total ? Math.round((failed / Math.max(stats.span_count || 1, 1)) * 100) : 0}%</b> Span 失败率 · JSON 已落盘</div>
      </article>
      <article class="stat-card purple">
        <div class="stat-top"><span>已脱敏字段</span><span class="stat-icon"><svg><use href="#i-lock"></use></svg></span></div>
        <div class="stat-value">${redaction.total || 0}<small>masked</small></div>
        <div class="stat-foot">${escapeHTML(kindCopy)}</div>
      </article>
      <article class="stat-card blue">
        <div class="stat-top"><span>哈希关联</span><span class="stat-icon"><svg><use href="#i-check"></use></svg></span></div>
        <div class="stat-value">${correlation}<small>hashes</small></div>
        <div class="stat-foot"><b>HMAC-SHA256</b> · 不可逆关联</div>
      </article>`;
    $("#failure-count").textContent = String(failed);
  }

  function renderTraceList() {
    const list = $("#trace-list");
    $("#trace-count-label").textContent = `${state.traces.length} 条链路 · 已按字段权限过滤`;
    if (!state.traces.length) {
      list.innerHTML = '<div class="empty-row">没有匹配的调用链。</div>';
      return;
    }
    list.innerHTML = state.traces.map((trace) => {
      const spans = trace.spans || [];
      const masked = spans.reduce((sum, span) => sum + maskedCount(span.prompt) + maskedCount(span.output), 0);
      const status = trace.status || "unknown";
      return `
        <button class="trace-row ${trace.id === state.selectedTraceId ? "active" : ""}" data-trace-id="${escapeHTML(trace.id)}" data-status="${escapeHTML(status)}">
          <div class="trace-row-top">
            <div class="trace-row-title">
              <strong>${trace.name ? escapeHTML(trace.name) : "名称字段未授权"}</strong>
              <span>${escapeHTML(trace.id)}</span>
            </div>
            ${statusPill(status)}
          </div>
          <div class="trace-row-meta">
            <span><svg><use href="#i-model"></use></svg>${escapeHTML(trace.model || "模型未授权")}</span>
            <span><svg><use href="#i-clock"></use></svg>${fmtDuration(trace.duration_ms)}</span>
            <span>${spans.length} Span</span>
            ${masked ? `<span><svg><use href="#i-lock"></use></svg><b class="redaction-token" data-kind="personal_data">${masked} masked</b></span>` : ""}
          </div>
        </button>`;
    }).join("");
  }

  async function loadTraces() {
    try {
      const params = new URLSearchParams();
      if (state.filters.q) params.set("q", state.filters.q);
      if (state.filters.status && state.filters.status !== "all") params.set("status", state.filters.status);
      const data = await api(`/api/traces${params.toString() ? `?${params}` : ""}`);
      state.traces = data.traces || [];
      if (data.allowed_fields) state.session.allowed_fields = data.allowed_fields;
      renderTraceList();
      renderStats({
        stats: data.stats,
        redaction: data.redaction,
      });
      if (data.masking && state.session) {
        state.session.masking = data.masking;
        renderMasking();
      }
    } catch (error) {
      toast("加载调用链失败", error.message, "error");
    }
  }

  async function selectTrace(traceId, spanId = "") {
    if (!traceId) return;
    if (state.activeView !== "traces") switchView("traces");
    try {
      const detail = await api(`/api/traces/${encodeURIComponent(traceId)}`);
      if (detail.allowed_fields) state.session.allowed_fields = detail.allowed_fields;
      state.selectedTraceId = traceId;
      state.detail = detail;
      state.anomaly = null;
      const spans = detail.trace?.spans || [];
      const target = spanId || spans.find((span) => span.status === "failed")?.id || spans[0]?.id || "";
      state.selectedSpanId = target;
      renderTraceList();
      renderDetail();
      setTab("detail");
    } catch (error) {
      toast("无法打开调用链", error.message, "error");
    }
  }

  function renderDetail() {
    if (!state.detail?.trace) return;
    const trace = state.detail.trace;
    const spans = trace.spans || [];
    $("#detail-empty").classList.add("is-hidden");
    $("#detail-content").classList.remove("is-hidden");
    $("#detail-status").outerHTML = statusPill(trace.status || "unknown").replace("<span ", `<span id="detail-status" `);
    $("#detail-id").textContent = trace.id;
    $("#detail-title").textContent = trace.name || "名称字段未授权";
    const meta = [];
    if (trace.model) meta.push(`<span><svg><use href="#i-model"></use></svg>${escapeHTML(trace.model)}</span>`);
    if (trace.duration_ms !== undefined) meta.push(`<span><svg><use href="#i-clock"></use></svg>${fmtDuration(trace.duration_ms)}</span>`);
    if (trace.started_at) meta.push(`<span><svg><use href="#i-clock"></use></svg>${fmtTime(trace.started_at)}</span>`);
    if (trace.environment) meta.push(`<span>${escapeHTML(trace.environment)}</span>`);
    meta.push(`<span>${spans.length} Span</span>`);
    $("#detail-meta").innerHTML = meta.join("");
    renderSpanRail();
    renderDetailPanel();
    renderCorrelations();
    renderAnomaly();
    $("#correlation-tab-count").textContent = String((state.detail.correlations || []).length);
  }

  function renderSpanRail() {
    const spans = state.detail?.trace?.spans || [];
    $("#span-rail").innerHTML = spans.map((span) => `
      <button class="rail-item ${span.id === state.selectedSpanId ? "active" : ""}" data-span-id="${escapeHTML(span.id)}" data-status="${escapeHTML(span.status || "unknown")}">
        <span class="rail-dot"></span>
        <strong>${escapeHTML(span.name || span.kind || span.id)}</strong>
        <span>${escapeHTML(labels[span.kind] || span.kind || "span")} · ${fmtDuration(span.duration_ms)}</span>
      </button>
    `).join("");
  }

  function currentSpan() {
    const spans = state.detail?.trace?.spans || [];
    return spans.find((span) => span.id === state.selectedSpanId) || spans[0] || null;
  }

  function lockedBlock(label) {
    return `<div class="locked-block"><svg><use href="#i-lock"></use></svg><span>${escapeHTML(label)}未授权 · 管理员可在访问策略中开放</span></div>`;
  }

  function block(label, content, extraClass = "", note = "") {
    return `<div class="detail-block ${extraClass}">
      <div class="block-label"><span>${escapeHTML(label)}</span><span>${escapeHTML(note)}</span></div>
      ${content}
    </div>`;
  }

  function renderDetailPanel() {
    const span = currentSpan();
    const panel = $("#detail-panel");
    if (!span) {
      panel.innerHTML = '<div class="anomaly-empty">没有可展示的 Span。</div>';
      return;
    }
    const kind = labels[span.kind] || span.kind || "span";
    const status = labels[span.status] || span.status || "unknown";
    const blocks = [];
    blocks.push(block("提示词", hasField("span.prompt")
      ? `<pre class="code-block">${formatMasked(span.prompt || "（空）")}</pre>`
      : lockedBlock("提示词"), "span-2", `${maskedCount(span.prompt)} 个脱敏值`));
    blocks.push(block("模型输出", hasField("span.output")
      ? `<pre class="code-block output">${formatMasked(span.output || "（无输出）")}</pre>`
      : lockedBlock("模型输出"), "", `${maskedCount(span.output)} 个脱敏值`));
    blocks.push(block("异常信息", hasField("span.error")
      ? `<pre class="code-block error-block">${formatMasked(span.error || "（无异常）")}</pre>`
      : lockedBlock("异常信息"), "", span.status === "failed" ? "FAILED" : ""));
    if (hasField("span.tool")) {
      const tool = span.tool
        ? `<pre class="code-block">${formatJSON(span.tool)}</pre>`
        : '<div class="code-block muted">未调用工具</div>';
      blocks.push(block("工具调用与参数", tool, "span-2", span.tool?.name || ""));
    } else {
      blocks.push(block("工具调用与参数", lockedBlock("工具调用"), "span-2", ""));
    }
    if (hasField("span.tokens")) {
      const tokens = span.tokens || {};
      blocks.push(block("Token 用量", `<div class="token-stats"><span>输入 <b>${tokens.input || 0}</b></span><span>输出 <b>${tokens.output || 0}</b></span></div>`, "", ""));
    }
    if (hasField("span.attributes")) {
      blocks.push(block("扩展属性", span.attributes
        ? `<pre class="code-block">${formatJSON(span.attributes)}</pre>`
        : '<div class="code-block muted">无扩展属性</div>', "", ""));
    } else {
      blocks.push(block("扩展属性", lockedBlock("扩展属性"), "", ""));
    }
    panel.innerHTML = `
      <div class="span-focus-head">
        <h3>${escapeHTML(span.name || "未命名 Span")}</h3>
        <span>${escapeHTML(kind)} · ${escapeHTML(status)} · ${escapeHTML(span.id)}</span>
      </div>
      <div class="detail-grid">${blocks.join("")}</div>`;
  }

  function setTab(tabName) {
    const allowedTabs = ["detail", "anomaly", "correlations"];
    if (!allowedTabs.includes(tabName)) return;
    state.activeTab = tabName;
    $$(".tab").forEach((tab) => tab.classList.toggle("active", tab.dataset.tab === tabName));
    $("#detail-panel").classList.toggle("is-hidden", tabName !== "detail");
    $("#anomaly-panel").classList.toggle("is-hidden", tabName !== "anomaly");
    $("#correlations-panel").classList.toggle("is-hidden", tabName !== "correlations");
  }

  async function generateAnomaly() {
    if (!state.selectedTraceId) return;
    const button = $("#anomaly-btn");
    button.disabled = true;
    $("#anomaly-panel").innerHTML = '<div class="anomaly-empty">本地 mock 正在分析已授权的脱敏字段…</div>';
    setTab("anomaly");
    try {
      const anomaly = await api("/api/mock/anomaly", {
        method: "POST",
        body: { trace_id: state.selectedTraceId, span_id: state.selectedSpanId },
      });
      state.anomaly = anomaly;
      renderAnomaly();
      toast("异常摘要已生成", "由本地 mock 基于当前授权字段生成。");
    } catch (error) {
      $("#anomaly-panel").innerHTML = `<div class="anomaly-empty">${escapeHTML(error.message)}</div>`;
      toast("摘要生成失败", error.message, "error");
    } finally {
      button.disabled = false;
    }
  }

  function renderAnomaly() {
    const panel = $("#anomaly-panel");
    if (!state.anomaly) {
      panel.innerHTML = '<div class="anomaly-empty">选择“生成异常摘要”，本地 mock 将基于当前角色可见字段分析。<br>不会访问外部模型服务。</div>';
      return;
    }
    const item = state.anomaly;
    const evidence = (item.evidence || []).map((entry) =>
      `<span class="evidence-chip"><b>${escapeHTML(fieldLabel(entry.field) || entry.field)}</b> ${formatMasked(entry.value)}</span>`
    ).join("");
    const recommendations = (item.recommendations || []).map((text, index) =>
      `<li><span>0${index + 1}</span>${escapeHTML(text)}</li>`
    ).join("");
    panel.innerHTML = `
      <article class="anomaly-card">
        <div class="anomaly-source"><span>LOCAL MOCK · ${fmtRelative(item.generated_at)}</span><span class="confidence">置信度 ${Math.round((item.confidence || 0) * 100)}%</span></div>
        <h3>${escapeHTML(item.headline)}</h3>
        <p class="anomaly-summary">${escapeHTML(item.summary)}</p>
        <div class="anomaly-split">
          <div class="anomaly-block"><h4>根因判断</h4><p>${escapeHTML(item.root_cause)}</p></div>
          <div class="anomaly-block"><h4>影响范围</h4><p>${escapeHTML(item.impact)}</p></div>
        </div>
        <div class="evidence-list">${evidence}</div>
        <ul class="recommendations">${recommendations}</ul>
      </article>`;
  }

  function renderCorrelations() {
    const panel = $("#correlations-panel");
    const items = state.detail?.correlations || [];
    if (!items.length) {
      panel.innerHTML = '<div class="anomaly-empty">当前可达字段没有哈希关联记录。</div>';
      return;
    }
    panel.innerHTML = `
      <table class="correlation-table">
        <thead><tr><th>字段</th><th>类别</th><th>脱敏 Token</th><th>HMAC-SHA256</th></tr></thead>
        <tbody>${items.map((item) => `
          <tr>
            <td>${escapeHTML(fieldLabel(item.field) || item.field)}</td>
            <td><span class="kind-chip ${escapeHTML(item.kind)}">${escapeHTML(labels[item.kind] || item.kind)}</span></td>
            <td class="mono">${formatMasked(item.token)}</td>
            <td class="mono"><button class="hash-copy" data-copy="${escapeHTML(item.hash)}" title="复制完整哈希">${escapeHTML(item.hash.slice(0, 18))}…</button></td>
          </tr>`).join("")}
        </tbody>
      </table>`;
  }

  async function runValidation(traceId = "") {
    const buttons = [$("#run-validation"), $("#detail-validate-btn")].filter(Boolean);
    buttons.forEach((button) => { button.disabled = true; });
    try {
      const result = await api("/api/mock/validate", {
        method: "POST",
        body: { trace_id: traceId || "" },
      });
      state.validation = result;
      switchView("validation");
      renderValidation();
      toast(
        result.passed ? "脱敏校验通过" : "发现潜在明文",
        result.passed ? `已检查 ${result.checked_fields} 个字段，未发现敏感模式。` : `发现 ${result.findings.length} 条规则命中。`,
        result.passed ? "ok" : "error",
      );
    } catch (error) {
      toast("脱敏校验失败", error.message, "error");
    } finally {
      buttons.forEach((button) => { button.disabled = false; });
    }
  }

  function renderValidation() {
    const grid = $("#validation-result");
    if (!state.validation) {
      grid.innerHTML = `
        <div class="validation-placeholder">
          <span class="empty-icon"><svg><use href="#i-check"></use></svg></span>
          <p>尚未运行校验。点击按钮开始扫描已脱敏字段。</p>
        </div>`;
      return;
    }
    const result = state.validation;
    const findings = (result.findings || []).map((item) => `
      <li><b>${escapeHTML(item.rule)}</b> · ${escapeHTML(fieldLabel(item.field) || item.field)}
      ${item.span_id ? ` · Span ${escapeHTML(item.span_id)}` : ""} · Trace ${escapeHTML(item.trace_id)}</li>
    `).join("");
    const report = result.passed
      ? '<div class="clean-state">没有发现未脱敏的密钥、个人数据或工具凭证模式。</div>'
      : `<ul class="finding-list">${findings}</ul>`;
    grid.innerHTML = `
      <div class="validation-stat ${result.passed ? "pass" : "fail"}"><span>校验结论</span><strong>${result.passed ? "PASS" : "FAIL"}</strong><small>${escapeHTML(result.source)}</small></div>
      <div class="validation-stat"><span>扫描 Span</span><strong>${result.checked_spans}</strong><small>当前可见链路</small></div>
      <div class="validation-stat"><span>扫描字段</span><strong>${result.checked_fields}</strong><small>提示词 / 输出 / 工具</small></div>
      <div class="validation-stat"><span>哈希关联</span><strong>${result.correlations}</strong><small>JSON 持久化记录</small></div>
      <div class="validation-report">
        <div class="validation-report-head">
          <h3>校验报告 · ${fmtTime(result.validated_at)}</h3>
          <span class="${result.passed ? "pass-chip" : "fail-chip"}">${result.passed ? "NO LEAK DETECTED" : `${result.findings.length} FINDINGS`}</span>
        </div>
        ${report}
      </div>`;
  }

  async function loadFailures() {
    try {
      const data = await api("/api/failed-spans");
      if (data.allowed_fields) state.session.allowed_fields = data.allowed_fields;
      const body = $("#failures-body");
      const items = data.failed_spans || [];
      if (!items.length) {
        body.innerHTML = '<tr><td colspan="6" class="table-empty">暂无失败 Span 持久化记录。</td></tr>';
        return;
      }
      body.innerHTML = items.map((item) => `
        <tr data-trace-id="${escapeHTML(item.trace_id)}" data-span-id="${escapeHTML(item.span_id)}">
          <td><strong>${escapeHTML(item.span_name || "名称未授权")}</strong><span>${escapeHTML(item.span_id)}</span></td>
          <td>${escapeHTML(item.trace_name || item.trace_id)}<span>${escapeHTML(item.trace_id)}</span></td>
          <td>${escapeHTML(labels[item.kind] || item.kind || "—")}</td>
          <td class="mono">${fmtDuration(item.duration_ms)}</td>
          <td><div class="table-error" title="${escapeHTML(item.error || "")}">${formatMasked(item.error || "字段未授权")}</div></td>
          <td>${fmtRelative(item.started_at)}</td>
        </tr>`).join("");
    } catch (error) {
      toast("加载失败 Span 失败", error.message, "error");
    }
  }

  async function loadAccess() {
    if (state.session?.user?.role !== "admin") return;
    try {
      const data = await api("/api/admin/access");
      state.access = data;
      renderAccess();
    } catch (error) {
      toast("加载访问策略失败", error.message, "error");
    }
  }

  function renderAccess() {
    const data = state.access;
    if (!data) return;
    const access = data.access || {};
    const fields = data.all_fields || state.session.all_fields || [];
    const selected = new Set(access.investigator_fields || []);
    const groups = {};
    fields.forEach((field) => {
      (groups[field.group] ||= []).push(field);
    });
    $("#field-groups").innerHTML = Object.entries(groups).map(([group, items]) => `
      <section class="field-group">
        <h3>${escapeHTML(group)}</h3>
        <div class="field-options">
          ${items.map((field) => `
            <label class="field-option">
              <input type="checkbox" value="${escapeHTML(field.path)}" ${selected.has(field.path) ? "checked" : ""}>
              <span>${escapeHTML(field.label)}</span>
              <span class="path">${escapeHTML(field.path)}</span>
            </label>`).join("")}
        </div>
      </section>`).join("");
    $("#access-updated").textContent = access.updated_at
      ? `${access.updated_by || "admin"} · ${fmtRelative(access.updated_at)}`
      : "默认策略";
    updateAccessCount();
    if (data.masking && state.session) {
      state.session.masking = data.masking;
      renderMasking();
    }
  }

  function updateAccessCount() {
    const checked = $$("#field-groups input:checked").length;
    const total = $$("#field-groups input").length;
    $("#access-count").textContent = `${checked} / ${total} 个字段`;
  }

  function setAllFields(checked) {
    $$("#field-groups input").forEach((input) => { input.checked = checked; });
    updateAccessCount();
  }

  function setMinimalFields() {
    const minimal = new Set([
      "trace.name",
      "trace.status",
      "trace.duration_ms",
      "span.name",
      "span.kind",
      "span.status",
      "span.duration_ms",
      "span.error",
    ]);
    $$("#field-groups input").forEach((input) => {
      input.checked = minimal.has(input.value);
    });
    updateAccessCount();
  }

  async function saveAccess() {
    const button = $("#save-access");
    button.disabled = true;
    try {
      const fields = $$("#field-groups input:checked").map((input) => input.value);
      const data = await api("/api/admin/access", {
        method: "PUT",
        body: { investigator_fields: fields },
      });
      state.access = { ...state.access, ...data, access: data.access };
      renderAccess();
      toast("访问策略已保存", `排查员现在可查看 ${fields.length} 个字段。`);
    } catch (error) {
      toast("保存失败", error.message, "error");
    } finally {
      button.disabled = false;
    }
  }

  async function reloadMasker() {
    const button = $("#reload-masker");
    button.disabled = true;
    try {
      const data = await api("/api/admin/masker/reload", { method: "POST", body: {} });
      state.session.masking = data.masking;
      renderMasking();
      toast("脱敏策略已加载", "链路写入已恢复。");
      await loadAccess();
    } catch (error) {
      const masking = error.data?.masking;
      if (masking) state.session.masking = masking;
      renderMasking();
      toast("脱敏策略加载失败", error.message, "error");
    } finally {
      button.disabled = false;
    }
  }

  async function boot() {
    wireEvents();
    try {
      const session = await api("/api/session");
      if (!session.authenticated) {
        showLogin();
        return;
      }
      applySession(session);
      showDashboard();
      await loadDashboard();
    } catch (error) {
      showLogin();
      $("#login-error").textContent = error.message;
    }
  }

  document.addEventListener("DOMContentLoaded", boot);
})();
