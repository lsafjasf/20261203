"use strict";

const categoryTitles = {
  ok: "成功",
  parameter: "参数错误",
  rate_limit: "限流",
  timeout: "超时",
  security: "安全",
  upstream: "上游错误",
  structure: "结构错误",
  unknown: "未知"
};

let scenarioCatalog = [];

async function getJSON(url, options) {
  const response = await fetch(url, options);
  const data = await response.json();
  if (!response.ok) {
    throw new Error(data.error || ("HTTP " + response.status));
  }
  return data;
}

function safetyPill(safety) {
  const cls = safety === "retry_safe" ? "safe" : "unsafe";
  const label = safety === "retry_safe" ? "可重试" : "重试不安全";
  return '<span class="pill ' + cls + '">' + label + "</span>";
}

function categoryPill(category) {
  const cls = category === "ok" ? "ok" : (category === "unknown" ? "manual" : "unsafe");
  return '<span class="pill ' + cls + '">' + (categoryTitles[category] || category) + "</span>";
}

async function loadScenarios() {
  scenarioCatalog = await getJSON("/v1/scenarios");
  const select = document.getElementById("scenario");
  select.innerHTML = "";
  scenarioCatalog.forEach(function (item) {
    const option = document.createElement("option");
    option.value = item.name;
    option.textContent = item.title + "（" + item.name + "）";
    select.appendChild(option);
  });
  renderHint();
  select.addEventListener("change", renderHint);
}

function renderHint() {
  const name = document.getElementById("scenario").value;
  const item = scenarioCatalog.find(function (s) { return s.name === name; });
  const hint = document.getElementById("scenario-hint");
  if (!item) { hint.textContent = ""; return; }
  hint.innerHTML = "预期类别：" + categoryPill(item.expected_category) +
    " " + safetyPill(item.retry_safety) + "<br>" + item.description;
}

async function submitInvoke(event) {
  event.preventDefault();
  const resultBox = document.getElementById("result");
  resultBox.className = "result";
  resultBox.textContent = "调用中…";

  const payload = {
    id: document.getElementById("request-id").value.trim(),
    version: document.getElementById("version").value.trim(),
    scenario: document.getElementById("scenario").value,
    prompt: document.getElementById("prompt").value
  };

  try {
    const data = await getJSON("/v1/gateway/invoke", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    });
    renderResult(data);
    await refreshQueues();
  } catch (err) {
    resultBox.innerHTML = '<div class="error-box">请求失败：' + err.message + "</div>";
  }
}

function renderResult(data) {
  const record = data.record;
  let html = '<dl class="kv">' +
    "<dt>请求 ID</dt><dd>" + data.request_id + "</dd>" +
    "<dt>最终类别</dt><dd>" + categoryPill(data.final_category) + "</dd>" +
    "<dt>重试安全性</dt><dd>" + safetyPill(data.retry_safety) + "</dd>" +
    "<dt>处置</dt><dd>" + data.disposition + "</dd>" +
    "<dt>尝试次数</dt><dd>" + data.attempt_count + "</dd>" +
    "<dt>人工处理</dt><dd>" + (data.needs_manual
      ? '<span class="pill manual">需要（' + data.manual_reason + "）</span>"
      : '<span class="pill safe">不需要</span>') + "</dd>" +
    "</dl>";

  if (data.final_response) {
    html += '<p class="hint">最终响应仅来自版本绑定校验通过的最后一次成功调用，不与旧响应混用。</p>';
  }

  html += '<div class="chain"><strong>降级链 / 处置记录</strong>';
  record.degradation_chain.forEach(function (link) {
    html += '<div class="chain-step ' + link.action + '">#' + link.seq +
      " " + (categoryTitles[link.category] || link.category) +
      " → " + actionText(link.action) +
      (link.discarded_as_stale
        ? ' <span class="stale-tag">[旧响应已丢弃，禁止混用]</span>' : "") +
      (link.note ? "<br><span class='hint'>" + link.note + "</span>" : "") +
      "</div>";
  });
  html += "</div>";

  const box = document.getElementById("result");
  box.className = "result";
  box.innerHTML = html;
}

function actionText(action) {
  if (action === "retry") return "重试";
  if (action === "accept") return "接受";
  return "停止";
}

async function refreshQueues() {
  const [manual, records] = await Promise.all([
    getJSON("/v1/gateway/manual"),
    getJSON("/v1/gateway/records")
  ]);
  renderManual(manual);
  renderRecords(records);
}

function renderManual(items) {
  const unresolved = items.filter(function (i) { return !i.resolved; });
  document.getElementById("manual-count").textContent = String(unresolved.length);
  const tbody = document.querySelector("#manual-table tbody");
  tbody.innerHTML = "";
  items.forEach(function (item) {
    const tr = document.createElement("tr");
    tr.innerHTML = "<td>" + item.request_id + "</td>" +
      "<td>" + categoryPill(item.category) + "</td>" +
      "<td>" + safetyPill(item.retry_safety) + "</td>" +
      "<td>" + item.reason + "</td>" +
      "<td>" + (item.resolved ? "已处理" : '<span class="pill manual">待人工</span>') + "</td>" +
      "<td>" + (item.resolved ? "—" :
        '<button class="small" data-id="' + item.request_id + '">标记已处理</button>') + "</td>";
    tbody.appendChild(tr);
  });
  tbody.querySelectorAll("button").forEach(function (button) {
    button.addEventListener("click", function () {
      resolveManual(button.dataset.id);
    });
  });
}

async function resolveManual(id) {
  const note = window.prompt("人工处理备注（可留空）：", "已人工确认并处置");
  if (note === null) return;
  await getJSON("/v1/gateway/manual/" + encodeURIComponent(id), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ note: note })
  });
  await refreshQueues();
}

function renderRecords(items) {
  const tbody = document.querySelector("#records-table tbody");
  tbody.innerHTML = "";
  items.forEach(function (item) {
    const tr = document.createElement("tr");
    tr.style.cursor = "pointer";
    tr.innerHTML = "<td>" + item.request_id + "</td>" +
      "<td>" + categoryPill(item.final_category) + "</td>" +
      "<td>" + safetyPill(item.retry_safety) + "</td>" +
      "<td>" + item.disposition + "</td>" +
      "<td>" + (item.attempt_count || "查看") + "</td>" +
      "<td>" + (item.needs_manual ? "是" : "否") + "</td>" +
      "<td class='hint'>点击查看 JSON</td>";
    tr.addEventListener("click", function () { showRecord(item.request_id); });
    tbody.appendChild(tr);
  });
}

async function showRecord(id) {
  const detail = document.getElementById("record-detail");
  detail.hidden = false;
  detail.textContent = "加载中…";
  const record = await getJSON("/v1/gateway/records/" + encodeURIComponent(id));
  detail.textContent = JSON.stringify(record, null, 2);
}

document.getElementById("invoke-form").addEventListener("submit", submitInvoke);
loadScenarios().then(refreshQueues).catch(function (err) {
  document.getElementById("result").innerHTML =
    '<div class="error-box">初始化失败：' + err.message + "</div>";
});
