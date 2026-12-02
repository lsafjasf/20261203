"use strict";

const state = {
  tasks: [],
  models: [],
  versions: [],
  activeVersion: "",
  decisions: [],
  visibleDecisions: [],
  selectedId: "",
  task: "code",
  context: 32000,
  cost: 0.20,
  simulateFailure: false,
  stats: { decisions_total: 0, fallbacks_used: 0 },
  compare: { left: "", right: "" },
  searchTimer: null,
};

const $ = (id) => document.getElementById(id);
const modelMap = new Map();
const taskMap = new Map();

document.addEventListener("DOMContentLoaded", init);

async function init() {
  bindControls();
  try {
    const bootstrap = await api("/api/bootstrap");
    state.tasks = bootstrap.tasks || [];
    state.models = bootstrap.models || [];
    state.versions = bootstrap.policies?.versions || [];
    state.activeVersion = bootstrap.active_version || bootstrap.policies?.active_version || "";
    state.stats = bootstrap.stats || { decisions_total: 0, fallbacks_used: 0 };
    state.decisions = bootstrap.decisions || [];
    state.tasks.forEach((task) => taskMap.set(task.id, task));
    state.models.forEach((model) => modelMap.set(model.id, model));

    renderVersionOptions();
    renderFilterOptions();
    renderTasks();
    renderHealthFleet();
    renderWeights();
    renderStats();
    syncContextUI();
    syncCostUI();
    await loadHistory(true);
    if (state.visibleDecisions.length > 0) {
      showDecision(state.visibleDecisions[0]);
    }
    if (state.visibleDecisions.length >= 2) {
      compareDecisions();
    }
  } catch (error) {
    toast(error.message || "初始化失败", true);
  }
}

function bindControls() {
  $("routeForm").addEventListener("submit", submitRoute);

  $("taskGrid").addEventListener("click", (event) => {
    const button = event.target.closest(".task-option");
    if (!button) return;
    state.task = button.dataset.task;
    renderTasks();
    renderWeights();
  });

  $("contextRange").addEventListener("input", (event) => {
    state.context = Number(event.target.value);
    syncContextUI();
  });

  $("contextPresets").addEventListener("click", (event) => {
    const button = event.target.closest("button[data-context]");
    if (!button) return;
    state.context = Number(button.dataset.context);
    $("contextRange").value = state.context;
    syncContextUI();
  });

  $("costRange").addEventListener("input", (event) => {
    state.cost = Number(event.target.value);
    syncCostUI();
  });

  $("costPresets").addEventListener("click", (event) => {
    const button = event.target.closest("button[data-cost]");
    if (!button) return;
    state.cost = Number(button.dataset.cost);
    $("costRange").value = state.cost;
    syncCostUI();
  });

  $("simulateFailure").addEventListener("change", (event) => {
    state.simulateFailure = event.target.checked;
  });

  $("versionSelect").addEventListener("change", async (event) => {
    const version = event.target.value;
    try {
      const result = await api("/api/policy", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ version }),
      });
      state.activeVersion = result.active_version;
      state.versions = result.policies.versions;
      renderVersionOptions();
      renderWeights();
      renderHealthFleet();
      toast(`已切换至 ${version} · ${policyName(version)}，历史决策完整保留。`);
    } catch (error) {
      event.target.value = state.activeVersion;
      toast(error.message || "版本切换失败", true);
    }
  });

  $("historySearch").addEventListener("input", () => {
    window.clearTimeout(state.searchTimer);
    state.searchTimer = window.setTimeout(() => loadHistory(), 240);
  });

  $("historyVersion").addEventListener("change", () => loadHistory());
  $("historyTask").addEventListener("change", () => loadHistory());
  $("clearFilters").addEventListener("click", () => {
    $("historySearch").value = "";
    $("historyVersion").value = "";
    $("historyTask").value = "";
    loadHistory();
  });

  $("historyList").addEventListener("click", (event) => {
    const row = event.target.closest(".history-item");
    if (!row) return;
    const decision = state.visibleDecisions.find((item) => item.id === row.dataset.id);
    if (!decision) return;
    showDecision(decision);
    $("decisionContent").scrollIntoView({ behavior: "smooth", block: "start" });
  });

  $("compareButton").addEventListener("click", compareDecisions);
  $("leftDecision").addEventListener("change", (event) => {
    state.compare.left = event.target.value;
  });
  $("rightDecision").addEventListener("change", (event) => {
    state.compare.right = event.target.value;
  });

  document.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      $("historySearch").focus();
    }
  });
}

async function api(path, options = {}) {
  const response = await fetch(path, options);
  const body = await response.json().catch(() => null);
  if (!response.ok) {
    throw new Error(body?.message || body?.error || `请求失败 (${response.status})`);
  }
  return body;
}

function activePolicy() {
  return state.versions.find((policy) => policy.id === state.activeVersion) || state.versions[0];
}

function policyName(id) {
  return state.versions.find((policy) => policy.id === id)?.name || id;
}

function renderVersionOptions() {
  const select = $("versionSelect");
  select.innerHTML = state.versions
    .map((policy) => `<option value="${escapeHTML(policy.id)}">${escapeHTML(policy.id.toUpperCase())} · ${escapeHTML(policy.name)}</option>`)
    .join("");
  select.value = state.activeVersion;
  const policy = activePolicy();
  $("versionTagline").textContent = policy?.tagline || policy?.name || "";
  $("weightVersion").textContent = `${state.activeVersion} ${policy?.name || ""}`;
}

function renderTasks() {
  $("taskGrid").innerHTML = state.tasks
    .map((task) => `
      <button class="task-option ${task.id === state.task ? "selected" : ""}"
        type="button" data-task="${escapeHTML(task.id)}"
        style="--task-accent:${escapeHTML(task.accent)}">
        <span class="task-dot"></span>
        <strong>${escapeHTML(task.name)}</strong>
        <small>${escapeHTML(task.description)}</small>
      </button>`)
    .join("");
}

function renderWeights() {
  const policy = activePolicy();
  const weights = policy?.task_weights?.[state.task];
  if (!weights) {
    $("weightBars").innerHTML = "";
    return;
  }
  const rows = [
    ["质量", weights.quality, "var(--teal)"],
    ["成本", weights.cost, "var(--amber)"],
    ["延迟", weights.latency, "var(--blue)"],
    ["健康度", weights.health, "var(--violet)"],
  ];
  $("weightBars").innerHTML = rows
    .map(([label, value, color]) => `
      <div class="weight-row">
        <label>${label}</label>
        <div class="bar-track"><div class="bar-fill" style="width:${(value * 100).toFixed(1)}%;--bar-color:${color}"></div></div>
        <span>${Math.round(value * 100)}%</span>
      </div>`)
    .join("");
  $("weightVersion").textContent = `${state.activeVersion} ${policy?.name || ""}`;
}

function renderHealthFleet() {
  $("fleetList").innerHTML = state.models
    .map((model) => `
      <div class="fleet-row" title="${escapeHTML(model.summary)}">
        <i class="health-dot ${escapeHTML(model.health.status)}"></i>
        <span class="fleet-name">${escapeHTML(model.name)}</span>
        <span class="fleet-meta">${Math.round(model.health.score)} / ${model.latency_ms}ms</span>
      </div>`)
    .join("");
}

function renderStats() {
  $("statDecisions").textContent = formatNumber(state.stats.decisions_total || 0);
  $("statFallbacks").textContent = formatNumber(state.stats.fallbacks_used || 0);
  $("statModels").textContent = formatNumber(state.models.filter((model) => model.health.status !== "down").length);
}

function syncContextUI() {
  $("contextValue").textContent = `${formatNumber(state.context)} tokens`;
  $("contextRange").value = state.context;
  updateRangeProgress();
  const active = [...$("contextPresets").querySelectorAll("button")].find(
    (button) => Number(button.dataset.context) === state.context,
  );
  $("contextPresets").querySelectorAll("button").forEach((button) => button.classList.toggle("selected", button === active));
}

function syncCostUI() {
  $("costValue").textContent = formatMoney(state.cost);
  $("costRange").value = state.cost;
  updateRangeProgress();
  const active = [...$("costPresets").querySelectorAll("button")].find(
    (button) => Number(button.dataset.cost) === state.cost,
  );
  $("costPresets").querySelectorAll("button").forEach((button) => button.classList.toggle("selected", button === active));
}

function updateRangeProgress() {
  [
    ["contextRange", state.context, 1000, 500000],
    ["costRange", state.cost, 0.01, 0.50],
  ].forEach(([id, value, min, max]) => {
    const percent = ((value - min) / (max - min)) * 100;
    $(id).style.setProperty("--range-progress", `${Math.max(0, Math.min(100, percent))}%`);
  });
}

async function submitRoute(event) {
  event.preventDefault();
  const button = $("routeButton");
  const buttonTitle = button.querySelector(".button-copy strong");
  const buttonSubtitle = button.querySelector(".button-copy small");
  const previous = state.decisions.find((decision) => decision.request.task_type === state.task);
  button.disabled = true;
  buttonTitle.textContent = "正在评分并生成链路…";
  buttonSubtitle.textContent = "读取四因子与供应商健康快照";

  try {
    const result = await api("/api/route", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        task_type: state.task,
        context_tokens: state.context,
        cost_cap: state.cost,
        simulate_failure: state.simulateFailure,
      }),
    });
    const decision = result.decision;
    state.selectedId = decision.id;
    state.stats.decisions_total = (state.stats.decisions_total || 0) + 1;
    if (decision.fallback_used) state.stats.fallbacks_used = (state.stats.fallbacks_used || 0) + 1;
    renderStats();
    showDecision(decision);
    await loadHistory();

    const chainChanged = previous && (
      previous.primary !== decision.primary ||
      !sameArray(previous.fallback_chain, decision.fallback_chain)
    );
    if (chainChanged) {
      state.compare = { left: previous.id, right: decision.id };
      syncCompareSelection();
      await compareDecisions();
      toast("降级链或主模型已变化，历史对比已自动更新。");
    } else if (decision.status === "unroutable") {
      toast(decision.summary, true);
    } else if (decision.fallback_used) {
      toast(`主模型失败，已由 ${decision.selected_name} 接管。`);
    } else {
      toast(`已选择 ${decision.primary_name}，并保存本次决策。`);
    }
  } catch (error) {
    toast(error.message || "路由请求失败", true);
  } finally {
    button.disabled = false;
    buttonTitle.textContent = "运行路由决策";
    buttonSubtitle.textContent = "重新快照健康度并保存历史";
  }
}

function renderFilterOptions() {
  $("historyVersion").innerHTML = [
    '<option value="">全部版本</option>',
    ...state.versions.map((policy) => `<option value="${escapeHTML(policy.id)}">${escapeHTML(policy.id)} · ${escapeHTML(policy.name)}</option>`),
  ].join("");
  $("historyTask").innerHTML = [
    '<option value="">全部任务</option>',
    ...state.tasks.map((task) => `<option value="${escapeHTML(task.id)}">${escapeHTML(task.name)}</option>`),
  ].join("");
}

async function loadHistory(initial = false) {
  const params = new URLSearchParams({ limit: "200" });
  const query = $("historySearch").value.trim();
  const version = $("historyVersion").value;
  const task = $("historyTask").value;
  if (query) params.set("q", query);
  if (version) params.set("version", version);
  if (task) params.set("task", task);

  try {
    const result = await api(`/api/decisions?${params.toString()}`);
    state.visibleDecisions = result.decisions || [];
    if (!query && !version && !task) {
      state.decisions = state.visibleDecisions;
    }
    $("historyCount").textContent = formatNumber(result.count || 0);
    renderHistory(query || version || task);
    renderCompareOptions();
    if (initial && state.visibleDecisions.length >= 2) {
      syncCompareSelection();
    }
  } catch (error) {
    toast(error.message || "加载历史失败", true);
  }
}

function renderHistory(filtered) {
  const list = $("historyList");
  if (state.visibleDecisions.length === 0) {
    const emptyCopy = filtered
      ? "没有匹配当前条件的决策。尝试更换关键词或策略版本。"
      : "尚无历史决策。运行一次路由后，主选与降级链会自动写入 JSON。";
    list.innerHTML = `
      <div class="history-empty">
        <span>${filtered ? "⌕" : "∅"}</span>
        <p>${emptyCopy}</p>
      </div>`;
    return;
  }

  list.innerHTML = state.visibleDecisions
    .map((decision) => {
      const primary = modelByID(decision.primary);
      const activeModel = modelByID(decision.selected) || primary;
      const activeName = decision.selected_name || decision.primary_name;
      const chain = [];
      if (decision.primary_name) chain.push(`<span class="chain-chip primary">${escapeHTML(decision.primary_name)}</span>`);
      (decision.fallback_names || []).slice(0, 2).forEach((name) => {
        chain.push('<span class="chain-arrow">→</span>');
        chain.push(`<span class="chain-chip">${escapeHTML(name)}</span>`);
      });
      if ((decision.fallback_names || []).length > 2) {
        chain.push(`<span class="chain-chip">+${decision.fallback_names.length - 2}</span>`);
      }
      const selected = decision.id === state.selectedId ? "active" : "";
      return `
        <div class="history-item ${selected}" data-id="${escapeHTML(decision.id)}" role="button" tabindex="0">
          <div class="history-primary">
            <span class="history-avatar" style="--history-color:${escapeHTML(activeModel?.color || "#2dd4bf")}">${escapeHTML(initials(activeName || "?"))}</span>
            <div class="history-primary-copy">
              <strong>${escapeHTML(activeName || "无可用模型")}</strong>
              <small>${decision.fallback_used ? "接管自 " + escapeHTML(decision.primary_name) + " · " : ""}${escapeHTML(decision.policy_version)} · ${escapeHTML(taskName(decision.request.task_type))} · ${formatDateTime(decision.created_at)}</small>
            </div>
          </div>
          <div class="history-chain">${chain.join("")}</div>
          <div class="history-tags">
            <span class="history-tag version">${escapeHTML(decision.policy_name)}</span>
            <span class="history-tag">${formatTokens(decision.request.context_tokens)}</span>
            <span class="history-tag">${formatMoney(decision.request.cost_cap)}</span>
            ${decision.fallback_used ? '<span class="history-tag fallback">FALLBACK</span>' : ""}
          </div>
          <button class="history-action" type="button">查看决策</button>
        </div>`;
    })
    .join("");
}

function renderCompareOptions() {
  const decisions = state.visibleDecisions;
  const options = decisions.map((decision) => (
    `<option value="${escapeHTML(decision.id)}">${escapeHTML(decision.policy_version)} · ${escapeHTML(decision.primary_name)} · ${formatDateTime(decision.created_at)}</option>`
  ));
  $("leftDecision").innerHTML = options.join("");
  $("rightDecision").innerHTML = options.join("");
  if (decisions.length >= 2) {
    const leftExists = decisions.some((decision) => decision.id === state.compare.left);
    const rightExists = decisions.some((decision) => decision.id === state.compare.right);
    if (!leftExists) state.compare.left = decisions[1].id;
    if (!rightExists) state.compare.right = decisions[0].id;
  } else {
    state.compare.left = decisions[0]?.id || "";
    state.compare.right = "";
  }
  syncCompareSelection();
  $("compareButton").disabled = decisions.length < 2;
}

function syncCompareSelection() {
  $("leftDecision").value = state.compare.left;
  $("rightDecision").value = state.compare.right;
}

async function compareDecisions() {
  const left = $("leftDecision").value;
  const right = $("rightDecision").value;
  const resultBox = $("comparisonResult");
  if (!left || !right || left === right) {
    resultBox.innerHTML = `
      <div class="compare-placeholder">
        <span>⇄</span>
        <p>请选择两条不同的历史决策进行对比。</p>
      </div>`;
    return;
  }
  state.compare = { left, right };
  try {
    const result = await api(`/api/compare?left=${encodeURIComponent(left)}&right=${encodeURIComponent(right)}`);
    renderComparison(result.comparison);
  } catch (error) {
    resultBox.innerHTML = `
      <div class="compare-placeholder">
        <span>!</span>
        <p>${escapeHTML(error.message || "对比失败")}</p>
      </div>`;
  }
}

function renderComparison(comparison) {
  const left = comparison.left;
  const right = comparison.right;
  const added = comparison.added_models || [];
  const removed = comparison.removed_models || [];
  const shared = comparison.shared_models || [];
  const delta = [];
  added.forEach((name) => delta.push(`<span class="history-tag delta-added">+ ${escapeHTML(name)}</span>`));
  removed.forEach((name) => delta.push(`<span class="history-tag delta-removed">− ${escapeHTML(name)}</span>`));
  if (added.length === 0 && removed.length === 0) {
    delta.push(`<span class="history-tag">链路成员一致 · ${shared.length} 个共享候选</span>`);
  }
  $("comparisonResult").innerHTML = `
    <div class="comparison-content">
      <div class="compare-summary"><i></i><span>${escapeHTML(comparison.summary)}</span></div>
      <div class="compare-grid">
        ${comparisonSide("A · 基准", left)}
        ${comparisonSide("B · 对比", right)}
      </div>
      <div class="compare-delta">
        <div class="delta-group"><span>链路变化</span>${delta.join("")}</div>
      </div>
    </div>`;
}

function comparisonSide(label, decision) {
  const chain = [decision.primary_name, ...(decision.fallback_names || [])]
    .filter(Boolean)
    .map((name, index) => `<span class="chain-chip ${index === 0 ? "primary" : ""}">${escapeHTML(name)}</span>`)
    .join("");
  return `
    <div class="compare-side">
      <div class="compare-side-label"><span>${label}</span><span>${escapeHTML(decision.policy_version)}</span></div>
      <strong>${escapeHTML(decision.primary_name || "无可用模型")}</strong>
      <div class="compare-chain">${chain || '<span class="chain-chip">空链路</span>'}</div>
    </div>`;
}

function sameArray(left = [], right = []) {
  if (left.length !== right.length) return false;
  return left.every((item, index) => item === right[index]);
}

function showDecision(decision) {
  state.selectedId = decision.id;
  $("decisionEmpty").classList.add("hidden");
  $("decisionContent").classList.remove("hidden");
  updateSelectedHistory();

  const primary = modelByID(decision.primary);
  const selectedModel = decision.selected ? modelByID(decision.selected) : null;
  const activeModel = decision.fallback_used && selectedModel ? selectedModel : primary;
  const activeName = decision.fallback_used && decision.selected_name ? decision.selected_name : decision.primary_name;
  const activeScore = decision.candidates?.find((candidate) => candidate.model_id === (decision.selected || decision.primary)) ||
    decision.candidates?.find((candidate) => candidate.model_id === decision.primary);
  const status = decisionStatus(decision);
  $("decisionStatus").textContent = status.label;
  $("decisionStatus").className = `route-status ${status.className}`;
  $("decisionId").textContent = decision.id;
  $("decisionTime").textContent = formatDateTime(decision.created_at);
  $("primaryName").textContent = activeName || "无可用模型";
  $("primaryVendor").textContent = activeModel
    ? `${activeModel.vendor}${decision.fallback_used ? " · 接管自 " + decision.primary_name : ""} · ${taskName(decision.request.task_type)} · ${formatTokens(decision.request.context_tokens)} 上下文`
    : `${taskName(decision.request.task_type)} · 所有候选均未通过硬约束`;
  $("primaryAvatar").textContent = initials(activeName || "0");
  $("primaryAvatar").style.setProperty("--avatar-color", activeModel?.color || "#fb7185");
  $("primaryLabel").textContent = decision.fallback_used ? "ACTIVE MODEL · FALLBACK TAKEOVER" : "PRIMARY MODEL";
  $("primaryScore").textContent = activeScore ? Math.round(activeScore.total_score) : "—";
  $("decisionSummary").textContent = decision.summary || "本次请求没有生成有效路由。";
  $("factorGrid").innerHTML = renderFactors(decision, activeModel, activeScore);
  $("reasonList").innerHTML = (decision.reasons || []).map((reason, index) => (
    `<li><span>${String(index + 1).padStart(2, "0")}</span><p>${escapeHTML(reason)}</p></li>`
  )).join("");
  $("chainCount").textContent = decision.fallback_chain?.length
    ? `${decision.fallback_chain.length} 个降级候选`
    : "无降级候选";
  $("routePath").innerHTML = renderRoutePath(decision);
  $("candidateCount").textContent = `${decision.candidates?.length || 0} 个候选 · ${eligibleCount(decision)} 个可用`;
  $("candidateTable").innerHTML = renderCandidates(decision);
  $("attemptStrip").innerHTML = renderAttempts(decision);
  $("mockResponse").textContent = mockResponseText(decision);
}

function decisionStatus(decision) {
  if (decision.fallback_used) return { label: "FALLBACK TAKEOVER", className: "fallback" };
  if (decision.status === "failed") return { label: "ROUTE FAILED", className: "failed" };
  if (decision.status === "unroutable") return { label: "NO ELIGIBLE MODEL", className: "unroutable" };
  return { label: "ROUTED · SUCCESS", className: "" };
}

function renderFactors(decision, primary, candidate) {
  if (!candidate) {
    return [
      ["质量", "—", "无候选", 0, "var(--teal)"],
      ["成本", "—", "预算内无候选", 0, "var(--amber)"],
      ["延迟", "—", "健康候选为空", 0, "var(--blue)"],
      ["健康度", "—", "全部被淘汰", 0, "var(--violet)"],
    ].map(([label, value, note, score, color]) => factorCard(label, value, note, score, color)).join("");
  }
  const weights = decision.weights || {};
  const costUse = decision.request.cost_cap > 0
    ? `${(candidate.estimated_cost / decision.request.cost_cap * 100).toFixed(1)}% 预算`
    : "未设置预算";
  const health = primary?.health;
  return [
    ["质量", candidate.quality_raw.toFixed(1), `任务质量 · 权重 ${Math.round((weights.quality || 0) * 100)}%`, candidate.quality_score, "var(--teal)"],
    ["成本", formatMoney(candidate.estimated_cost), `${costUse} · 权重 ${Math.round((weights.cost || 0) * 100)}%`, candidate.cost_score, "var(--amber)"],
    ["延迟", `${Math.round(candidate.latency_raw)}ms`, `有效延迟 · 权重 ${Math.round((weights.latency || 0) * 100)}%`, candidate.latency_score, "var(--blue)"],
    ["健康度", `${Math.round(candidate.health_raw)}`, `${healthText(candidate.health_status)} · 成功率 ${((health?.success_rate || 0) * 100).toFixed(1)}%`, candidate.health_score, "var(--violet)"],
  ].map(([label, value, note, score, color]) => factorCard(label, value, note, score, color)).join("");
}

function factorCard(label, value, note, score, color) {
  const width = Math.max(0, Math.min(100, (score || 0) * 100));
  return `
    <div class="factor-card" style="--factor-color:${color}">
      <span class="factor-label">${escapeHTML(label)}<i></i></span>
      <strong class="factor-value">${escapeHTML(value)}</strong>
      <small class="factor-note">${escapeHTML(note)}</small>
      <div class="factor-track"><span style="width:${width.toFixed(1)}%"></span></div>
    </div>`;
}

function renderRoutePath(decision) {
  const ids = [decision.primary, ...(decision.fallback_chain || [])].filter(Boolean);
  if (ids.length === 0) {
    return '<div class="route-node"><span class="route-node-index">×</span><span class="route-node-copy"><strong>链路为空</strong><small>NO CANDIDATE</small></span></div>';
  }
  const names = [decision.primary_name, ...(decision.fallback_names || [])];
  const nodes = ids.map((id, index) => {
    const attempt = decision.attempts?.find((item) => item.model_id === id);
    const classes = [];
    if (index === 0) classes.push("primary");
    if (decision.fallback_used && decision.selected === id) classes.push("selected-fallback");
    if (attempt?.status === "failed") classes.push("failed");
    const model = modelByID(id);
    const score = decision.candidates?.find((candidate) => candidate.model_id === id)?.total_score;
    const role = index === 0 ? "P0 · 主选" : `F${index} · 降级`;
    const status = attempt ? (attempt.status === "success" ? `${attempt.latency_ms}ms ✓` : "FAILED") : `${Math.round(score || 0)} 分`;
    return `
      <div class="route-node ${classes.join(" ")}" title="${escapeHTML(model?.summary || "")}">
        <span class="route-node-index">${index === 0 ? "P0" : `F${index}`}</span>
        <span class="route-node-copy">
          <strong>${escapeHTML(names[index] || id)}</strong>
          <small>${escapeHTML(role)} · ${escapeHTML(String(status))}</small>
        </span>
      </div>`;
  });
  return nodes.join('<span class="route-connector">→</span>');
}

function renderCandidates(decision) {
  const rows = (decision.candidates || []).map((candidate) => {
    const classes = [candidate.eligible ? "" : "ineligible"];
    if (candidate.model_id === decision.selected) classes.push("selected");
    const subtext = candidate.eligible
      ? candidate.vendor
      : (candidate.rejection_reasons || []).join("；");
    const latencyText = candidate.health_status === "down" ? "—" : `${Math.round(candidate.latency_raw)}ms`;
    return `
      <div class="candidate-row ${classes.join(" ")}" title="${escapeHTML(subtext)}">
        <span class="candidate-rank">${candidate.rank || "—"}</span>
        <div class="candidate-model" style="--model-color:${escapeHTML(candidate.color)}">
          <i></i>
          <div><strong>${escapeHTML(candidate.name)}</strong><small>${escapeHTML(subtext)}</small></div>
        </div>
        <span class="candidate-metric"><strong>${candidate.quality_raw.toFixed(1)}</strong> Q</span>
        <span class="candidate-metric"><strong>${formatMoney(candidate.estimated_cost)}</strong></span>
        <span class="candidate-metric"><strong>${latencyText}</strong></span>
        <div class="candidate-score">
          <span class="mini-track"><span style="width:${Math.max(0, Math.min(100, candidate.total_score))}%"></span></span>
          <strong>${candidate.total_score.toFixed(1)}</strong>
        </div>
      </div>`;
  });
  return `
    <div class="candidate-row header">
      <span>#</span><span>候选模型</span><span>质量</span><span>成本</span><span>延迟</span><span>综合分</span>
    </div>
    ${rows.join("")}`;
}

function renderAttempts(decision) {
  if (!decision.attempts?.length) {
    return '<span class="attempt-chip failed">无调用记录</span>';
  }
  return decision.attempts.map((attempt, index) => (
    `<span class="attempt-chip ${attempt.status}" title="${escapeHTML(attempt.error || attempt.response || "")}">
      ${attempt.status === "success" ? "✓" : "×"} ${index === 0 ? "P0" : `F${index}`} ${escapeHTML(attempt.model_name)} · ${attempt.latency_ms}ms
    </span>`
  )).join("");
}

function mockResponseText(decision) {
  const success = decision.attempts?.find((attempt) => attempt.status === "success");
  if (success) return success.response || "本地 mock 返回空响应。";
  const errors = (decision.attempts || []).map((attempt) => `[${attempt.model_name}] ${attempt.error || "调用失败"}`);
  return errors.length ? errors.join("\n") : "本次请求没有生成 mock 响应。";
}

function updateSelectedHistory() {
  document.querySelectorAll(".history-item").forEach((row) => {
    row.classList.toggle("active", row.dataset.id === state.selectedId);
  });
}

function eligibleCount(decision) {
  return (decision.candidates || []).filter((candidate) => candidate.eligible).length;
}

function modelByID(id) {
  return modelMap.get(id);
}

function taskName(id) {
  return taskMap.get(id)?.name || id;
}

function healthText(status) {
  return { healthy: "健康", degraded: "降级", down: "不可用" }[status] || status;
}

function initials(name) {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0])
    .join("")
    .toUpperCase();
}

function formatNumber(value) {
  return new Intl.NumberFormat("zh-CN").format(value);
}

function formatTokens(value) {
  const number = Number(value) || 0;
  if (number >= 1000) return `${(number / 1000).toFixed(number % 1000 === 0 ? 0 : 1)}K`;
  return String(number);
}

function formatMoney(value) {
  const number = Number(value) || 0;
  if (number < 0.01) return `$${number.toFixed(4)}`;
  return `$${number.toFixed(2)}`;
}

function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

let toastTimer;
function toast(message, isError = false) {
  const element = $("toast");
  $("toastMessage").textContent = message;
  $("toastIcon").textContent = isError ? "!" : "✓";
  element.classList.toggle("error", isError);
  element.classList.add("show");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => element.classList.remove("show"), 3600);
}
