const state = { summaries: [], files: {}, reviews: {} };

async function getJSON(url) {
  const response = await fetch(url);
  if (!response.ok) throw new Error(`${url}: ${response.status}`);
  return response.json();
}

async function sendJSON(url, method, body) {
  const response = await fetch(url, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(`${url}: ${response.status}`);
  return response.json();
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[char]);
}

function renderStats(meta) {
  document.getElementById("stats").innerHTML = [
    `分析次数 ${meta.analyzeCount}`,
    `摘要更新 ${meta.summaryCount}`,
    `重复提交拦截 ${meta.duplicateHits}`,
    `文件标识 ${Object.keys(meta.files).length}`,
  ].map((item) => `<span>${item}</span>`).join("");
}

function renderCommits(commits, records) {
  const list = document.getElementById("commits");
  list.innerHTML = commits.slice().reverse().map((sha) => {
    const record = records[sha];
    return `<li>
      <strong>${escapeHTML(record.shortSha)}</strong>
      <span>${escapeHTML(record.subject)}</span>
      <small>基线 ${escapeHTML(record.baseline ? record.baseline.slice(0, 8) : "empty-tree")}
      · ${record.diffs.length} 个差异
      ${record.failures?.length ? `· ${record.failures.length} 个失败` : ""}</small>
    </li>`;
  }).join("");
}

function renderFiles(meta, summaries) {
  state.files = meta.files;
  state.summaries = summaries;
  const body = document.querySelector("#files tbody");
  body.innerHTML = summaries.map((summary) => {
    const record = meta.files[summary.fileId];
    return `<tr data-id="${escapeHTML(summary.fileId)}">
      <td><code>${escapeHTML(summary.fileId)}</code></td>
      <td>${escapeHTML(summary.path)}</td>
      <td>${escapeHTML(summary.language)}</td>
      <td>${summary.revisions}</td>
      <td>${escapeHTML(record?.status ?? "-")}</td>
    </tr>`;
  }).join("");
  body.querySelectorAll("tr").forEach((row) => {
    row.addEventListener("click", () => showDetail(row.dataset.id));
  });
}

async function showDetail(fileID) {
  const [summary, review] = await Promise.all([
    getJSON(`/api/summaries/${fileID}`),
    getJSON(`/api/reviews/${fileID}`),
  ]);
  state.reviews[fileID] = review;
  const panel = document.getElementById("detail");
  panel.classList.remove("hidden");
  const symbolRows = summary.symbols.map((symbol) =>
    `<tr><td>${escapeHTML(symbol.kind)}</td><td>${escapeHTML(symbol.name)}</td>
     <td>${escapeHTML(symbol.sig)}</td><td>${symbol.line}</td></tr>`).join("");
  const changes = (summary.symbolChanges || []).map((change) =>
    `<li>${escapeHTML(change.kind)} ${escapeHTML(change.name)} — ${escapeHTML(change.change)}</li>`).join("");
  const paragraphs = (review.paragraphs || []).map((text) =>
    `<p>${escapeHTML(text)}</p>`).join("");
  const comments = (review.comments || []).map((comment) =>
    `<li><strong>${escapeHTML(comment.author || "anonymous")}</strong>: ${escapeHTML(comment.text)}</li>`).join("");
  panel.innerHTML = `
    <h2>${escapeHTML(summary.path)} <code>${escapeHTML(fileID)}</code></h2>
    <p><b>本地 mock 目的</b>：${escapeHTML(summary.mock.purpose)}</p>
    <p><b>影响模块</b>：${summary.mock.affectedModules.map(escapeHTML).join(", ")}</p>
    <h3>符号（${summary.symbols.length}）</h3>
    <table class="symbol-table"><thead><tr><th>类型</th><th>名称</th><th>签名</th><th>行</th></tr></thead>
    <tbody>${symbolRows}</tbody></table>
    <h3>基线符号变化</h3><ul>${changes || "<li>无变化</li>"}</ul>
    <h3>人工确认</h3>
    <label><input type="checkbox" id="confirmed" ${review.confirmed ? "checked" : ""}> 已确认</label>
    <textarea id="paragraph" rows="3" placeholder="确认段落...">${escapeHTML((review.paragraphs || []).join("\n"))}</textarea>
    <button id="save-review">保存确认</button>
    <div>${paragraphs}</div>
    <h3>评论</h3><ul>${comments || "<li>暂无评论</li>"}</ul>
    <input id="comment" placeholder="写下评论...">
    <button id="add-comment">添加评论</button>`;
  document.getElementById("save-review").addEventListener("click", async () => {
    await sendJSON(`/api/reviews/${fileID}`, "PUT", {
      confirmed: document.getElementById("confirmed").checked,
      paragraphs: document.getElementById("paragraph").value
        .split("\n").map((line) => line.trim()).filter(Boolean),
    });
    await showDetail(fileID);
  });
  document.getElementById("add-comment").addEventListener("click", async () => {
    const input = document.getElementById("comment");
    if (!input.value.trim()) return;
    await sendJSON(`/api/reviews/${fileID}/comments`, "POST", {
      text: input.value, author: "reviewer",
    });
    await showDetail(fileID);
  });
}

async function bootstrap() {
  const [meta, commits, summaries, reviews] = await Promise.all([
    getJSON("/api/state"),
    getJSON("/api/commits"),
    getJSON("/api/summaries"),
    getJSON("/api/reviews"),
  ]);
  state.reviews = reviews.reviews || {};
  renderStats(meta);
  renderCommits(commits.order, commits.records);
  renderFiles(meta, summaries);
}

bootstrap().catch((error) => {
  document.body.insertAdjacentHTML("afterbegin",
    `<div class="error">${escapeHTML(error.message)}</div>`);
});
