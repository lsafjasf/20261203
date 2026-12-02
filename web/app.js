const $ = (id) => document.getElementById(id);

async function api(path, opts) {
  const res = await fetch(path, opts);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
}

async function loadTools() {
  const { tools } = await api("/api/tools");
  $("tool").innerHTML = tools
    .map((t) => `<option value="${esc(t.id)}">[${esc(t.kind)}] ${esc(t.name)}</option>`)
    .join("");
  $("showRaw").onclick = () => {
    const t = tools.find((x) => x.id === $("tool").value);
    $("raw").hidden = false;
    $("raw").textContent = JSON.stringify(t.payload, null, 2);
  };
}

function chainHTML(call) {
  const terminated = call.status === "terminated";
  const nodes = [
    `<span class="node">工具返回 (mock)</span>`,
    `<span class="node">策略匹配 ${call.hits ? call.hits.length : 0} 处</span>`,
    terminated
      ? `<span class="node fail">脱敏失败 · 结果已终止</span>`
      : `<span class="node">脱敏完成</span>`,
  ];
  if (!terminated) nodes.push(`<span class="node">送入模型上下文</span>`);
  return `<div class="chain">${nodes.join('<span class="arrow">→</span>')}</div>`;
}

function hitsTable(hits) {
  if (!hits || !hits.length) return "";
  const rows = hits
    .map(
      (h) => `<tr>
        <td>${esc(h.path)}</td>
        <td>${esc(h.policy_id)}</td>
        <td>${esc(h.strategy)}</td>
        <td>${h.hidden_len} 字符</td>
        <td>${h.token ? `<code class="tok" title="点击填入恢复面板" onclick="fillToken('${esc(h.token)}')">${esc(h.token)}</code>` : "—"}</td>
      </tr>`
    )
    .join("");
  return `<table><thead><tr><th>字段</th><th>命中策略</th><th>策略</th><th>隐藏片段</th><th>恢复令牌</th></tr></thead><tbody>${rows}</tbody></table>`;
}

window.fillToken = (t) => {
  $("token").value = t;
  $("token").focus();
};

function callHTML(c) {
  const redacted = c.redacted
    ? `<pre>${esc(JSON.stringify(c.redacted, null, 2))}</pre>`
    : `<p class="muted">错误：${esc(c.error || "")}（该工具结果未进入模型上下文）</p>`;
  return `<div class="call">
    <div class="meta">
      <span class="badge ${c.status}">${c.status === "redacted" ? "已脱敏" : "已终止"}</span>
      <span>${esc(c.tool_name)}</span>
      <span>caller=${esc(c.caller)}</span>
      <span>model=${esc(c.model)}</span>
      <span>purpose=${esc(c.purpose)}</span>
      <span>audit=${esc(c.audit_id)}</span>
      <span>${esc(c.time)}</span>
    </div>
    ${chainHTML(c)}
    ${hitsTable(c.hits)}
    ${redacted}
  </div>`;
}

async function loadCalls() {
  const { calls } = await api("/api/calls");
  $("calls").innerHTML = calls && calls.length ? calls.map(callHTML).join("") : "暂无调用记录";
}

async function run() {
  const body = {
    tool_id: $("tool").value,
    caller: $("caller").value,
    model: $("model").value,
    purpose: $("purpose").value,
  };
  await api("/api/calls", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  await loadCalls();
}

async function recover() {
  const out = $("recoverOut");
  try {
    const res = await api("/api/recover", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Role": "auditor",
        "X-Auditor": $("auditor").value,
      },
      body: JSON.stringify({ token: $("token").value.trim(), reason: $("reason").value.trim() }),
    });
    out.innerHTML = `<pre>原始片段：${esc(res.original)}</pre>`;
  } catch (e) {
    out.innerHTML = `<p style="color:var(--bad)">${esc(e.message)}</p>`;
  }
}

async function accessLog() {
  const out = $("recoverOut");
  try {
    const { access_log } = await api("/api/access-log", {
      headers: { "X-Role": "auditor", "X-Auditor": $("auditor").value },
    });
    out.innerHTML = `<pre>${esc(JSON.stringify(access_log, null, 2))}</pre>`;
  } catch (e) {
    out.innerHTML = `<p style="color:var(--bad)">${esc(e.message)}</p>`;
  }
}

$("run").onclick = () => run().catch((e) => alert(e.message));
$("recover").onclick = recover;
$("accessLog").onclick = accessLog;

loadTools().then(loadCalls).catch((e) => alert(e.message));
