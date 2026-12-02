"use strict";

const $ = (id) => document.getElementById(id);
const ui = {
  planId: null,
  state: null,
  busy: false,
  logCutoff: 0,
};

const statusText = {
  planned: "待执行",
  running: "执行中",
  completed: "已完成",
  failed: "需要恢复",
  pending: "等待",
  confirmed: "已确认",
};

const safetyText = {
  "caller-analysis": "调用方分析",
  "test-analysis": "测试覆盖",
  "shared-module-analysis": "共享模块",
  "dependency-snapshot": "依赖快照",
  "incremental-impact-scope": "增量影响范围",
  "step-shape": "步骤完整性",
  "local-mock-validation-order": "mock 验证顺序",
  "external-idempotency": "外部幂等",
  "checkpoint-sequence": "检查点顺序",
};

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[char]);
}

function formatTime(value, withDate = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString("zh-CN", withDate
    ? { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }
    : { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(data.error || `请求失败 (${response.status})`);
    error.payload = data;
    throw error;
  }
  return data;
}

async function boot() {
  bindActions();
  try {
    const data = await api("/api/plans");
    if (!data.plans || data.plans.length === 0) {
      throw new Error("没有可用的重构计划");
    }
    ui.planId = data.plans[0].id;
    await loadState();
    window.setInterval(() => {
      if (!ui.busy) loadState({ quiet: true });
    }, 12000);
  } catch (error) {
    showToast(error.message, true);
  }
}

async function loadState(options = {}) {
  if (!ui.planId) return;
  try {
    ui.state = await api(`/api/plans/${encodeURIComponent(ui.planId)}`);
    render();
  } catch (error) {
    if (!options.quiet) showToast(error.message, true);
  }
}

function render() {
  if (!ui.state) return;
  const { plan } = ui.state;
  renderHeader(plan);
  renderAnalysis(plan);
  renderSteps(plan);
  renderSafety();
  renderInspector();
  renderActions(plan);
}

function renderHeader(plan) {
  const status = $("top-status");
  status.dataset.status = plan.status;
  status.textContent = statusText[plan.status] || plan.status;
  $("plan-title").textContent = plan.title;
  $("target-path").textContent = plan.target;
  $("plan-id").textContent = plan.id;
  $("updated-at").textContent = formatTime(plan.updatedAt, true);
}

function renderAnalysis(plan) {
  const analysis = plan.analysis || {};
  const callers = analysis.callers || [];
  const tests = analysis.testCoverage || [];
  const shared = analysis.sharedModules || [];

  $("caller-count").textContent = callers.length;
  $("test-count").textContent = tests.length;
  $("shared-count").textContent = shared.length;
  $("coverage-fill").style.width = `${analysis.coveragePercent || 0}%`;

  $("caller-list").innerHTML = callers.length ? callers.map((caller) => `
    <div class="evidence-row" title="${escapeHTML(caller.callExpression)}">
      <code>${escapeHTML(caller.location.symbol)} · ${escapeHTML(caller.location.path)}</code>
      <span class="risk-${escapeHTML(caller.risk)}">${escapeHTML(caller.risk)}</span>
    </div>`).join("") : emptyRow("未发现调用方");

  $("test-list").innerHTML = tests.length ? tests.map((test) => `
    <div class="evidence-row" title="${escapeHTML(test.path)}">
      <code>${escapeHTML(test.name)}</code>
      <span>${test.cases} cases · ${test.coversTarget ? "直达" : "关联"}</span>
    </div>`).join("") : emptyRow("暂无覆盖证据");

  $("shared-list").innerHTML = shared.length ? shared.map((item) => `
    <div class="evidence-row" title="${escapeHTML(item.usedBy.join(", "))}">
      <code>${escapeHTML(item.symbol)} · ${escapeHTML(item.path)}</code>
      <span class="risk-${escapeHTML(item.risk)}">${item.usedBy.length} 复用</span>
    </div>`).join("") : emptyRow("未发现共享模块");

  const recommendations = plan.recommendations || [];
  $("recommendations").innerHTML = recommendations.length ? recommendations.map((item) => `
    <article class="recommendation" data-priority="${escapeHTML(item.priority)}">
      <b>${escapeHTML(item.title)}</b>
      <p>${escapeHTML(item.rationale)}</p>
      <small>${escapeHTML(item.source)} · ${item.affected ? item.affected.length : 0} 个位置</small>
    </article>`).join("") : '<div class="empty-state">本地 mock 尚未生成建议</div>';
}

function emptyRow(message) {
  return `<div class="empty-state">${escapeHTML(message)}</div>`;
}

function renderSteps(plan) {
  const steps = plan.steps || [];
  const confirmed = steps.filter((step) => step.status === "confirmed").length;
  const progress = steps.length ? Math.round((confirmed / steps.length) * 100) : 0;
  $("progress-value").textContent = `${progress}%`;
  $("progress-ring").style.setProperty("--progress", `${progress}%`);

  const locations = new Map((plan.analysis?.impactedLocations || []).map((item) => [item.id, item]));
  const validations = new Map((plan.validationOrder || []).map((item) => [item.id, item]));
  const locationLabel = (id) => {
    const location = locations.get(id);
    return location ? `${location.symbol} (${location.path}:${location.line})` : id;
  };

  $("step-list").innerHTML = steps.map((step) => {
    const tags = [];
    tags.push(`<span class="step-tag type-${escapeHTML(step.type)}">${escapeHTML(typeText(step.type))}</span>`);
    if (step.type === "code-update") {
      (step.affectedLocationIds || []).forEach((id) => tags.push(`<span class="step-tag">${escapeHTML(locationLabel(id))}</span>`));
      if (step.recomputedLocationIds?.length) {
        tags.push(`<span class="step-tag">重算 ${step.recomputedLocationIds.length} 处</span>`);
      }
    }
    if (step.type === "verify") {
      (step.verificationIds || []).forEach((id) => {
        const task = validations.get(id);
        tags.push(`<span class="step-tag">${escapeHTML(task?.name || id)}</span>`);
      });
    }
    if (step.type === "external") {
      tags.push(`<span class="step-tag">key: ${escapeHTML(step.idempotencyKey || "missing")}</span>`);
    }
    const checkpoint = step.lastCheckpointId
      ? `<small class="step-checkpoint">检查点 ${escapeHTML(step.lastCheckpointId)}</small>` : "";
    return `
      <li class="step-card" data-status="${escapeHTML(step.status)}">
        <span class="step-number">${String(step.order).padStart(2, "0")}</span>
        <div class="step-body">
          <h3>${escapeHTML(step.title)}</h3>
          <p>${escapeHTML(step.description)}</p>
          <div class="step-tags">${tags.join("")}</div>
          ${checkpoint}
        </div>
        <span class="step-state">${escapeHTML(stepStateText(step))}</span>
      </li>`;
  }).join("") || '<li class="empty-state">计划没有执行步骤</li>';

  const banner = $("checkpoint-banner");
  banner.hidden = plan.status !== "failed";
  if (plan.status === "failed") {
    $("checkpoint-detail").textContent = `${plan.currentStepId || "未知步骤"} · ${plan.lastCheckpointId || "无检查点"} · 已确认步骤保持冻结`;
  }

  $("validation-order").innerHTML = (plan.validationOrder || []).map((item) => `
    <li>
      <span>${escapeHTML(item.name)}</span>
      <code>${escapeHTML(item.kind)} · ${escapeHTML(item.source)}</code>
    </li>`).join("") || '<li class="empty-state">本地 mock 尚未生成验证顺序</li>';
}

function typeText(type) {
  return { "code-update": "增量代码", verify: "验证任务", external: "幂等外部" }[type] || type;
}

function stepStateText(step) {
  if (step.status === "failed") return "已回退";
  if (step.status === "running") return "执行中";
  return statusText[step.status] || step.status;
}

function renderSafety() {
  const checks = ui.state.safety?.checks || [];
  $("safety-checks").innerHTML = checks.map((check) => `
    <span class="safety-check ${check.passed ? "" : "failed"}" title="${escapeHTML(check.message)}">
      ${escapeHTML(safetyText[check.name] || check.name)}
    </span>`).join("");
}

function renderInspector() {
  const { plan, snapshots, verificationTasks, rollbackPoints, events } = ui.state;
  const steps = plan.steps || [];
  const confirmed = steps.filter((step) => step.status === "confirmed").length;
  $("confirmed-count").textContent = `${confirmed} / ${steps.length}`;
  $("rollback-count").textContent = (rollbackPoints || []).length;
  $("verification-count").textContent = (verificationTasks || []).length;
  $("snapshot-count").textContent = (snapshots || []).length;

  const visibleEvents = (events || [])
    .filter((event) => new Date(event.createdAt).getTime() > ui.logCutoff)
    .slice()
    .reverse();
  $("event-log").innerHTML = visibleEvents.length ? visibleEvents.map((event) => `
    <div class="event-row" data-level="${escapeHTML(event.level)}">
      <span class="event-time">${escapeHTML(formatTime(event.createdAt))}</span>
      <span class="event-message"><b>${escapeHTML(event.type)}</b>${escapeHTML(event.message)}</span>
    </div>`).join("") : '<div class="event-log-empty">当前没有运行事件</div>';

  const idempotencyCount = ui.state.idempotencyRecords?.length || 0;
  const artifacts = [
    ["{}", "plans.json", "重构计划与步骤", 1],
    ["DS", "dependency-snapshots.json", "依赖快照", (snapshots || []).length],
    ["VT", "verification-tasks.json", "验证任务", (verificationTasks || []).length],
    ["RP", "rollback-points.json", "回滚点", (rollbackPoints || []).length],
    ["ID", "idempotency.json", "幂等结果", idempotencyCount],
    ["EV", "execution-events.json", "运行事件", (events || []).length],
  ];
  $("artifact-list").innerHTML = artifacts.map(([icon, name, label, count]) => `
    <li class="artifact-item">
      <span class="artifact-icon">${escapeHTML(icon)}</span>
      <span class="artifact-name"><code>${escapeHTML(name)}</code><small>${escapeHTML(label)}</small></span>
      <span class="artifact-count">${count}</span>
    </li>`).join("");
}

function renderActions(plan) {
  const isBusy = ui.busy || plan.status === "running";
  $("run-btn").disabled = isBusy || plan.status === "completed" || plan.status === "failed";
  $("fail-btn").disabled = isBusy || plan.status === "completed" || plan.status === "failed";
  $("resume-btn").disabled = isBusy || plan.status !== "failed";
  $("refresh-btn").disabled = isBusy;
  $("run-btn").innerHTML = plan.status === "completed" ? "<span>✓</span> 已完成" : "<span>▶</span> 执行全部";
}

function chooseFailureStep() {
  const pending = (ui.state?.plan?.steps || []).filter((step) => step.status !== "confirmed");
  if (!pending.length) return "";
  const middle = pending[Math.floor(pending.length / 2)];
  if (middle.type === "verify") return middle.id;
  const verifies = pending.filter((step) => step.type === "verify");
  return (verifies[Math.floor(verifies.length / 2)] || middle).id;
}

async function perform(action) {
  if (ui.busy || !ui.planId) return;
  ui.busy = true;
  renderActions(ui.state?.plan || {});
  try {
    const body = {};
    if (action === "fail") body.failAtStepId = chooseFailureStep();
    const endpoint = action === "run" || action === "fail" ? "execute" : "resume";
    const result = await api(`/api/plans/${encodeURIComponent(ui.planId)}/${endpoint}`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    await loadState();
    const failed = result.status === "failed";
    showToast(result.message || (failed ? "执行失败，已恢复检查点" : "执行完成"), failed);
  } catch (error) {
    if (error.payload?.safety) {
      const failedChecks = error.payload.safety.checks.filter((check) => !check.passed);
      showToast(`${error.message}：${failedChecks.map((check) => check.name).join(", ")}`, true);
    } else {
      showToast(error.message, true);
    }
    await loadState({ quiet: true });
  } finally {
    ui.busy = false;
    renderActions(ui.state?.plan || {});
  }
}

function bindActions() {
  $("run-btn").addEventListener("click", () => perform("run"));
  $("fail-btn").addEventListener("click", () => perform("fail"));
  $("resume-btn").addEventListener("click", () => perform("resume"));
  $("refresh-btn").addEventListener("click", () => loadState());
  $("clear-log").addEventListener("click", () => {
    ui.logCutoff = Date.now();
    renderInspector();
  });
}

let toastTimer;
function showToast(message, isError = false) {
  const toast = $("toast");
  toast.textContent = message;
  toast.classList.toggle("error", isError);
  toast.classList.add("visible");
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => toast.classList.remove("visible"), 4200);
}

document.addEventListener("DOMContentLoaded", boot);
