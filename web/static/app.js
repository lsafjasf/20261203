// Native browser JavaScript: no frameworks, no build step.
// Talks only to the Go standard-library HTTP service.
"use strict";

const state = {
  items: {},
  report: null,
  acceptances: [],
  selectedKey: null,
  pendingPlan: null,
};

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const text = await response.text();
  const body = text ? JSON.parse(text) : null;
  if (!response.ok) {
    throw new Error(body && body.error ? body.error : `HTTP ${response.status}`);
  }
  return body;
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function badge(level) {
  const value = level || "none";
  return el("span", `badge ${value}`, value);
}

function setMessage(text, kind) {
  const node = document.getElementById("change-message");
  node.textContent = text || "";
  node.className = kind ? `message ${kind}` : "message";
}

function riskOf(itemKey) {
  if (!state.report || !state.report.items[itemKey]) return null;
  return state.report.items[itemKey].risks;
}

function renderItems() {
  const tbody = document.querySelector("#items-table tbody");
  tbody.innerHTML = "";
  const select = document.getElementById("edit-key");
  select.innerHTML = "";

  const keys = Object.keys(state.items).sort();
  for (const key of keys) {
    const item = state.items[key];
    const risks = riskOf(key);
    const row = document.createElement("tr");

    const td = (text) => {
      const cell = document.createElement("td");
      if (text instanceof Node) cell.appendChild(text);
      else cell.textContent = text;
      return cell;
    };
    row.appendChild(td(el("code", null, key)));
    row.appendChild(td(item.currentValue));
    row.appendChild(td(item.defaultValue));
    row.appendChild(td(`v${item.version}`));
    row.appendChild(td(item.dependsOn.length ? item.dependsOn.join(", ") : "—"));
    row.appendChild(td(badge(risks ? risks.startup : "none")));
    row.appendChild(td(badge(risks ? risks.permission : "none")));
    row.appendChild(td(badge(risks ? risks.compatibility : "none")));

    const actions = document.createElement("td");
    const inspect = el("button", "small", "查看版本/回滚");
    inspect.addEventListener("click", () => selectItem(key));
    actions.appendChild(inspect);
    row.appendChild(actions);
    tbody.appendChild(row);

    const option = document.createElement("option");
    option.value = key;
    option.textContent = key;
    select.appendChild(option);
  }

  if (!state.selectedKey && keys.length) state.selectedKey = keys[0];
  select.value = state.selectedKey;
  renderGraph(keys);
}

function renderGraph(keys) {
  const container = document.getElementById("graph");
  container.innerHTML = "";
  const rootKeys = state.report ? state.report.rootKeys : [];
  keys.forEach((key, index) => {
    const item = state.items[key];
    const node = el("div", `node${rootKeys.includes(key) ? " root" : ""}`);
    node.appendChild(el("div", "key", key));
    node.appendChild(el("div", "meta", `v${item.version} · 当前 ${item.currentValue}`));
    node.appendChild(el("div", "meta", item.dependsOn.length ? `依赖 ${item.dependsOn.join(", ")}` : "无依赖（根）"));
    container.appendChild(node);
    if (index < keys.length - 1) container.appendChild(el("span", "arrow", "→"));
  });
}

function renderReport() {
  const meta = document.getElementById("report-meta");
  const body = document.getElementById("report");
  meta.innerHTML = "";
  body.innerHTML = "";

  if (!state.report) {
    meta.textContent = "尚无报告，提交一次变更或点击“仅重算影响”。";
    return;
  }
  const report = state.report;
  meta.appendChild(el("span", null,
    `报告 ${report.id} · 触发：${report.trigger} · 根：${report.rootKeys.join(", ")} · `));
  meta.appendChild(badge(report.highestRisk));
  meta.appendChild(el("span", "muted", ` · ${report.computedAt}`));

  for (const key of report.affected) {
    const impact = report.items[key];
    const card = el("div", "impact-item");
    const title = document.createElement("h3");
    title.appendChild(el("code", null, key));
    if (impact.directlyChanged) title.appendChild(el("span", "badge medium", "直接变更"));
    card.appendChild(title);

    const riskRow = el("div", "risk-row");
    riskRow.appendChild(labeled("启动", impact.risks.startup));
    riskRow.appendChild(labeled("权限", impact.risks.permission));
    riskRow.appendChild(labeled("兼容性", impact.risks.compatibility));
    card.appendChild(riskRow);

    for (const dimension of ["startup", "permission", "compatibility"]) {
      for (const reason of impact.reasons[dimension] || []) {
        card.appendChild(el("div", "reason", `• ${reason}`));
      }
    }

    if (impact.dependencyPaths.length) {
      const paths = impact.dependencyPaths
        .map((path) => path.join(" → "))
        .join(" ｜ ");
      card.appendChild(el("div", "paths", `依赖路径：${paths}`));
    }

    for (const mock of impact.defaultImpacts || []) {
      const mockCard = el("div", "mock-impact");
      mockCard.appendChild(el("div", null, `本地 mock 场景：${mock.scenario}`));
      mockCard.appendChild(el("div", "muted", mock.oldBehavior));
      mockCard.appendChild(el("div", "muted", mock.newBehavior));
      mockCard.appendChild(el("div", "muted", `模拟影响用户：${mock.affectedUsers} · ${mock.note}`));
      card.appendChild(mockCard);
    }

    if (!impact.defaultImpacts) {
      const acceptBtn = el("button", "small", "接受当前版本风险");
      acceptBtn.addEventListener("click", () => acceptRisk(key));
      card.appendChild(acceptBtn);
    }
    body.appendChild(card);
  }
}

function labeled(text, level) {
  const wrap = el("span", null, `${text} `);
  wrap.appendChild(badge(level));
  return wrap;
}

async function acceptRisk(key) {
  const reason = window.prompt(`接受 ${key} 当前版本风险的理由？`, "评审通过");
  if (reason === null) return;
  try {
    await api("/api/acceptances", {
      method: "POST",
      body: JSON.stringify({ itemKey: key, acceptedBy: "reviewer@local", reason }),
    });
    setMessage(`已记录对 ${key} 的人工接受，重算后仍会保留。`, "ok");
    await loadAcceptances();
  } catch (err) {
    setMessage(err.message, "err");
  }
}

function renderAcceptances() {
  const container = document.getElementById("acceptances");
  container.innerHTML = "";
  if (!state.acceptances.length) {
    container.appendChild(el("div", "muted", "暂无人工接受项。"));
    return;
  }
  for (const acceptance of state.acceptances) {
    const card = el("div", `acceptance${acceptance.reverted ? " reverted" : ""}`);
    const row = el("div", "row-flex");
    const info = el("div");
    info.appendChild(el("div", null,
      `${acceptance.itemKey} @ v${acceptance.itemVersion} · ${acceptance.acceptedBy}`));
    info.appendChild(el("div", "muted",
      `${acceptance.reason} · ${acceptance.acceptedAt}${acceptance.reverted ? ` · 已撤回 ${acceptance.revertedAt}` : ""}`));
    row.appendChild(info);
    if (!acceptance.reverted) {
      const revert = el("button", "small secondary", "撤回到旧版本");
      revert.addEventListener("click", () => revertAcceptance(acceptance.id));
      row.appendChild(revert);
    }
    card.appendChild(row);
    container.appendChild(card);
  }
}

async function revertAcceptance(id) {
  try {
    await api(`/api/acceptances/${encodeURIComponent(id)}/revert`, { method: "POST" });
    setMessage("接受项已撤回，记录保留用于审计。", "ok");
    await loadAcceptances();
  } catch (err) {
    setMessage(err.message, "err");
  }
}

async function selectItem(key) {
  state.selectedKey = key;
  document.getElementById("edit-key").value = key;
  const container = document.getElementById("versions");
  container.innerHTML = "";
  container.appendChild(el("div", "muted", `加载 ${key} 的版本历史…`));
  const versions = await api(`/api/items/${encodeURIComponent(key)}/versions`);
  container.innerHTML = "";
  if (!versions.length) {
    container.appendChild(el("div", "muted", "无历史版本。"));
    return;
  }
  for (const version of versions) {
    const row = el("div", "version-row row-flex");
    const info = el("div");
    info.appendChild(el("div", null,
      `v${version.version} · 值 ${version.value} · 默认 ${version.defaultValue}`));
    info.appendChild(el("div", "muted", `${version.changeSummary} · ${version.changedAt}`));
    row.appendChild(info);
    if (version.version !== state.items[key].version) {
      const btn = el("button", "small", "准备回滚");
      btn.addEventListener("click", () => prepareRollback(key, version.version));
      row.appendChild(btn);
    }
    container.appendChild(row);
  }
}

async function prepareRollback(key, targetVersion) {
  try {
    state.pendingPlan = await api("/api/rollbacks/prepare", {
      method: "POST",
      body: JSON.stringify({ itemKey: key, targetVersion, reason: "前端发起回滚" }),
    });
    renderRollbackPlan();
    setMessage("回滚计划已逐项校验，确认后才会应用。", "ok");
  } catch (err) {
    setMessage(err.message, "err");
  }
}

function renderRollbackPlan() {
  const container = document.getElementById("rollback-plan");
  container.innerHTML = "";
  const plan = state.pendingPlan;
  if (!plan) return;
  const title = el("div", null,
    `${plan.record.itemKey}：v${plan.currentVersion} → v${plan.record.targetVersion}`);
  container.appendChild(title);
  for (const check of plan.checks) {
    const row = el("div", `rollback-check ${check.matches ? "check-ok" : "check-diff"}`);
    row.textContent = `${check.field}: 当前=${check.currentValue} 回滚=${check.rollbackValue} ` +
      (check.matches ? "（一致，将无变化）" : "（不同，将被替换）");
    container.appendChild(row);
  }
  const apply = el("button", null, "确认应用回滚");
  apply.addEventListener("click", applyRollback);
  container.appendChild(apply);
}

async function applyRollback() {
  try {
    const result = await api("/api/rollbacks/apply", {
      method: "POST",
      body: JSON.stringify(state.pendingPlan),
    });
    state.pendingPlan = null;
    state.report = result.report;
    setMessage("回滚已应用，回滚值与人工接受项已同步到 JSON 文件。", "ok");
    await refreshAll();
  } catch (err) {
    setMessage(err.message, "err");
  }
}

async function loadItems() {
  state.items = await api("/api/items");
  renderItems();
}

async function loadReport() {
  try {
    state.report = await api("/api/impact/latest");
  } catch (err) {
    state.report = null;
  }
  renderReport();
}

async function loadAcceptances() {
  state.acceptances = await api("/api/acceptances");
  renderAcceptances();
}

async function refreshAll() {
  await loadItems();
  await loadReport();
  await loadAcceptances();
  if (state.selectedKey) selectItem(state.selectedKey);
}

async function submitChange() {
  const key = document.getElementById("edit-key").value;
  const value = document.getElementById("edit-value").value;
  const defaultValue = document.getElementById("edit-default").value;
  const depsText = document.getElementById("edit-deps").value;
  const payload = {};
  if (value) payload.currentValue = value;
  if (defaultValue) payload.defaultValue = defaultValue;
  if (depsText.trim()) {
    payload.dependsOn = depsText.split(",").map((part) => part.trim()).filter(Boolean);
  }
  try {
    const result = await api(`/api/items/${encodeURIComponent(key)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    });
    state.report = result.report;
    setMessage("变更已落盘并沿依赖图重算影响。", "ok");
    await refreshAll();
  } catch (err) {
    setMessage(err.message, "err");
  }
}

async function recomputeOnly() {
  const key = document.getElementById("edit-key").value;
  try {
    state.report = await api("/api/impact/recompute", {
      method: "POST",
      body: JSON.stringify({ rootKeys: [key], trigger: "dependency-or-default-recompute" }),
    });
    setMessage("依赖/默认值影响已重算。", "ok");
    renderReport();
  } catch (err) {
    setMessage(err.message, "err");
  }
}

function wireEvents() {
  document.getElementById("edit-key").addEventListener("change", (event) => {
    state.selectedKey = event.target.value;
    selectItem(state.selectedKey);
  });
  document.getElementById("apply-change").addEventListener("click", submitChange);
  document.getElementById("recompute").addEventListener("click", recomputeOnly);
}

wireEvents();
refreshAll().catch((err) => setMessage(err.message, "err"));
