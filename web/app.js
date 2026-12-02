(() => {
  "use strict";

  const state = {
    meta: null,
    cases: [],
    selectedId: null,
    current: null,
  };

  const labels = {
    classification: {
      flaky: "偶发（flaky）",
      deterministic: "确定性失败",
      inconclusive: "证据不足",
    },
    outcome: {
      passed: "通过",
      failed: "失败",
      partial: "部分失败",
      blocked: "阻塞",
    },
    repair: {
      open: "待排查",
      investigating: "排查中",
      fixed: "已修复，待验证",
      verified: "已验证",
      "needs-reverify": "需重新验证",
    },
    priority: {
      high: "高",
      medium: "中",
      low: "低",
    },
    kind: {
      log: "日志",
      command: "命令",
      snippet: "代码",
      metric: "指标",
      note: "备注",
    },
  };

  let toastTimer = 0;

  function $(id) {
    return document.getElementById(id);
  }

  function el(tag, attrs = {}, ...children) {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(attrs)) {
      if (value === undefined || value === null || value === false) continue;
      if (key === "className") node.className = value;
      else if (key === "text") node.textContent = value;
      else if (key === "dataset") Object.assign(node.dataset, value);
      else if (key === "onClick") node.addEventListener("click", value);
      else if (key === "open") node.open = true;
      else node.setAttribute(key, value);
    }
    for (const child of children) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.firstChild.remove();
  }

  function replace(node, ...children) {
    clear(node);
    node.append(...children.filter(Boolean));
  }

  function badge(text, kind = "neutral") {
    return el("span", { className: `badge ${kind}`, text });
  }

  function tag(text, className = "tag") {
    return el("span", { className, text });
  }

  function formatDate(value) {
    if (!value) return "未知时间";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
  }

  function shortRevision(code) {
    const revision = code?.revision || "dev";
    return revision.length > 12 ? revision.slice(0, 12) : revision;
  }

  function codeLabel(code) {
    if (!code) return "未知版本";
    return `${shortRevision(code)}${code.branch ? ` / ${code.branch}` : ""}${code.dirty ? "（dirty）" : ""}`;
  }

  function environmentLabel(environment) {
    if (!environment) return "未知环境";
    const values = [
      environment.id,
      [environment.os, environment.arch].filter(Boolean).join("/"),
      environment.goVersion,
      environment.host,
    ].filter(Boolean);
    return values.length ? values.join(" · ") : "默认环境";
  }

  function showToast(message, error = false) {
    const node = $("toast");
    node.textContent = message;
    node.classList.toggle("error", error);
    node.hidden = false;
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => {
      node.hidden = true;
    }, error ? 6000 : 3500);
  }

  async function api(path, options = {}) {
    const response = await fetch(path, {
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      ...options,
    });
    let payload = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    if (!response.ok) {
      throw new Error(payload?.error || `请求失败（HTTP ${response.status}）`);
    }
    return payload;
  }

  async function loadMeta() {
    state.meta = await api("/api/meta");
    const revisionInput = $("code-revision");
    const branchInput = $("code-branch");
    if (document.activeElement !== revisionInput) revisionInput.value = state.meta.currentCode.revision || "dev";
    if (document.activeElement !== branchInput) branchInput.value = state.meta.currentCode.branch || "";
    $("code-dirty").checked = Boolean(state.meta.currentCode.dirty);
    $("meta-engine").textContent = `aligner: ${state.meta.alignmentEngine}`;
    $("meta-analyzer").textContent = `analyzer: ${state.meta.analyzer}`;
  }

  async function loadCases(preferredId = null) {
    const payload = await api("/api/cases");
    state.cases = payload.cases || [];
    const wanted = preferredId || state.selectedId;
    let selected = state.cases.find((item) => item.id === wanted);
    if (!selected) selected = state.cases[0] || null;
    state.selectedId = selected?.id || null;
    state.current = selected;
    renderCaseList();
    renderMetaLine();
    renderCase();
  }

  function renderMetaLine() {
    const meta = state.meta;
    const parts = [`${state.cases.length} 个案例`];
    if (meta) {
      parts.push(`代码 ${shortRevision(meta.currentCode)}`);
      parts.push(meta.targetGoVersion ? `Go ${meta.targetGoVersion}` : "Go stdlib");
    }
    $("meta-line").textContent = parts.join(" · ");
  }

  function classificationOf(item) {
    return item?.analysis?.classification || "inconclusive";
  }

  function renderCaseList() {
    const list = $("case-list");
    clear(list);
    if (!state.cases.length) {
      list.append(el("p", { className: "muted", text: "暂无案例" }));
      return;
    }
    for (const item of state.cases) {
      const itemClass = classificationOf(item);
      const active = item.id === state.selectedId;
      const button = el(
        "button",
        {
          type: "button",
          className: `case-item${active ? " active" : ""}`,
          onClick: () => {
            state.selectedId = item.id;
            state.current = item;
            renderCaseList();
            renderCase();
          },
        },
        el(
          "div",
          { className: "case-item-top" },
          badge(labels.classification[itemClass] || itemClass, itemClass),
          item.analysis?.stale ? badge("旧结论过期", "stale") : null,
        ),
        el("div", { className: "case-item-message", text: item.message }),
        el("div", {
          className: "case-item-meta",
          text: `${item.environments?.length || 0} 环境 · ${item.attempts?.length || 0} 尝试 · ${item.evidence?.length || 0} 证据 · ${formatDate(item.updatedAt)}`,
        }),
      );
      list.append(button);
    }
  }

  function renderCase() {
    const item = state.current;
    $("empty-state").hidden = Boolean(item);
    $("case-view").hidden = !item;
    if (!item) return;

    const classification = classificationOf(item);
    $("case-message").textContent = item.message;
    $("case-meta").textContent = [
      `指纹 ${item.signature}`,
      item.errorType,
      `创建于 ${formatDate(item.createdAt)}`,
      `${item.occurrences?.length || 0} 次出现`,
    ]
      .filter(Boolean)
      .join(" · ");

    replace(
      $("case-badges"),
      badge(labels.classification[classification] || classification, classification),
      badge(labels.repair[item.repair?.status] || item.repair?.status || "待排查", "repair"),
      badge(`${item.environments?.length || 0} 个环境`, "neutral"),
      item.analysis?.stale ? badge("旧结论已过期", "stale") : null,
    );

    const stale = Boolean(item.analysis?.stale);
    $("stale-banner").hidden = !stale;
    $("stale-reason").textContent = stale ? item.analysis.staleReason || "请基于当前代码版本重新分析。" : "";
    $("reanalyze-btn").textContent = stale ? "基于当前版本重新分析" : "重新分析";
    $("reanalyze-btn").disabled = false;
    $("download-btn").disabled = false;

    renderAnalysis(item);
    renderAttempts(item);
    renderEvidence(item);
    renderEnvironments(item);
    renderOccurrences(item);
    renderRepair(item);
  }

  function renderAnalysis(item) {
    const analysis = item.analysis;
    if (!analysis) {
      $("analysis-summary").textContent = "尚无分析结论";
      $("analysis-reason").textContent = "追加尝试或手动重新分析后，本地 mock 会给出候选原因。";
      replace($("assertions"), el("p", { className: "muted", text: "暂无断言。" }));
      replace($("suggestions"), el("p", { className: "muted", text: "暂无建议。" }));
      return;
    }
    $("analysis-summary").textContent = analysis.summary || "本地 mock 已完成分析";
    $("analysis-reason").textContent = analysis.reason || "";

    const assertionNodes = (analysis.assertions || []).map((assertion) =>
      el(
        "article",
        { className: "assertion-card" },
        el(
          "div",
          { className: "assertion-top" },
          el("p", { className: "assertion-cause", text: assertion.cause }),
          el("span", {
            className: "confidence",
            text: `置信度 ${Math.round((assertion.confidence || 0) * 100)}%`,
          }),
        ),
        el("p", { className: "assertion-reason", text: assertion.reason }),
      ),
    );
    replace(
      $("assertions"),
      ...(assertionNodes.length ? assertionNodes : [el("p", { className: "muted", text: "暂无断言。" })]),
    );

    const suggestionNodes = (analysis.suggestions || []).map((suggestion) =>
      el(
        "div",
        { className: "suggestion-card" },
        el("span", {
          className: `priority ${suggestion.priority || "low"}`,
          text: labels.priority[suggestion.priority] || suggestion.priority || "低",
        }),
        el(
          "div",
          {},
          el("strong", { text: suggestion.action }),
          el("p", { text: suggestion.rationale }),
        ),
      ),
    );
    replace(
      $("suggestions"),
      ...(suggestionNodes.length ? suggestionNodes : [el("p", { className: "muted", text: "暂无建议。" })]),
    );
  }

  function renderAttempts(item) {
    const attempts = item.attempts || [];
    if (!attempts.length) {
      replace($("attempts"), el("p", { className: "muted", text: "还没有尝试记录。追加一次通过或失败，用差异区分偶发与确定性。" }));
      return;
    }
    const nodes = attempts
      .slice()
      .reverse()
      .map((attempt) => {
        const base = attempts.find((candidate) => candidate.id === attempt.retryOf);
        const diff = attempt.retryDiff;
        return el(
          "article",
          { className: "attempt-card" },
          el(
            "div",
            { className: "attempt-top" },
            el("span", { className: "attempt-name", text: attempt.name || "未命名尝试" }),
            el("span", {
              className: `outcome ${attempt.outcome}`,
              text: labels.outcome[attempt.outcome] || attempt.outcome,
            }),
          ),
          attempt.step ? el("pre", { className: "attempt-step", text: attempt.step }) : null,
          el(
            "div",
            { className: "attempt-meta" },
            el("span", { text: `环境 ${environmentLabel(attempt.environment)}` }),
            el("span", { text: `代码 ${codeLabel(attempt.code)}` }),
            el("span", { text: `${attempt.durationMs || 0} ms` }),
            el("span", { text: formatDate(attempt.startedAt) }),
            el("span", { text: `${(attempt.evidenceIds || []).length} 条证据` }),
          ),
          diff
            ? el(
                "div",
                { className: "retry-diff" },
                el("strong", { text: `重试差异${base ? ` · 对比 ${base.name || base.id}` : ""}` }),
                el("div", { text: diff.summary }),
                (diff.environmentChanges || []).length
                  ? el(
                      "div",
                      { className: "field-changes" },
                      ...diff.environmentChanges.map((change) =>
                        el("span", {
                          text: `${change.field}: ${change.base || "∅"} → ${change.retry || "∅"}`,
                        }),
                      ),
                    )
                  : null,
              )
            : null,
        );
      });
    replace($("attempts"), ...nodes);
  }

  function renderEvidence(item) {
    const evidence = item.evidence || [];
    if (!evidence.length) {
      replace($("evidence"), el("p", { className: "muted", text: "还没有复现证据。失败输出、命令和指标会独立追加。" }));
      return;
    }
    const nodes = evidence
      .slice()
      .reverse()
      .map((entry) =>
        el(
          "article",
          { className: "evidence-card" },
          el(
            "div",
            { className: "evidence-top" },
            el("strong", { text: entry.summary || "复现证据" }),
            el("span", { className: "evidence-kind", text: labels.kind[entry.kind] || entry.kind }),
          ),
          entry.content ? el("pre", { className: "evidence-content", text: entry.content }) : null,
          el("div", {
            className: "evidence-meta",
            text: `${environmentLabel(entry.environment)} · ${codeLabel(entry.code)} · ${formatDate(entry.capturedAt)}${entry.attemptId ? ` · ${entry.attemptId}` : ""}`,
          }),
        ),
      );
    replace($("evidence"), ...nodes);
  }

  function renderEnvironments(item) {
    const environments = item.environments || [];
    if (!environments.length) {
      replace($("environments"), el("p", { className: "muted", text: "暂无环境记录。" }));
      return;
    }
    const nodes = environments.map((environment) =>
      el(
        "article",
        { className: "environment-card" },
        el("strong", { text: environment.id || "未命名环境" }),
        ...environmentRows(environment),
      ),
    );
    replace($("environments"), ...nodes);
  }

  function environmentRows(environment) {
    const rows = [
      ["OS", [environment.os, environment.arch].filter(Boolean).join(" / ")],
      ["Go", environment.goVersion],
      ["服务", environment.serviceVersion],
      ["主机", environment.host],
    ];
    return rows
      .filter(([, value]) => value)
      .map(([name, value]) =>
        el(
          "div",
          { className: "environment-grid-row" },
          el("span", { text: name }),
          el("span", { text: value }),
        ),
      );
  }

  function renderOccurrences(item) {
    const occurrences = (item.occurrences || []).slice().reverse();
    if (!occurrences.length) {
      replace($("occurrences"), el("p", { className: "muted", text: "暂无堆栈记录。" }));
      return;
    }
    const nodes = occurrences.map((occurrence, index) =>
      el(
        "details",
        { className: "occurrence-card", open: index === 0 },
        el("summary", {
          text: `${occurrence.errorType || "错误"} · ${environmentLabel(occurrence.environment)} · ${codeLabel(occurrence.code)} · ${formatDate(occurrence.capturedAt)}`,
        }),
        el(
          "div",
          { className: "occurrence-body" },
          ...(occurrence.frames || []).map(frameNode),
          occurrence.frames?.length
            ? null
            : el("p", { className: "muted", text: "没有解析出自定义栈帧。" }),
          occurrence.stackTrace
            ? el(
                "details",
                {},
                el("summary", { text: "查看原始堆栈" }),
                el("pre", { className: "stack-full", text: occurrence.stackTrace }),
              )
            : null,
          el("div", {
            className: "evidence-meta",
            text: `源码对齐：${occurrence.alignment?.engine || "unknown"} · ${occurrence.alignment?.sourceRoot || ""}`,
          }),
        ),
      ),
    );
    replace($("occurrences"), ...nodes);
  }

  function frameNode(frame) {
    const snippet = frame.snippet;
    return el(
      "div",
      { className: "frame-block" },
      el("div", { className: "frame-function", text: frame.function || "未知函数" }),
      el("div", {
        className: "frame-location",
        text: `${frame.relativeFile || frame.file || "未知文件"}:${frame.line || "?"}${frame.column ? `:${frame.column}` : ""}`,
      }),
      snippet
        ? el(
            "div",
            { className: "snippet", role: "group", "aria-label": "相关源码段落" },
            ...snippet.lines.map((line) =>
              el(
                "div",
                { className: `snippet-line${line.focus ? " focus" : ""}` },
                el("span", { className: "line-number", text: line.number }),
                el("span", { className: "line-text", text: line.text || " " }),
              ),
            ),
          )
        : null,
      frame.alignmentError ? el("div", { className: "alignment-error", text: frame.alignmentError }) : null,
    );
  }

  function renderRepair(item) {
    const repair = item.repair || {};
    const statusSelect = $("repair-status");
    statusSelect.value = repair.status || "open";
    $("repair-summary").value = repair.summary || "";
    const history = (repair.history || []).slice().reverse();
    const nodes = history.map((event) =>
      el(
        "div",
        { className: "repair-event" },
        el("time", { text: formatDate(event.updatedAt) }),
        el("p", { text: `${labels.repair[event.status] || event.status} · ${event.summary}` }),
      ),
    );
    replace(
      $("repair-history"),
      ...(nodes.length ? nodes : [el("p", { className: "muted", text: "暂无修复记录。" })]),
    );
  }

  function openDialog(id) {
    const dialog = $(id);
    if (dialog && typeof dialog.showModal === "function") dialog.showModal();
  }

  function closeDialog(id) {
    const dialog = $(id);
    if (dialog?.open) dialog.close();
  }

  function setSubmitting(form, busy) {
    const submit = form.querySelector('button[type="submit"]');
    if (submit) submit.disabled = busy;
    form.setAttribute("aria-busy", busy ? "true" : "false");
  }

  async function perform(form, path, options, successMessage) {
    setSubmitting(form, true);
    try {
      const result = await api(path, options);
      showToast(successMessage);
      return result;
    } catch (error) {
      showToast(error.message, true);
      return null;
    } finally {
      setSubmitting(form, false);
    }
  }

  function fillCaseDefaults() {
    const meta = state.meta;
    if (!meta) return;
    const environment = meta.defaultEnvironment || {};
    const code = meta.currentCode || {};
    $("env-id").value = `local-${environment.os || "unknown"}-${environment.arch || "unknown"}`;
    $("env-os").value = environment.os || "";
    $("env-arch").value = environment.arch || "";
    $("env-go").value = environment.goVersion || "";
    $("env-service").value = environment.serviceVersion || "";
    $("env-host").value = environment.host || "";
    $("report-revision").value = code.revision || "";
    $("report-branch").value = code.branch || "";
    $("report-dirty").checked = Boolean(code.dirty);
  }

  function fillEnvironmentSelect(select) {
    clear(select);
    select.append(el("option", { value: "", text: "当前环境（默认）" }));
    for (const environment of state.current?.environments || []) {
      select.append(
        el("option", {
          value: environment.id,
          text: environmentLabel(environment),
        }),
      );
    }
    const latest = state.current?.environments?.[state.current.environments.length - 1];
    if (latest) select.value = latest.id;
  }

  function fillRetrySelect(select) {
    clear(select);
    select.append(el("option", { value: "", text: "自动对比上一次尝试" }));
    const attempts = state.current?.attempts || [];
    for (const attempt of attempts) {
      select.append(
        el("option", {
          value: attempt.id,
          text: `${attempt.name || attempt.id} · ${labels.outcome[attempt.outcome] || attempt.outcome}`,
        }),
      );
    }
    if (attempts.length) select.value = attempts[attempts.length - 1].id;
  }

  function fillEvidenceAttemptSelect(select) {
    clear(select);
    select.append(el("option", { value: "", text: "不关联具体尝试" }));
    for (const attempt of state.current?.attempts || []) {
      select.append(
        el("option", {
          value: attempt.id,
          text: `${attempt.name || attempt.id} · ${labels.outcome[attempt.outcome] || attempt.outcome}`,
        }),
      );
    }
  }

  function environmentFromForm() {
    const value = (id) => $(id).value.trim();
    return {
      id: value("env-id"),
      os: value("env-os"),
      arch: value("env-arch"),
      goVersion: value("env-go"),
      serviceVersion: value("env-service"),
      host: value("env-host"),
    };
  }

  async function submitCase(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const report = {
      message: $("report-message").value.trim(),
      errorType: $("report-error-type").value.trim(),
      signature: $("report-signature").value.trim(),
      stackTrace: $("report-stack").value,
      environment: environmentFromForm(),
      code: {
        revision: $("report-revision").value.trim(),
        branch: $("report-branch").value.trim(),
        dirty: $("report-dirty").checked,
      },
    };
    const result = await perform(form, "/api/cases", {
      method: "POST",
      body: JSON.stringify(report),
    }, "失败记录已保存，旧版本分析会自动过期。");
    if (!result) return;
    closeDialog("case-dialog");
    form.reset();
    await loadCases(result.id);
  }

  async function submitAttempt(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const item = state.current;
    if (!item) return;
    const environmentId = $("attempt-env").value;
    const environment = (item.environments || []).find((entry) => entry.id === environmentId) || {};
    const evidenceContent = $("attempt-evidence-content").value.trim();
    const evidence = evidenceContent
      ? [
          {
            kind: $("attempt-evidence-kind").value,
            summary: `${$("attempt-name").value.trim() || "尝试"} 证据`,
            content: evidenceContent,
          },
        ]
      : [];
    const attempt = {
      name: $("attempt-name").value.trim(),
      step: $("attempt-step").value.trim(),
      outcome: $("attempt-outcome").value,
      errorText: $("attempt-error").value.trim(),
      durationMs: Number($("attempt-duration").value || 0),
      retryOf: $("attempt-retry").value,
      environment,
      evidence,
    };
    const result = await perform(form, `/api/cases/${encodeURIComponent(item.id)}/attempts`, {
      method: "POST",
      body: JSON.stringify(attempt),
    }, "尝试与差异已写入 JSON。");
    if (!result) return;
    closeDialog("attempt-dialog");
    form.reset();
    await loadCases(item.id);
  }

  async function submitEvidence(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const item = state.current;
    if (!item) return;
    const evidence = {
      attemptId: $("evidence-attempt").value,
      kind: $("evidence-kind").value,
      summary: $("evidence-summary").value.trim(),
      content: $("evidence-content").value.trim(),
    };
    const result = await perform(form, `/api/cases/${encodeURIComponent(item.id)}/evidence`, {
      method: "POST",
      body: JSON.stringify(evidence),
    }, "证据已追加，旧证据保持不变。");
    if (!result) return;
    closeDialog("evidence-dialog");
    form.reset();
    await loadCases(item.id);
  }

  async function submitRepair(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const item = state.current;
    if (!item) return;
    const result = await perform(form, `/api/cases/${encodeURIComponent(item.id)}/repair`, {
      method: "PATCH",
      body: JSON.stringify({
        status: $("repair-status").value,
        summary: $("repair-summary").value.trim(),
      }),
    }, "修复状态已更新。");
    if (result) await loadCases(item.id);
  }

  async function submitCode(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const result = await perform(form, "/api/code", {
      method: "PUT",
      body: JSON.stringify({
        revision: $("code-revision").value.trim(),
        branch: $("code-branch").value.trim(),
        dirty: $("code-dirty").checked,
      }),
    }, "当前代码版本已切换，旧分析标记为过期。");
    if (!result) return;
    await loadMeta();
    await loadCases();
  }

  async function reanalyze() {
    const item = state.current;
    if (!item) return;
    const button = $("reanalyze-btn");
    button.disabled = true;
    try {
      await api(`/api/cases/${encodeURIComponent(item.id)}/reanalyze`, {
        method: "POST",
        body: "{}",
      });
      showToast("已基于当前代码版本重新分析。");
      await loadCases(item.id);
    } catch (error) {
      showToast(error.message, true);
    } finally {
      button.disabled = false;
    }
  }

  function downloadCurrent() {
    const item = state.current;
    if (item) window.location.assign(`/api/cases/${encodeURIComponent(item.id)}/download`);
  }

  function bindEvents() {
    $("new-case-btn").addEventListener("click", () => {
      const form = $("case-form");
      if (form) form.reset();
      fillCaseDefaults();
      openDialog("case-dialog");
    });
    $("empty-new-case").addEventListener("click", () => {
      const form = $("case-form");
      if (form) form.reset();
      fillCaseDefaults();
      openDialog("case-dialog");
    });
    $("add-attempt-btn").addEventListener("click", () => {
      const form = $("attempt-form");
      form.reset();
      fillEnvironmentSelect($("attempt-env"));
      fillRetrySelect($("attempt-retry"));
      openDialog("attempt-dialog");
    });
    $("add-evidence-btn").addEventListener("click", () => {
      const form = $("evidence-form");
      form.reset();
      fillEvidenceAttemptSelect($("evidence-attempt"));
      openDialog("evidence-dialog");
    });
    $("case-form").addEventListener("submit", submitCase);
    $("attempt-form").addEventListener("submit", submitAttempt);
    $("evidence-form").addEventListener("submit", submitEvidence);
    $("repair-form").addEventListener("submit", submitRepair);
    $("code-form").addEventListener("submit", submitCode);
    $("reanalyze-btn").addEventListener("click", reanalyze);
    $("download-btn").addEventListener("click", downloadCurrent);
    for (const button of document.querySelectorAll("[data-close]")) {
      button.addEventListener("click", () => closeDialog(button.dataset.close));
    }
  }

  async function init() {
    bindEvents();
    try {
      await loadMeta();
      await loadCases();
    } catch (error) {
      showToast(`初始化失败：${error.message}`, true);
      renderMetaLine();
      renderCaseList();
      renderCase();
    }
  }

  init();
})();
