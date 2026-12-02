"use strict";

const KIND_LABELS = { added: "新增", changed: "调整", fixed: "修复" };
const STATUS_LABELS = {
  unreleased: "未发布",
  published: "已发布",
  withdrawn: "已撤回",
  rolled_back: "已回滚",
};

let state = null;

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) {
    toast(data.error || "请求失败");
    throw new Error(data.error || res.statusText);
  }
  return data;
}

function toast(msg) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.style.display = "block";
  setTimeout(() => (el.style.display = "none"), 2200);
}

function badge(cls, text) {
  const span = document.createElement("span");
  span.className = "badge " + cls;
  span.textContent = text;
  return span;
}

function renderEntries() {
  const box = document.getElementById("entries");
  box.textContent = "";
  for (const e of state.entries || []) {
    const div = document.createElement("div");
    div.className = "entry";
    const head = document.createElement("div");
    head.appendChild(badge(e.status, STATUS_LABELS[e.status] || e.status));
    head.appendChild(badge("", KIND_LABELS[e.kind] || e.kind));
    const id = document.createElement("span");
    id.style.color = "#999";
    id.style.fontSize = "12px";
    id.textContent = " " + e.id;
    head.appendChild(id);
    const title = document.createElement("div");
    title.className = "title";
    title.textContent = e.title;
    const actions = document.createElement("div");
    actions.className = "actions";
    const addAction = (label, fn, show) => {
      if (!show) return;
      const b = document.createElement("button");
      b.textContent = label;
      b.onclick = () => fn(e.id).then(refresh).catch(() => {});
      actions.appendChild(b);
    };
    addAction("撤回", (id) => api(`/api/entries/${id}/withdraw`, "POST"),
      e.status === "unreleased" || e.status === "published");
    addAction("回滚", (id) => api(`/api/entries/${id}/rollback`, "POST"),
      e.status === "published");
    addAction("重开", (id) => api(`/api/entries/${id}/reopen`, "POST"),
      e.status === "withdrawn" || e.status === "rolled_back");
    div.append(head, title, actions);
    box.appendChild(div);
  }
  if (!state.entries || !state.entries.length) {
    box.innerHTML = '<div class="empty">暂无来源条目</div>';
  }
}

function renderDraft() {
  document.getElementById("draft-version").textContent =
    "当前草稿：" + (state.draft ? state.draft.version : "-");
  const box = document.getElementById("draft");
  box.textContent = "";
  const sections = state.sections || {};
  let any = false;
  for (const kind of ["added", "changed", "fixed"]) {
    const items = sections[kind] || [];
    const h = document.createElement("h3");
    h.textContent = KIND_LABELS[kind] + "（" + items.length + "）";
    box.appendChild(h);
    if (!items.length) {
      const empty = document.createElement("div");
      empty.className = "empty";
      empty.textContent = "暂无条目";
      box.appendChild(empty);
      continue;
    }
    any = true;
    items.forEach((item, idx) => box.appendChild(renderNote(item, kind, idx, items.length)));
  }
  document.getElementById("btn-publish").disabled = !any;
}

function renderNote(item, kind, idx, count) {
  const div = document.createElement("div");
  div.className = "note" + (item.stale ? " stale-item" : "") + (item.hidden ? " hidden-item" : "");
  const head = document.createElement("div");
  head.className = "row";
  head.appendChild(badge("", item.entry_id));
  if (item.stale) head.appendChild(badge("stale", "已过期：" + item.stale_reason));
  if (item.manual) head.appendChild(badge("manual", "人工修改"));
  if (item.hidden) head.appendChild(badge("hidden-flag", "已隐藏"));
  const ta = document.createElement("textarea");
  ta.value = item.text;
  ta.onchange = () =>
    api(`/api/notes/${item.entry_id}`, "PUT", { text: ta.value }).then(refresh).catch(() => {});
  const row = document.createElement("div");
  row.className = "row";
  const mk = (label, fn, disabled) => {
    const b = document.createElement("button");
    b.textContent = label;
    b.disabled = !!disabled;
    b.onclick = fn;
    row.appendChild(b);
  };
  mk("上移", () => move(kind, idx, -1), idx === 0);
  mk("下移", () => move(kind, idx, 1), idx === count - 1);
  mk(item.hidden ? "取消隐藏" : "隐藏", () =>
    api(`/api/notes/${item.entry_id}`, "PUT", { hidden: !item.hidden }).then(refresh).catch(() => {}));
  if (item.manual) {
    mk("还原为生成文本", () =>
      api(`/api/notes/${item.entry_id}`, "PUT", { text: item.generated }).then(refresh).catch(() => {}));
  }
  div.append(head, ta, row);
  return div;
}

function move(kind, idx, delta) {
  const ids = (state.sections[kind] || []).map((i) => i.entry_id);
  const j = idx + delta;
  if (j < 0 || j >= ids.length) return;
  const tmp = ids[idx];
  ids[idx] = ids[j];
  ids[j] = tmp;
  api("/api/notes-order", "PUT", { kind, ids }).then(refresh).catch(() => {});
}

function renderVersions() {
  const box = document.getElementById("versions");
  box.textContent = "";
  const versions = state.versions || [];
  if (!versions.length) {
    box.innerHTML = '<div class="empty">暂无已发布版本</div>';
    return;
  }
  for (const v of versions) {
    const div = document.createElement("div");
    div.className = "version";
    div.textContent = v.id + " · " + new Date(v.published_at).toLocaleString();
    div.onclick = () => showSnapshot(v.id);
    box.appendChild(div);
  }
}

async function showSnapshot(id) {
  const v = await api(`/api/versions/${id}`);
  const box = document.getElementById("snapshot");
  box.textContent = "";
  const h = document.createElement("h4");
  h.textContent = "快照 " + v.id + "（不可修改）";
  box.appendChild(h);
  for (const kind of ["added", "changed", "fixed"]) {
    const items = (v.sections && v.sections[kind]) || [];
    if (!items.length) continue;
    const sub = document.createElement("h4");
    sub.textContent = KIND_LABELS[kind];
    const ul = document.createElement("ul");
    for (const item of items) {
      const li = document.createElement("li");
      li.textContent = item.text;
      ul.appendChild(li);
    }
    box.append(sub, ul);
  }
}

function render() {
  renderEntries();
  renderDraft();
  renderVersions();
}

async function refresh() {
  state = await api("/api/state");
  render();
}

document.getElementById("btn-generate").onclick = () =>
  api("/api/generate", "POST")
    .then((s) => { state = s; render(); toast("已重新生成，人工修改已保留"); })
    .catch(() => {});
document.getElementById("btn-publish").onclick = () =>
  api("/api/publish", "POST")
    .then((s) => { state = s; render(); toast("已发布并写入历史快照"); })
    .catch(() => {});

refresh().catch(() => toast("加载失败"));
