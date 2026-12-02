let state = null;

const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function toast(msg, isErr = false) {
  const el = $("toast");
  el.textContent = msg;
  el.className = "toast" + (isErr ? " err" : "");
  el.style.display = "block";
  setTimeout(() => { el.style.display = "none"; }, 4200);
}

async function api(path, opts = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(body.error || ("HTTP " + res.status));
  }
  return body;
}

function tag(cls, text) {
  return `<span class="tag t-${esc(cls)}">${esc(text)}</span>`;
}

function options(list, selected) {
  return list.map((v) =>
    `<option value="${esc(v)}"${v === selected ? " selected" : ""}>${esc(v)}</option>`).join("");
}

function renderSummary() {
  const labels = {
    callers: "调用方", changes: "破坏性变更",
    impacts_open: "未处理影响", impacts_resolved: "已撤销影响",
    impacts_false_positive: "误报", impacts_stale: "过期影响",
    manualJudgments: "人工判断",
    lifecycle_announced: "已宣布", lifecycle_deprecated: "已弃用",
    lifecycle_sunset: "待下线",
  };
  $("summary").innerHTML = Object.entries(labels).map(([k, label]) =>
    `<div class="card"><b>${state.summary[k] || 0}</b><span>${esc(label)}</span></div>`).join("");
  $("versions").innerHTML = state.knownVersions.map((v) =>
    `${esc(v)}(${esc(state.versionStatus[v] || "-")})`).join(" → ");
  $("revision").textContent = "登记修订号 revision=" + state.revision;
  $("c-version").innerHTML = options(state.knownVersions);
  $("u-version").innerHTML = options(state.knownVersions);
  $("u-caller").innerHTML = state.callers.length
    ? options(state.callers.map((c) => c.id))
    : `<option value="">（请先登记调用方）</option>`;
}

function renderChanges() {
  const lifecycleNext = {
    open: "announced", announced: "deprecated", deprecated: "sunset", sunset: "open",
  };
  $("changes-body").innerHTML = state.changes.map((ch) => {
    const fields = (ch.affectedFields || []).length
      ? ch.affectedFields.join(", ") : "—";
    const steps = (ch.migrationSteps || []).length
      ? `<details><summary class="muted">迁移步骤（mock 提炼）</summary>
           <ol class="steps">${ch.migrationSteps.map((s) => `<li>${esc(s)}</li>`).join("")}</ol>
         </details>` : "";
    const manual = ch.judgment
      ? `${ch.judgment.falsePositive ? tag("false_positive", "误报") : tag("open", "已复核")}
         <div class="muted">剩余风险：${esc(ch.judgment.residualRisk || "未填写")}</div>`
      : `<span class="muted">未判断</span>`;
    return `<tr>
      <td><b>${esc(ch.title)}</b><div class="muted">${esc(ch.method)} · ${esc(ch.changeId)}</div>${steps}</td>
      <td class="mono">${esc(fields)}</td>
      <td>${tag(ch.severity, ch.severity)}</td>
      <td class="mono">${esc(ch.introducedIn)}<br>修复于 ${esc(ch.fixedIn)}</td>
      <td>${tag("lifecycle", ch.lifecycle || "open")}</td>
      <td>${manual}</td>
      <td>${ch.openImpacts}</td>
      <td style="white-space:nowrap">
        <button class="ghost" onclick="openJudge('${esc(ch.fingerprint)}')">人工判断</button>
        <button class="warn" onclick="advanceLifecycle('${esc(ch.fingerprint)}','${esc(lifecycleNext[ch.lifecycle] || "announced")}')">
          生命周期→${esc(lifecycleNext[ch.lifecycle] || "announced")}</button>
      </td>
    </tr>`;
  }).join("") || `<tr><td colspan="8" class="muted">暂无扫描结果，请点击右上角重新扫描。</td></tr>`;
}

function renderImpacts() {
  $("impacts-body").innerHTML = state.impacts.map((im) => {
    const manual = im.falsePositive
      ? `${tag("false_positive", "误报")} ${esc(im.residualRisk || "")}
         <div class="muted">${esc(im.reviewedNote || "")}（${esc(im.reviewedBy || "人工")}）</div>`
      : (esc(im.residualRisk) || `<span class="muted">—</span>`);
    return `<tr>
      <td>${esc(im.callerName || im.callerId)}<div class="muted mono">${esc(im.callerId)}</div></td>
      <td>${esc(im.title || im.changeId)}<div class="muted mono">${esc(im.fingerprint.slice(0, 12))}</div></td>
      <td class="mono">${esc(im.field || "—")}</td>
      <td>${tag(im.status, im.status)}${im.resolveReason ? `<div class="muted">${esc(im.resolveReason)}</div>` : ""}</td>
      <td class="mono">${esc(im.introducedIn)}</td>
      <td class="mono">${esc(im.fixedIn)}</td>
      <td>${manual}</td>
      <td>${im.status === "open"
        ? `<button class="ghost" onclick="openJudge('${esc(im.fingerprint)}')">标记误报/风险</button>`
        : `<span class="muted">无需操作</span>`}</td>
    </tr>`;
  }).join("") || `<tr><td colspan="8" class="muted">暂无影响记录。</td></tr>`;
}

function render() {
  if (!state) return;
  renderSummary();
  renderChanges();
  renderImpacts();
}
function render() {
  if (!state) return;
  renderSummary();
  renderChanges();
  renderImpacts();
}

async function refresh() {
  try {
    state = await api("/api/registry");
    render();
  } catch (err) {
    toast("加载登记失败: " + err.message, true);
  }
}

$("btn-rescan").onclick = async () => {
  try {
    await api("/api/scan", { method: "POST" });
    await refresh();
    toast("重新扫描完成，人工判断与既有影响状态已保留。");
  } catch (err) {
    toast(err.message, true);
  }
};

$("btn-register").onclick = async () => {
  const payload = {
    id: $("c-id").value.trim(),
    name: $("c-name").value.trim(),
    team: $("c-team").value.trim(),
    currentVersion: $("c-version").value,
    expectedRevision: state ? state.revision : -1,
  };
  try {
    state = await api("/api/callers", { method: "POST", body: JSON.stringify(payload) });
    render();
    toast("调用方 " + payload.id + " 已登记，已按当前版本生成影响清单。");
    $("c-id").value = $("c-name").value = $("c-team").value = "";
  } catch (err) {
    toast("登记被拒绝（并发登记保留旧值）: " + err.message, true);
    refresh();
  }
};

$("btn-upgrade").onclick = async () => {
  const payload = {
    callerId: $("u-caller").value,
    newVersion: $("u-version").value,
    expectedRevision: state ? state.revision : -1,
  };
  if (!payload.callerId) {
    toast("请先登记并选择调用方。", true);
    return;
  }
  try {
    const view = await api("/api/callers/upgrade", {
      method: "POST", body: JSON.stringify(payload),
    });
    state = view;
    render();
    const u = view.upgrade;
    toast(`升级 ${u.callerId}：${u.fromVersion} → ${u.toVersion}，` +
      `撤销 ${u.revoked} 条对应影响，保留 ${u.skippedManual} 条人工误报标记。`);
  } catch (err) {
    toast(err.message, true);
    refresh();
  }
};

window.advanceLifecycle = async (fingerprint, lifecycle) => {
  try {
    state = await api("/api/lifecycle", {
      method: "POST",
      body: JSON.stringify({ fingerprint, lifecycle }),
    });
    render();
    toast("生命周期已推进为 " + lifecycle + "。");
  } catch (err) {
    toast(err.message, true);
  }
};

window.openJudge = (fingerprint) => {
  const existing = state.changes.find((c) => c.fingerprint === fingerprint);
  const j = existing && existing.judgment ? existing.judgment : {};
  const residual = window.prompt("剩余风险描述（人工判断，重扫不会覆盖）:", j.residualRisk || "");
  if (residual === null) return;
  const markFP = window.confirm(
    "确定 = 标记为误报；取消 = 保留为真实影响（仅保存剩余风险描述）。");
  const note = window.prompt("复核备注:", j.note || "") || "";
  const reviewedBy = window.prompt("复核人:", j.reviewedBy || "") || "manual";
  api("/api/judgments", {
    method: "POST",
    body: JSON.stringify({
      fingerprint,
      falsePositive: markFP,
      residualRisk: residual,
      note,
      reviewedBy,
    }),
  }).then((view) => {
    state = view;
    render();
    toast(markFP ? "已标记误报，该判断不会被重新扫描覆盖。" : "人工判断已保存。");
  }).catch((err) => toast(err.message, true));
};

refresh();
