const $ = (id) => document.getElementById(id);

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json();
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function cmdText(c) {
  return [c.name, ...(c.args || [])].join(" ");
}

async function refresh() {
  const [svc, rb, status, checks, incidents] = await Promise.all([
    api("/api/service"),
    api("/api/runbook"),
    api("/api/status"),
    api("/api/mock/checks"),
    api("/api/mock/incidents"),
  ]);
  renderService(svc);
  renderBanner(status);
  renderSteps(rb, status, checks);
  renderValidation(status);
  renderInvalid(status);
  renderIncidents(incidents);
}

function renderService(svc) {
  $("svc-name").textContent = svc.service;
  $("svc-version").textContent = svc.version;
}

function renderBanner(status) {
  const banner = $("block-banner");
  if (status.blocked) {
    banner.className = "banner blocked";
    banner.textContent = "发布已阻断：存在版本变化后失效且未人工替换的步骤。";
  } else {
    banner.className = "banner hidden";
    banner.textContent = "";
  }
}

function renderSteps(rb, status, checks) {
  const invalidIds = new Set((status.invalidSteps || []).filter((s) => !s.resolved).map((s) => s.stepId));
  $("steps").innerHTML = rb.steps.map((st) => {
    const pre = st.preconditions.map((p) => {
      const def = checks[p.id];
      return def
        ? `<span class="tag">${esc(def.title)}</span>`
        : `<span class="tag err">未知检查 ${esc(p.id)}</span>`;
    }).join("");
    const permIssue = (status.permissionIssues || {})[st.id];
    const preIssue = (status.precheckIssues || {})[st.id];
    return `<div class="step ${invalidIds.has(st.id) ? "invalid" : ""}">
      <h3>${esc(st.id)} · ${esc(st.title)} ${invalidIds.has(st.id) ? '<span class="tag err">已失效</span>' : ""}</h3>
      <dl>
        <dt>前置条件</dt><dd>${pre || "无"}${preIssue ? ` <span class="tag err">${esc(preIssue)}</span>` : ""}</dd>
        <dt>命令</dt><dd><code>${esc(cmdText(st.command))}</code></dd>
        <dt>所需权限</dt><dd>${esc(st.command.requiredPermission)}${permIssue ? ` <span class="tag err">${esc(permIssue)}</span>` : ""}</dd>
        <dt>版本范围</dt><dd>${esc(st.command.minVersion)} ~ ${esc(st.command.maxVersion || "不限")}</dd>
        <dt>回滚检查</dt><dd><code>${esc(st.rollback.command)}</code> → 期望 ${esc(st.rollback.expect)}</dd>
      </dl>
    </div>`;
  }).join("");
}

function renderValidation(status) {
  const parts = [];
  const pre = Object.entries(status.precheckIssues || {});
  const perm = Object.entries(status.permissionIssues || {});
  const rb = status.rollbackIssues || [];
  parts.push(pre.length === 0
    ? '<span class="tag ok">前置检查通过</span>'
    : `<ul class="issues">${pre.map(([k, v]) => `<li>${esc(k)}: ${esc(v)}</li>`).join("")}</ul>`);
  parts.push(perm.length === 0
    ? '<span class="tag ok">命令权限通过</span>'
    : `<ul class="issues">${perm.map(([k, v]) => `<li>${esc(k)}: ${esc(v)}</li>`).join("")}</ul>`);
  parts.push(rb.length === 0
    ? '<span class="tag ok">回滚顺序通过</span>'
    : `<ul class="issues">${rb.map((v) => `<li>${esc(v)}</li>`).join("")}</ul>`);
  $("validation").innerHTML = parts.join("");
}

function renderInvalid(status) {
  const invalid = status.invalidSteps || [];
  if (invalid.length === 0) {
    $("invalid").innerHTML = '<span class="tag ok">当前版本下无失效步骤</span>';
    return;
  }
  $("invalid").innerHTML = invalid.map((inv) => {
    const reasons = inv.reasons.map((r) => `<li>${esc(r)}</li>`).join("");
    const form = inv.resolved ? '<span class="tag ok">已人工替换</span>' : `
      <form class="replace" data-step="${esc(inv.stepId)}">
        <input name="name" placeholder="新命令名" required>
        <input name="permission" placeholder="所需权限" required>
        <input name="operator" placeholder="操作人" required>
        <input name="reason" placeholder="替换原因" required>
        <button type="submit">提交人工替换</button>
      </form>`;
    return `<div class="step invalid">
      <h3>${esc(inv.stepId)} ${inv.resolved ? "" : '<span class="tag err">阻断中</span>'}</h3>
      <ul class="issues">${reasons}</ul>
      ${form}
    </div>`;
  }).join("");
  document.querySelectorAll("form.replace").forEach((f) => {
    f.addEventListener("submit", onReplace);
  });
}

function renderIncidents(incidents) {
  $("incidents").innerHTML = incidents.map((inc) => `
    <div class="incident">
      <strong>[${esc(inc.severity)}] ${esc(inc.summary)}</strong>
      <ul>${inc.advice.map((a) => `<li>${esc(a)}</li>`).join("")}</ul>
    </div>`).join("");
}

async function onReplace(ev) {
  ev.preventDefault();
  const f = ev.target;
  const data = new FormData(f);
  try {
    await api("/api/replacements", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        stepId: f.dataset.step,
        oldCommand: "",
        newCommand: {
          name: data.get("name"),
          requiredPermission: data.get("permission"),
          minVersion: "",
          maxVersion: "",
        },
        operator: data.get("operator"),
        reason: data.get("reason"),
      }),
    });
    await refresh();
  } catch (e) {
    alert("替换失败: " + e.message);
  }
}

$("version-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  try {
    await api("/api/service/version", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ version: $("version-input").value.trim() }),
    });
    $("version-input").value = "";
    await refresh();
  } catch (e) {
    alert("版本变更失败: " + e.message);
  }
});

$("release-btn").addEventListener("click", async () => {
  const box = $("release-result");
  try {
    const r = await api("/api/release/check");
    box.className = "banner " + (r.allowed ? "ok" : "blocked");
    box.textContent = r.allowed
      ? "发布门禁通过，可以发布。"
      : "发布被阻断: " + (r.reasons || []).join("；");
  } catch (e) {
    box.className = "banner blocked";
    box.textContent = "门禁检查失败: " + e.message;
  }
});

refresh().catch((e) => alert("加载失败: " + e.message));
