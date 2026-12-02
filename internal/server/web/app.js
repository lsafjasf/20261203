"use strict";

const api = async (path, options = {}) => {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload.error || `HTTP ${response.status}`);
  }
  return payload;
};

const pct = (value) => `${(value * 100).toFixed(2)}%`;
const fixed = (value, digits = 3) => Number(value).toFixed(digits);
const escapeHTML = (text) =>
  String(text).replace(/[&<>"']/g, (char) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char]));

const badge = (value) => `<span class="badge ${escapeHTML(value)}">${escapeHTML(value)}</span>`;

async function loadState() {
  const state = await api("/api/state");
  const validRuns = Object.entries(state.runStatus || {})
    .filter(([, status]) => status === "VALID").length;
  const invalidRuns = Object.entries(state.runStatus || {})
    .filter(([, status]) => status === "INVALIDATED").length;
  document.getElementById("state").innerHTML = [
    ["当前发布 Epoch", state.epoch],
    ["回滚点数量", (state.rollbackPoints || []).length],
    ["发布记录", (state.releases || []).length],
    ["有效运行", validRuns],
    ["已失效运行", invalidRuns],
  ].map(([label, value]) =>
    `<div class="state-item"><div class="label">${label}</div><div class="value">${value}</div></div>`
  ).join("");
}

async function loadScenarioOptions() {
  const scenarios = await api("/api/scenarios");
  const select = document.getElementById("scenario-select");
  select.innerHTML = scenarios
    .map((id) => `<option value="${escapeHTML(id)}">${escapeHTML(id)}</option>`)
    .join("");
}

async function loadRuns() {
  const scenario = document.getElementById("scenario-select").value;
  if (!scenario) return;
  const runs = await api(`/api/runs?scenario=${encodeURIComponent(scenario)}`);
  const container = document.getElementById("runs");
  if (!runs.length) {
    container.innerHTML = `<p class="muted">该场景暂无运行记录</p>`;
    return;
  }
  container.innerHTML = runs.map((run) => `
    <div class="run-row">
      <span class="run-id">${escapeHTML(run.id)}</span>
      <span>${badge(run.verdict)}</span>
      <span class="pill">${escapeHTML(run.reason)}</span>
      <span>基线 ${pct(run.baseline.defectRate)}</span>
      <span>候选 ${pct(run.candidate.defectRate)}</span>
      <span>Δ ${fixed(run.deltaDefectRate)}</span>
      <span>${badge(run.status)}</span>
      <button type="button" data-run="${escapeHTML(run.id)}">详情</button>
    </div>`).join("");

  container.querySelectorAll("button[data-run]").forEach((button) => {
    button.addEventListener("click", () => loadRunDetail(button.dataset.run));
  });
}

async function loadRunDetail(runID) {
  const run = await api(`/api/runs/${encodeURIComponent(runID)}`);
  document.getElementById("run-detail-card").hidden = false;
  document.getElementById("run-id").textContent = run.id;

  const sideBlock = (title, side) => `
    <div class="detail-block">
      <h4>${title}</h4>
      <table>
        <tr><td>样本数</td><td>${side.samples}</td></tr>
        <tr><td>失败数</td><td>${side.failures}</td></tr>
        <tr><td>缺陷率</td><td>${pct(side.defectRate)}</td></tr>
        <tr><td>Wilson 区间</td><td>${pct(side.wilsonLower)} – ${pct(side.wilsonUpper)}</td></tr>
        <tr><td>指纹</td><td class="mono">${escapeHTML(side.fingerprint.slice(0, 18))}…</td></tr>
      </table>
    </div>`;

  const failureRows = (run.failedSamples || []).map((sample) => `
    <tr>
      <td class="mono">${escapeHTML(sample.sampleId)}</td>
      <td>${sample.baselineOk ? "通过" : "失败"}</td>
      <td>${sample.candidateOk ? "通过" : "失败"}</td>
      <td>${escapeHTML(sample.input)}</td>
      <td>${escapeHTML(sample.expected)}</td>
    </tr>`).join("");

  const attribution = (run.attribution || []).map((item) => `
    <tr>
      <td>${escapeHTML(item.component)}</td>
      <td>${item.changed ? "已变更" : "未变更"}</td>
      <td>${fixed(item.likelihood, 2)}</td>
      <td>${escapeHTML(item.rationale)}</td>
    </tr>`).join("");

  document.getElementById("run-detail").innerHTML = `
    <div class="detail-grid">
      ${sideBlock("基线侧", run.baseline)}
      ${sideBlock("候选侧", run.candidate)}
      <div class="detail-block">
        <h4>判定与统计</h4>
        <table>
          <tr><td>结论</td><td>${badge(run.verdict)} ${badge(run.status)}</td></tr>
          <tr><td>原因码</td><td>${escapeHTML(run.reason)}</td></tr>
          <tr><td>样本数 / 最低样本</td><td>${run.sampleCount} / ${run.threshold.minSamples}</td></tr>
          <tr><td>Z 值 / 临界 Z</td><td>${fixed(run.z)} / ${fixed(run.criticalZ)}</td></tr>
          <tr><td>样本集一致</td><td>${run.sampleSetMatches ? "是" : "否"}</td></tr>
          <tr><td>阈值版本</td><td>v${run.threshold.passVersion}</td></tr>
        </table>
      </div>
      <div class="detail-block">
        <h4>本地 mock 波动解释</h4>
        <table>
          <tr><td>观测 Δ</td><td>${fixed(run.fluctuation.observedDelta)}</td></tr>
          <tr><td>本地噪声带</td><td>±${fixed(run.fluctuation.noiseBound)}</td></tr>
          <tr><td>判定</td><td>${run.fluctuation.withinNoise ? "统计波动(不可放行)" : "真实移动"}</td></tr>
          <tr><td>来源</td><td>${escapeHTML(run.fluctuation.source)}</td></tr>
          <tr><td>解释</td><td>${escapeHTML(run.fluctuation.explanation)}</td></tr>
        </table>
      </div>
    </div>
    <h4>失败样本（${(run.failedSamples || []).length}）</h4>
    <table class="fail-table">
      <thead><tr><th>样本 ID</th><th>基线</th><th>候选</th><th>输入</th><th>期望</th></tr></thead>
      <tbody>${failureRows || `<tr><td colspan="5" class="muted">无失败样本</td></tr>`}</tbody>
    </table>
    <h4>候选归因（本地 mock）</h4>
    <table class="fail-table">
      <thead><tr><th>组件</th><th>是否变更</th><th>可能性</th><th>依据</th></tr></thead>
      <tbody>${attribution}</tbody>
    </table>`;
}

async function loadLifecycle() {
  const scenario = document.getElementById("scenario-select").value;
  const [points, releases] = await Promise.all([
    api(`/api/rollback-points?scenario=${encodeURIComponent(scenario)}`),
    api(`/api/releases?scenario=${encodeURIComponent(scenario)}`),
  ]);
  document.getElementById("rollback-points").innerHTML = points.length
    ? points.map((point) => `<div class="run-row">
        <span class="run-id">${escapeHTML(point.id)}</span>
        <span class="muted">epoch ${point.epoch}</span>
        <span class="mono">${escapeHTML(point.fingerprint.slice(0, 16))}…</span>
        <span>${escapeHTML(point.note || "")}</span>
      </div>`).join("")
    : `<p class="muted">暂无回滚点</p>`;
  document.getElementById("releases").innerHTML = releases.length
    ? releases.map((release) => `<div class="run-row">
        <span class="run-id">${escapeHTML(release.id)}</span>
        <span class="muted">epoch ${release.epoch}</span>
        <span>run ${escapeHTML(release.runId)}</span>
        <span>${release.reusedResult ? "复用结果" : "新运行"}</span>
        <span>${release.active ? "活跃" : "已停用"}</span>
      </div>`).join("")
    : `<p class="muted">暂无发布</p>`;
}

async function bootstrap() {
  try {
    await loadScenarioOptions();
    await Promise.all([loadState(), loadRuns(), loadLifecycle()]);
  } catch (error) {
    document.getElementById("state").innerHTML =
      `<span class="error">加载失败：${escapeHTML(error.message)}</span>`;
  }
  document.getElementById("refresh-runs").addEventListener("click", loadRuns);
  document.getElementById("refresh-lifecycle").addEventListener("click", loadLifecycle);
  document.getElementById("scenario-select").addEventListener("change", () => {
    loadRuns();
    loadLifecycle();
  });
}

bootstrap();
