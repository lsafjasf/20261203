(() => {
  "use strict";

  const phases = ["detected", "triage", "mitigation", "recovery", "resolved"];
  const phaseLabels = {
    detected: "发现",
    triage: "分级研判",
    mitigation: "处置止损",
    recovery: "恢复验证",
    resolved: "关闭复盘",
  };
  const severityLabels = {
    SEV1: "SEV1 · 全局",
    SEV2: "SEV2 · 严重",
    SEV3: "SEV3 · 局部",
  };
  const stepStatusLabels = {
    pending: "待执行",
    failed: "失败",
    succeeded: "已成功",
  };
  const workflowLabels = {
    not_started: "尚未执行",
    running: "存在待执行步骤",
    partial_failure: "部分失败",
    completed: "全部完成",
  };

  const state = {
    incidents: [],
    current: null,
    panel: "checklist",
    requesting: false,
  };

  const byId = (id) => document.getElementById(id);
  const escapeHTML = (value) => String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
  const formatTime = (value) => {
    if (!value) return "—";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "—";
    return new Intl.DateTimeFormat("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(date);
  };
  const severityClass = (severity) => severity === "SEV1" ? "" : severity.toLowerCase();
  const phaseIndex = (phase) => phases.indexOf(phase);

  async function api(path, options = {}) {
    const request = { ...options, headers: { "Content-Type": "application/json", ...(options.headers || {}) } };
    const response = await fetch(path, request);
    let payload = null;
    const contentType = response.headers.get("content-type") || "";
    if (contentType.includes("application/json")) {
      payload = await response.json();
    }
    if (!response.ok) {
      const message = payload?.error?.message || `请求失败（HTTP ${response.status}）`;
      throw new Error(message);
    }
    return payload;
  }

  function setFlash(message, isError = false) {
    const node = byId("flash");
    node.textContent = message;
    node.classList.toggle("is-error", isError);
    node.hidden = !message;
    if (message) window.clearTimeout(setFlash.timer);
    setFlash.timer = window.setTimeout(() => { node.hidden = true; }, 6500);
  }

  function toast(message, isError = false) {
    const node = byId("toast");
    node.textContent = message;
    node.classList.toggle("is-error", isError);
    node.hidden = false;
    window.clearTimeout(toast.timer);
    toast.timer = window.setTimeout(() => { node.hidden = true; }, 5000);
  }

  function setBusy(busy) {
    state.requesting = busy;
    document.querySelectorAll("button").forEach((button) => {
      if (button.dataset.keepEnabled === "true") return;
      button.disabled = busy || button.dataset.disabledByState === "true";
    });
    document.querySelectorAll("select, input, textarea").forEach((field) => {
      if (field.dataset.keepEnabled === "true") return;
      field.disabled = busy;
    });
  }

  async function run(action) {
    if (state.requesting) return;
    setBusy(true);
    try {
      await action();
    } catch (error) {
      setFlash(error.message || String(error), true);
      toast(error.message || String(error), true);
      if (state.current) renderIncident();
    } finally {
      setBusy(false);
      restoreStateDisabled();
    }
  }

  function restoreStateDisabled() {
    document.querySelectorAll("[data-disabled-by-state]").forEach((node) => {
      node.disabled = node.dataset.disabledByState === "true";
    });
  }

  async function loadIncidents() {
    state.incidents = await api("/api/incidents");
    renderIncidentList();
  }

  async function selectIncident(id, preserveFlash = false) {
    if (id === state.current?.id && preserveFlash) return;
    state.current = await api(`/api/incidents/${encodeURIComponent(id)}`);
    renderIncidentList();
    renderIncident();
    await renderPlaybook();
  }

  async function refreshCurrent() {
    if (!state.current) return;
    await loadIncidents();
    const exists = state.incidents.some((incident) => incident.id === state.current.id);
    if (!exists) {
      state.current = null;
      renderIncident();
      return;
    }
    state.current = await api(`/api/incidents/${encodeURIComponent(state.current.id)}`);
    renderIncident();
    await renderPlaybook();
  }

  function renderIncidentList() {
    const list = byId("incidentList");
    if (!state.incidents.length) {
      list.innerHTML = '<p class="sidebar-foot">暂无事故。创建后会显示在这里。</p>';
      return;
    }
    list.innerHTML = state.incidents.map((incident) => {
      const active = incident.id === state.current?.id;
      const openTasks = incident.tasks.filter((task) => task.active && task.status === "pending").length;
      return `
        <button class="incident-item${active ? " is-active" : ""}" type="button" data-incident-id="${escapeHTML(incident.id)}">
          <span class="incident-item-top">
            <span class="severity-badge ${severityClass(incident.severity)}">${escapeHTML(incident.severity)}</span>
            <small>${escapeHTML(phaseLabels[incident.phase] || incident.phase)}</small>
          </span>
          <strong>${escapeHTML(incident.title)}</strong>
          <small>${openTasks} 个待办 · 版本 ${escapeHTML(incident.revision)}</small>
        </button>`;
    }).join("");
  }

  function renderIncident() {
    const view = byId("incidentView");
    const empty = byId("emptyState");
    const incident = state.current;
    if (!incident) {
      view.hidden = true;
      empty.hidden = false;
      return;
    }
    empty.hidden = true;
    view.hidden = false;
    byId("incidentId").textContent = incident.id;
    byId("incidentHeading").textContent = incident.title;
    byId("incidentUpdated").textContent = `最近更新 ${formatTime(incident.updatedAt)}`;
    byId("incidentRevision").textContent = String(incident.revision);
    renderSeverityOptions(incident.severity);
    renderPhaseOptions(incident.phase);
    renderPhaseTrack(incident.phase);
    renderTasks(incident);
    renderWorkflow(incident);
    renderPanel();
  }

  function renderSeverityOptions(severity) {
    const select = byId("severitySelect");
    select.innerHTML = Object.entries(severityLabels).map(([value, label]) =>
      `<option value="${value}"${value === severity ? " selected" : ""}>${label}</option>`
    ).join("");
  }

  function renderPhaseOptions(current) {
    const select = byId("phaseSelect");
    const currentIndex = phaseIndex(current);
    select.innerHTML = phases.map((phase, index) => {
      const isCurrent = index === currentIndex;
      const isNext = index === currentIndex + 1;
      return `<option value="${phase}"${isCurrent ? " selected" : ""}${isCurrent || isNext ? "" : " disabled"}>${phaseLabels[phase]}${isCurrent ? "（当前）" : isNext ? "（下一步）" : ""}</option>`;
    }).join("");
    select.dataset.disabledByState = currentIndex === phases.length - 1 ? "true" : "false";
    select.disabled = select.dataset.disabledByState === "true";
  }

  function renderPhaseTrack(current) {
    const currentIndex = phaseIndex(current);
    byId("phaseTrack").innerHTML = phases.map((phase, index) => {
      const className = index < currentIndex ? "is-past" : index === currentIndex ? "is-current" : "";
      return `<div class="phase-node ${className}">
        <span>${index + 1}</span>
        <strong>${phaseLabels[phase]}</strong>
      </div>`;
    }).join("");
  }

  function renderTasks(incident) {
    const activeTasks = incident.tasks.filter((task) => task.active);
    const historicalTasks = incident.tasks.filter((task) => !task.active);
    const open = activeTasks.filter((task) => task.status === "pending").length;
    const done = activeTasks.length - open;
    byId("taskCount").textContent = `${done}/${activeTasks.length}`;
    byId("taskList").innerHTML = activeTasks.length
      ? activeTasks.map((task) => taskCard(task, incident, false)).join("")
      : '<div class="suggestion-card"><h4>当前等级没有任务</h4><p>调整事故等级后由服务端重新计算清单。</p></div>';
    byId("historicalSection").hidden = historicalTasks.length === 0;
    byId("historicalTasks").innerHTML = historicalTasks.map((task) => taskCard(task, incident, true)).join("");
  }

  function taskCard(task, incident, historical) {
    const completed = task.status === "completed";
    const phaseReady = phaseIndex(incident.phase) >= phaseIndex(task.phase);
    const irreversibleTag = task.irreversible ? '<span class="tag is-irreversible">不可逆动作</span>' : "";
    const lockTag = completed ? '<span class="tag is-locked">已锁定</span>' : "";
    const noteLocked = task.noteLocked;
    const evidenceValue = escapeHTML(task.evidence);
    const ownerValue = escapeHTML(task.owner);
    const noteValue = escapeHTML(task.manualNote || "");
    const fields = completed
      ? `<div class="task-fields">
          <label><span>负责人</span><input value="${ownerValue}" disabled data-disabled-by-state="true"></label>
          <label><span>完成证据</span><textarea rows="2" disabled data-disabled-by-state="true">${evidenceValue}</textarea></label>
        </div>`
      : `<div class="task-fields">
          <label><span>负责人</span><input id="owner-${escapeHTML(task.id)}" value="${ownerValue}" maxlength="80" placeholder="填写负责人"></label>
          <label><span>完成证据</span><textarea id="evidence-${escapeHTML(task.id)}" rows="2" maxlength="2000" placeholder="证据链接、指标或验证结果">${evidenceValue}</textarea></label>
        </div>`;
    let noteBlock = "";
    if (noteLocked) {
      noteBlock = `<div class="note-view"><strong>人工备注已锁定</strong><br>${noteValue}</div>`;
    } else if (!completed) {
      noteBlock = `<div class="task-note">
        <label><span>人工备注（保存后锁定）</span><textarea id="note-${escapeHTML(task.id)}" rows="2" maxlength="500" placeholder="可选：记录现场判断或人工信息"></textarea></label>
      </div>`;
    }
    const guard = completed
      ? `<span class="lock-line">✓ 完成于 ${formatTime(task.completedAt)}，负责人与证据不可再修改</span>`
      : `<span class="guard-line ${phaseReady ? "" : "is-blocked"}">${phaseReady ? "阶段校验通过" : `需进入“${phaseLabels[task.phase]}”阶段`}${task.irreversible ? " · 需输入不可逆确认口令" : ""}</span>`;
    const actions = completed
      ? `<div class="task-actions"><div class="task-actions-left">${guard}</div><div class="task-version">任务版本 v${escapeHTML(task.version)}</div></div>`
      : `<div class="task-actions">
          <div class="task-actions-left">${guard}</div>
          <div class="task-actions-right">
            <button class="secondary-button" type="button" data-action="save-task" data-task-id="${escapeHTML(task.id)}">保存字段</button>
            <button class="primary-button" type="button" data-action="complete-task" data-task-id="${escapeHTML(task.id)}">标记完成</button>
          </div>
        </div>`;
    return `
      <article class="task-card${completed ? " is-completed" : ""}${historical ? " is-inactive" : ""}" data-task-id="${escapeHTML(task.id)}">
        <div class="task-top">
          <div class="task-title-block">
            <span class="task-check${completed ? " is-done" : ""}" aria-hidden="true">${completed ? "✓" : ""}</span>
            <div>
              <h4>${escapeHTML(task.title)}</h4>
              <div class="task-tags">
                <span class="tag">${phaseLabels[task.phase]}</span>
                ${irreversibleTag}
                ${lockTag}
                ${historical ? '<span class="tag">历史保留</span>' : ""}
              </div>
            </div>
          </div>
          <span class="task-version">任务版本 v${escapeHTML(task.version)}</span>
        </div>
        ${fields}
        ${noteBlock}
        ${actions}
      </article>`;
  }

  function renderWorkflow(incident) {
    const workflow = incident.workflow || { status: "not_started", steps: [] };
    const failed = workflow.steps.filter((step) => step.status === "failed").length;
    byId("workflowCount").textContent = failed ? `${failed} 失败` : "";
    byId("workflowStatus").innerHTML = `
      <div class="workflow-state">
        <span class="state-orb ${escapeHTML(workflow.status)}"></span>
        <div>
          <strong>${escapeHTML(workflowLabels[workflow.status] || workflow.status)}</strong>
          <small>${workflow.lastRunAt ? `上次执行 ${formatTime(workflow.lastRunAt)}` : "尚未调用外部 mock"}</small>
        </div>
      </div>
      <div class="task-version">最近动作：${escapeHTML(workflow.lastAction || "—")}</div>`;
    byId("workflowSteps").innerHTML = workflow.steps.map((step, index) => {
      const receipt = step.receipt
        ? `<div class="step-receipt">回执 <code>${escapeHTML(step.receipt.reference)}</code> · ${escapeHTML(step.receipt.message || "")}</div>`
        : "";
      return `
        <article class="workflow-step status-${escapeHTML(step.status)}">
          <div class="step-top">
            <div class="step-name">
              <span class="step-index">${String(index + 1).padStart(2, "0")}</span>
              <strong>${escapeHTML(step.name)}</strong>
            </div>
            <span class="step-status ${escapeHTML(step.status)}">${escapeHTML(stepStatusLabels[step.status] || step.status)}</span>
          </div>
          <div class="step-detail">
            <span>幂等键 <code>${escapeHTML(step.idempotencyKey)}</code></span>
            <span>尝试 ${escapeHTML(step.attempts)} 次</span>
            <span>更新 ${formatTime(step.updatedAt)}</span>
          </div>
          ${step.lastError ? `<div class="step-error">${escapeHTML(step.lastError)}</div>` : ""}
          ${receipt}
        </article>`;
    }).join("");

    const execute = byId("executeWorkflow");
    const retry = byId("retryWorkflow");
    const hasPending = workflow.steps.some((step) => step.status === "pending");
    execute.hidden = workflow.status === "completed" || workflow.status === "partial_failure";
    execute.dataset.disabledByState = String(hasPending || workflow.status === "not_started" ? "false" : "true");
    execute.textContent = hasPending ? "继续待执行步骤" : "执行外联步骤";
    retry.hidden = failed === 0;
    retry.dataset.disabledByState = "false";
    api("/api/mock/actions").then((actions) => {
      byId("mockActionCount").textContent = String(actions.length);
      byId("mockHint").textContent = actions.length
        ? `其中通知 ${actions.filter((action) => action.kind === "notification").length} 条，工单 ${actions.filter((action) => action.kind === "ticket").length} 条`
        : "重复执行不会新增记录";
    }).catch(() => {});
  }

  function renderPanel() {
    document.querySelectorAll(".tab").forEach((tab) => {
      tab.classList.toggle("is-active", tab.dataset.panel === state.panel);
    });
    document.querySelectorAll(".panel").forEach((panel) => {
      const visible = panel.id === `${state.panel}Panel`;
      panel.hidden = !visible;
      panel.classList.toggle("is-active", visible);
    });
  }

  async function renderPlaybook() {
    if (!state.current) {
      byId("suggestionList").innerHTML = "";
      byId("templateList").innerHTML = "";
      return;
    }
    const incidentId = state.current.id;
    const [suggestions, templates] = await Promise.all([
      api(`/api/incidents/${encodeURIComponent(incidentId)}/suggestions`),
      api(`/api/incidents/${encodeURIComponent(incidentId)}/notification-templates`),
    ]);
    if (!state.current || state.current.id !== incidentId) return;
    byId("suggestionList").innerHTML = suggestions.map((suggestion) => `
      <article class="suggestion-card">
        <h4>${escapeHTML(suggestion.title)}</h4>
        <p>${escapeHTML(suggestion.detail)}</p>
        <small>${escapeHTML(phaseLabels[suggestion.phase])} · P${escapeHTML(suggestion.priority)}</small>
      </article>`).join("");
    byId("templateList").innerHTML = templates.map((template) => `
      <article class="template-card">
        <div class="template-card-top">
          <h4>${escapeHTML(template.subject.replace("{{incident}}", state.current.title))}</h4>
          <span class="channel-badge">${escapeHTML(template.channel)}</span>
        </div>
        <div class="template-subject">${escapeHTML(template.severity)} 通知模板</div>
        <div class="template-body">${escapeHTML(template.body.replaceAll("{{incident}}", state.current.title))}</div>
      </article>`).join("");
  }

  async function applyIncident(incident, message) {
    state.current = incident;
    renderIncident();
    await loadIncidents();
    renderIncidentList();
    if (message) setFlash(message);
    await renderPlaybook();
  }

  function bindEvents() {
    byId("newIncidentToggle").addEventListener("click", () => {
      const form = byId("createForm");
      form.hidden = !form.hidden;
      byId("newIncidentToggle").setAttribute("aria-expanded", String(!form.hidden));
      if (!form.hidden) byId("incidentTitle").focus();
    });
    byId("emptyCreateButton").addEventListener("click", () => {
      const form = byId("createForm");
      form.hidden = false;
      byId("newIncidentToggle").setAttribute("aria-expanded", "true");
      byId("incidentTitle").focus();
    });
    byId("createForm").addEventListener("submit", (event) => {
      event.preventDefault();
      run(async () => {
        const title = byId("incidentTitle").value.trim();
        const severity = byId("incidentSeverity").value;
        const incident = await api("/api/incidents", {
          method: "POST",
          body: JSON.stringify({ title, severity }),
        });
        byId("createForm").hidden = true;
        byId("newIncidentToggle").setAttribute("aria-expanded", "false");
        state.current = incident;
        await loadIncidents();
        renderIncident();
        await renderPlaybook();
        setFlash(`已创建 ${severity} 响应清单，共 ${incident.tasks.length} 项任务。`);
      });
    });
    byId("incidentList").addEventListener("click", (event) => {
      const button = event.target.closest("[data-incident-id]");
      if (!button) return;
      run(async () => {
        await selectIncident(button.dataset.incidentId);
        setFlash("");
      });
    });
    byId("severitySelect").addEventListener("change", (event) => {
      const severity = event.target.value;
      if (!state.current || severity === state.current.severity) return;
      run(async () => {
        const result = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/severity`, {
          method: "PATCH",
          body: JSON.stringify({ severity }),
        });
        const details = `新增 ${result.added.length}，移除 ${result.removed.length}，保留 ${result.preserved.length}`;
        await applyIncident(result.incident, `等级已调整为 ${severity}；清单重算完成：${details}。`);
        toast(`清单已按 ${severity} 重算`);
      });
    });
    byId("phaseSelect").addEventListener("change", (event) => {
      const phase = event.target.value;
      if (!state.current || phase === state.current.phase) return;
      run(async () => {
        const incident = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/phase`, {
          method: "PATCH",
          body: JSON.stringify({ phase }),
        });
        await applyIncident(incident, `响应阶段已推进到“${phaseLabels[phase]}”。`);
      });
    });
    document.querySelector(".tabs").addEventListener("click", (event) => {
      const tab = event.target.closest(".tab");
      if (!tab) return;
      state.panel = tab.dataset.panel;
      renderPanel();
    });
    byId("taskList").addEventListener("click", handleTaskAction);
    byId("historicalTasks").addEventListener("click", handleTaskAction);
    byId("executeWorkflow").addEventListener("click", () => {
      run(async () => {
        const failures = byId("simulateFailure").value.split(",").filter(Boolean);
        const result = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/workflow/execute`, {
          method: "POST",
          body: JSON.stringify({ simulateFailure: failures }),
        });
        const failed = result.incident.workflow.steps.filter((step) => step.status === "failed").length;
        await applyIncident(result.incident, failed
          ? `${failed} 个步骤失败；成功步骤不会重复执行，可点击“仅重试失败步骤”。`
          : "外联步骤全部完成，后续执行将直接跳过。");
      });
    });
    byId("retryWorkflow").addEventListener("click", () => {
      run(async () => {
        const result = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/workflow/retry`, {
          method: "POST",
          body: JSON.stringify({}),
        });
        const retried = result.retried.map((key) => key === "notify_oncall" ? "通知" : "建单").join("、") || "无";
        await applyIncident(result.incident, `已仅重试失败步骤：${retried}；已成功步骤保持跳过。`);
      });
    });
  }

  function handleTaskAction(event) {
    const button = event.target.closest("[data-action][data-task-id]");
    if (!button || !state.current) return;
    const task = state.current.tasks.find((candidate) => candidate.id === button.dataset.taskId);
    if (!task) return;
    if (button.dataset.action === "save-task") {
      run(async () => {
        const owner = byId(`owner-${task.id}`)?.value ?? task.owner;
        const evidence = byId(`evidence-${task.id}`)?.value ?? task.evidence;
        const noteField = byId(`note-${task.id}`);
        const body = { owner, evidence };
        if (noteField && noteField.value.trim()) body.manualNote = noteField.value;
        const incident = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/tasks/${encodeURIComponent(task.id)}`, {
          method: "PATCH",
          body: JSON.stringify(body),
        });
        await applyIncident(incident, "负责人、证据与备注已保存；人工备注现已锁定。");
      });
      return;
    }
    if (button.dataset.action === "complete-task") {
      run(async () => {
        const owner = byId(`owner-${task.id}`)?.value ?? task.owner;
        const evidence = byId(`evidence-${task.id}`)?.value ?? task.evidence;
        const note = byId(`note-${task.id}`)?.value ?? "";
        let confirmToken = "";
        if (task.irreversible) {
          const token = `CONFIRM-${task.key.toUpperCase()}`;
          confirmToken = window.prompt(`不可逆动作确认\n请输入口令：${token}`, "") || "";
          if (!confirmToken) return;
        }
        const incident = await api(`/api/incidents/${encodeURIComponent(state.current.id)}/tasks/${encodeURIComponent(task.id)}/complete`, {
          method: "POST",
          body: JSON.stringify({ owner, evidence, confirmToken, manualNote: note }),
        });
        await applyIncident(incident, "任务已完成并锁定负责人、完成证据与人工备注。");
      });
    }
  }

  async function init() {
    bindEvents();
    renderIncident();
    try {
      await loadIncidents();
      if (state.incidents.length) {
        await selectIncident(state.incidents[0].id);
      }
    } catch (error) {
      setFlash(`初始化失败：${error.message}`, true);
    }
  }

  init();
})();
