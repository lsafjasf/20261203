"use strict";

const $ = (id) => document.getElementById(id);

function toast(msg, isError) {
  const el = $("toast");
  el.textContent = msg;
  el.style.background = isError ? "#dc2626" : "#111827";
  el.style.display = "block";
  clearTimeout(el._t);
  el._t = setTimeout(() => { el.style.display = "none"; }, 3500);
}

function esc(value) {
  const span = document.createElement("span");
  span.textContent = value == null ? "" : String(value);
  return span.innerHTML;
}

async function api(path, options) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || ("HTTP " + res.status));
  }
  return data;
}

const statusLabel = {
  quarantined: "隔离中",
  released: "已解除",
  rejected: "已驳回",
};

async function ingest() {
  const payload = {
    source: $("src").value.trim(),
    content: $("content").value,
    operator: $("ingest-operator").value.trim(),
  };
  if (!payload.source || !payload.content) {
    toast("来源和文档内容不能为空", true);
    return;
  }
  try {
    const data = await api("/api/documents", { method: "POST", body: JSON.stringify(payload) });
    if (data.quarantined) {
      toast("已隔离，记录 ID：" + data.record.id);
      $("content").value = "";
      loadRecords();
    } else {
      toast(data.message || "未发现风险，无需隔离");
    }
  } catch (err) {
    toast(err.message, true);
  }
}

async function loadRecords() {
  const params = new URLSearchParams();
  [["q", "f-q"], ["source", "f-source"], ["status", "f-status"], ["code", "f-code"]]
    .forEach(([key, id]) => {
      const v = $(id).value.trim();
      if (v) params.set(key, v);
    });
  try {
    const data = await api("/api/records?" + params.toString());
    renderTable(data.records || []);
  } catch (err) {
    toast(err.message, true);
  }
}

function renderTable(records) {
  const body = $("records-body");
  if (!records.length) {
    body.innerHTML = '<tr><td colspan="7" class="muted">无匹配记录</td></tr>';
    return;
  }
  body.innerHTML = records.map((rec) => `
    <tr>
      <td class="code">${esc(rec.id.slice(0, 12))}</td>
      <td>${esc(rec.source)}</td>
      <td><span class="pill ${esc(rec.status)}">${esc(statusLabel[rec.status] || rec.status)}</span></td>
      <td>${(rec.findingCodes || []).map((c) => `<span class="code">${esc(c)}</span>`).join(" ")}</td>
      <td>${esc(rec.reason)}</td>
      <td class="muted">${esc(rec.updatedAt)}</td>
      <td><button onclick="openDetail('${esc(rec.id)}')">查看/复核</button></td>
    </tr>`).join("");
}

function verdict(ok, yes, no) {
  return `<span class="${ok ? "ok-text" : "bad-text"}">${ok ? "✓ " + yes : "✗ " + no}</span>`;
}

async function openDetail(id) {
  try {
    const [rec, mem] = await Promise.all([
      api("/api/records/" + encodeURIComponent(id)),
      api("/api/records/" + encodeURIComponent(id) + "/memory"),
    ]);
    renderDetail(rec, mem);
  } catch (err) {
    toast(err.message, true);
  }
}

function renderDetail(rec, mem) {
  $("detail-card").hidden = false;
  $("detail-card").scrollIntoView({ behavior: "smooth" });
  const review = rec.review;
  const release = rec.release;
  const audit = (rec.audit || []).map((a) => `
    <div class="audit"><b>${esc(a.action)}</b> · 操作人 ${esc(a.operator)} · ${esc(a.at)}
      ${a.detail ? "<br>" + esc(a.detail) : ""}</div>`).join("");
  $("detail").innerHTML = `
    <p><span class="muted">记录 ID：</span><span class="code">${esc(rec.id)}</span>
       &nbsp;<span class="pill ${esc(rec.status)}">${esc(statusLabel[rec.status] || rec.status)}</span></p>
    <p><span class="muted">来源：</span>${esc(rec.source)}</p>
    <p><span class="muted">隔离原因：</span>${esc(rec.reason)}</p>
    <label>文档原文（隔离快照）</label>
    <textarea readonly>${esc(rec.content)}</textarea>

    <h3 style="font-size:14px; margin-top:16px;">记忆候选判定（本地 mock）</h3>
    <p>${verdict(mem.sourceTrustworthy, "来源可信", "来源不可信")}
       <span class="muted">— ${esc(mem.trustReason)}</span></p>
    <p>${verdict(mem.withinBoundary, "未越指令边界", "越出指令边界")}
       <span class="muted">— ${esc(mem.boundaryReason)}</span></p>
    <p>综合可接受：${verdict(mem.acceptable, "可作为记忆候选", "不可作为记忆候选")}</p>

    <h3 style="font-size:14px; margin-top:16px;">人工复审</h3>
    <div class="row">
      <div><label>审核人</label><input id="rv-reviewer" value="${review ? esc(review.reviewer) : ""}"></div>
      <div><label>审核理由</label><input id="rv-reason" value="${review ? esc(review.reason) : ""}"></div>
    </div>
    <div style="margin-top:10px;">
      <button class="secondary" onclick="submitReview('${esc(rec.id)}','approved')">复审通过</button>
      <button class="danger" onclick="submitReview('${esc(rec.id)}','rejected')">复审驳回</button>
    </div>
    ${review ? `<p class="muted" style="margin-top:8px;">当前复审：${esc(review.decision)}，${esc(review.reviewer)} @ ${esc(review.at)}</p>` : ""}

    <h3 style="font-size:14px; margin-top:16px;">解除隔离</h3>
    <div class="row">
      <div><label>解除操作人</label><input id="rl-operator" value="${release ? esc(release.operator) : ""}"></div>
      <div><label>解除原因</label><input id="rl-reason" value="${release ? esc(release.reason) : ""}"></div>
    </div>
    <button onclick="submitRelease('${esc(rec.id)}')" ${rec.status === "released" ? "disabled" : ""}>解除隔离</button>
    ${release ? `<p class="muted" style="margin-top:8px;">已于 ${esc(release.at)} 由 ${esc(release.operator)} 解除：${esc(release.reason)}</p>` : ""}

    <h3 style="font-size:14px; margin-top:16px;">审计轨迹（不可变）</h3>
    ${audit}`;
}

async function submitReview(id, decision) {
  try {
    await api("/api/records/" + encodeURIComponent(id) + "/review", {
      method: "POST",
      body: JSON.stringify({
        reviewer: $("rv-reviewer").value.trim(),
        decision,
        reason: $("rv-reason").value.trim(),
      }),
    });
    toast("复审已记录：" + decision);
    await Promise.all([loadRecords(), openDetail(id)]);
  } catch (err) {
    toast(err.message, true);
  }
}

async function submitRelease(id) {
  try {
    await api("/api/records/" + encodeURIComponent(id) + "/release", {
      method: "POST",
      body: JSON.stringify({
        operator: $("rl-operator").value.trim(),
        reason: $("rl-reason").value.trim(),
      }),
    });
    toast("已解除隔离");
    await Promise.all([loadRecords(), openDetail(id)]);
  } catch (err) {
    toast(err.message, true);
  }
}

window.openDetail = openDetail;
window.submitReview = submitReview;
window.submitRelease = submitRelease;

$("ingest-btn").addEventListener("click", ingest);
$("search-btn").addEventListener("click", loadRecords);
["f-q", "f-source", "f-status", "f-code"].forEach((id) =>
  $(id).addEventListener("keydown", (e) => { if (e.key === "Enter") loadRecords(); }));
loadRecords();
