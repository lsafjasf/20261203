const api = (path, opts) =>
  fetch(path, opts).then(async (r) => {
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(data.error || r.statusText), { data });
    return data;
  });
const post = (path, body) =>
  api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body || {}) });
const put = (path, body) =>
  api(path, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

function toast(msg) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.style.display = "block";
  setTimeout(() => (t.style.display = "none"), 3000);
}

let currentRoute = null;

async function loadRoutes() {
  const routes = await api("/api/routes");
  const list = document.getElementById("route-list");
  list.innerHTML = "";
  routes.forEach((r) => {
    const div = document.createElement("div");
    div.className = "route-item" + (currentRoute === r.id ? " active" : "");
    div.innerHTML = `<span class="method">${esc(r.method)}</span>${esc(r.path)}`;
    div.onclick = () => { currentRoute = r.id; loadRoutes(); loadDetail(r.id); };
    list.appendChild(div);
  });
  const impact = await api("/api/impact");
  const box = document.getElementById("impact");
  box.innerHTML = impact.length === 0 ? "<p>无失效示例。</p>" : "";
  impact.forEach((i) => {
    const div = document.createElement("div");
    div.className = "panel";
    div.innerHTML = `<b>${esc(i.method)} ${esc(i.path)}</b><br>
      <span class="stale">失效示例: ${i.staleExamples.map(esc).join(", ")}</span><br>
      受影响调用方: ${i.affectedCallers.map((c) => esc(c.name)).join(", ") || "无"}`;
    box.appendChild(div);
  });
}

async function loadDetail(id) {
  const d = await api(`/api/routes/${id}`);
  const main = document.getElementById("content");
  if (!d.doc) { main.innerHTML = "<p>文档尚未生成。</p>" + actionsHtml(id); bindActions(id); return; }
  const doc = d.doc;
  let html = `<h1>${esc(doc.method)} ${esc(doc.path)}</h1>
    <p>Schema 源版本: v${doc.schemaVersion} ｜ 生成时间: ${esc(doc.generatedAt)}</p>
    ${actionsHtml(id)}
    <h2>字段</h2><table><tr><th>字段</th><th>类型</th><th>必填</th><th>说明</th><th>来源</th><th>人工修订</th></tr>`;
  doc.fields.forEach((f) => {
    html += `<tr><td>${esc(f.name)}</td><td>${esc(f.type)}</td><td>${f.required ? "是" : "否"}</td>
      <td>${esc(f.description)}</td>
      <td>${f.source === "manual" ? '<span class="manual">人工</span>' : "mock"}</td>
      <td><button data-ov="${esc(f.name)}">修订</button></td></tr>`;
  });
  html += `</table><h2>状态码</h2><table><tr><th>状态码</th><th>说明</th></tr>`;
  doc.statusCodes.forEach((s) => { html += `<tr><td>${s.code}</td><td>${esc(s.description)}</td></tr>`; });
  html += `</table><h2>错误码</h2><table><tr><th>错误码</th><th>HTTP</th><th>说明</th></tr>`;
  doc.errorCodes.forEach((e) => { html += `<tr><td>${esc(e.code)}</td><td>${e.http}</td><td>${esc(e.message)}</td></tr>`; });
  html += `</table><h2>示例</h2>`;
  (d.examples || []).forEach((ex) => {
    const tag = ex.stale ? '<span class="stale">[已失效] ' + esc(ex.invalidReason) + "</span>" : (ex.valid ? "" : '<span class="stale">[校验失败]</span>');
    html += `<div class="panel"><b>${esc(ex.kind)}</b> ${ex.statusCode || ""} ${tag}<pre>${esc(pretty(ex.body))}</pre></div>`;
  });
  html += `<h2>登记调用方</h2><ul>`;
  (d.callers || []).forEach((c) => { html += `<li>${esc(c.name)}（${esc(c.contact)}）</li>`; });
  html += `</ul><h2>快照</h2><div id="snaps"></div>`;
  main.innerHTML = html;
  bindActions(id);
  loadSnapshots(id);
}

function pretty(body) {
  try { return JSON.stringify(JSON.parse(body), null, 2); } catch { return body; }
}

function actionsHtml(id) {
  return `<div class="panel">
    <button id="btn-validate">生成前校验</button>
    <button id="btn-generate">重新生成</button>
    <input id="schema-ver" type="number" min="1" placeholder="schema 版本" style="width:90px">
    <button id="btn-rebind">切换 Schema</button>
    <button id="btn-mock">mock 建议</button>
  </div>`;
}

function bindActions(id) {
  document.getElementById("btn-validate").onclick = async () => {
    const r = await post(`/api/routes/${id}/validate`);
    toast(r.valid ? "全部示例校验通过" : "存在校验失败示例: " + Object.keys(r.errors).join(", "));
  };
  document.getElementById("btn-generate").onclick = async () => {
    const r = await post(`/api/routes/${id}/generate`);
    const bad = Object.keys(r.invalidExamples || {});
    toast(bad.length ? "已生成，失效示例: " + bad.join(", ") : "文档已重新生成（人工修订已保留）");
    loadDetail(id); loadRoutes();
  };
  document.getElementById("btn-rebind").onclick = async () => {
    const v = parseInt(document.getElementById("schema-ver").value, 10);
    if (!v) return toast("请输入 schema 版本号");
    try {
      const r = await post(`/api/routes/${id}/schema`, { version: v });
      toast(`已切换至 v${v}，失效示例 ${r.staleExampleIds.length} 个，受影响调用方 ${r.affectedCallers.length} 个`);
      loadDetail(id); loadRoutes();
    } catch (e) { toast(e.message); }
  };
  document.getElementById("btn-mock").onclick = async () => {
    const name = prompt("字段名（本地 mock 提供说明与建议）:");
    if (!name) return;
    const r = await api(`/api/mock/hint?name=${encodeURIComponent(name)}&type=string`);
    alert(`说明: ${r.description}\n建议:\n- ${r.suggestions.join("\n- ")}`);
  };
  document.querySelectorAll("[data-ov]").forEach((btn) => {
    btn.onclick = async () => {
      const text = prompt(`人工修订「${btn.dataset.ov}」的说明（重新生成不会被覆盖）:`);
      if (!text) return;
      await put("/api/overrides", { routeId: id, fieldName: btn.dataset.ov, text });
      toast("人工修订已保存，重新生成后生效");
    };
  });
}

async function loadSnapshots(id) {
  const snaps = await api(`/api/routes/${id}/snapshots`);
  const box = document.getElementById("snaps");
  if (!snaps || snaps.length === 0) { box.innerHTML = "<p>暂无快照。</p>"; return; }
  box.innerHTML = "";
  snaps.slice().reverse().forEach((s) => {
    const div = document.createElement("div");
    div.className = "panel";
    div.innerHTML = `<b>${esc(s.id)}</b> ｜ schema v${s.doc.schemaVersion} ｜ ${esc(s.createdAt)}<br>${esc(s.reason)} `;
    const btn = document.createElement("button");
    btn.textContent = "回滚到此版本";
    btn.onclick = async () => {
      await post(`/api/routes/${id}/rollback`, { snapshotId: s.id });
      toast(`已回滚到 ${s.id}（schema v${s.doc.schemaVersion}）`);
      loadDetail(id); loadRoutes();
    };
    div.appendChild(btn);
    box.appendChild(div);
  });
}

loadRoutes();
