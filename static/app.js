"use strict";

let STATE = null;   // {state, ranking}
let HISTORY = [];

async function api(path, method, body) {
  const opt = { method: method || "GET", headers: {} };
  if (body !== undefined) {
    opt.headers["Content-Type"] = "application/json";
    opt.body = JSON.stringify(body);
  }
  const res = await fetch(path, opt);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function fmt(n, digits) {
  if (n === null || n === undefined) return "-";
  return Number(n).toLocaleString("zh-CN", { maximumFractionDigits: digits === undefined ? 2 : digits });
}

async function reload() {
  STATE = await api("/api/state");
  HISTORY = await api("/api/rankings");
  renderAll();
}

function renderAll() {
  const st = STATE.state;
  document.getElementById("meta").textContent =
    "基准币种: " + st.baseCurrency + " | 必需资质: " + st.requiredQuals.join("、");
  renderWeights(st);
  renderFx(st);
  renderRanking(st, STATE.ranking);
  renderConclusions(st);
  renderRecommend(st, STATE.ranking);
  renderHistory();
}

function renderWeights(st) {
  const box = document.getElementById("weights");
  box.innerHTML = "";
  st.metrics.forEach(m => {
    const row = document.createElement("span");
    row.className = "weight-row";
    row.innerHTML = "<label>" + m.name + " (" + m.version + ") </label>";
    const input = document.createElement("input");
    input.type = "number"; input.step = "0.05"; input.min = "0";
    input.value = m.weight; input.dataset.metric = m.id;
    row.appendChild(input);
    box.appendChild(row);
  });
}

function renderFx(st) {
  const box = document.getElementById("fx");
  box.innerHTML = "";
  Object.keys(st.fxRates).forEach(cur => {
    if (cur === st.baseCurrency) return;
    const row = document.createElement("span");
    row.className = "fx-row";
    row.innerHTML = "<label>" + cur + " → " + st.baseCurrency + " </label>";
    const input = document.createElement("input");
    input.type = "number"; input.step = "0.01"; input.min = "0";
    input.value = st.fxRates[cur]; input.dataset.currency = cur;
    row.appendChild(input);
    box.appendChild(row);
  });
}

function renderRanking(st, ranking) {
  const head = document.getElementById("resultHead");
  const body = document.getElementById("resultBody");
  const info = document.getElementById("rankingInfo");
  head.innerHTML = ""; body.innerHTML = ""; info.textContent = "";
  if (!ranking) { info.textContent = "暂无排名"; return; }
  info.textContent = "排名 " + ranking.id + " | 触发: " + ranking.trigger +
    " | " + ranking.createdAt;

  let hdr = "<th>名次</th><th>供应商</th><th>年化成本(" + st.baseCurrency + ")</th>";
  st.metrics.forEach(m => { if (m.id !== "price") hdr += "<th>" + m.name + "</th>"; });
  hdr += "<th>总分</th><th>标记</th>";
  head.innerHTML = hdr;

  ranking.results.forEach(r => {
    const tr = document.createElement("tr");
    if (r.tied) tr.className = "tied";
    if (!r.qualified) tr.className += " unqualified";
    let html = "<td>" + (r.rank > 0 ? r.rank : "—") + "</td><td>" + r.name + "</td>";
    html += "<td>" + (r.annualCost != null ? fmt(r.annualCost, 0) : "不可比") + "</td>";
    r.cells.forEach(c => {
      if (c.metricId === "price") return;
      if (!c.comparable) {
        html += "<td><span class='nc'>不可比</span><br><span class='nc'>" + c.reason + "</span></td>";
      } else {
        html += "<td>" + fmt(c.raw) + " <span class='nc'>(" + fmt(c.score, 1) + "分)</span></td>";
      }
    });
    html += "<td>" + (r.totalScore != null ? fmt(r.totalScore, 1) : "不可比") + "</td>";
    html += "<td>";
    if (!r.qualified) html += "<span class='badge warn'>缺资质:" + r.missingQuals.join("、") + "</span>";
    if (r.hasMissing) html += "<span class='badge warn'>有不可比项</span>";
    if (r.tied) html += "<span class='badge tie'>并列</span>";
    html += "</td>";
    tr.innerHTML = html;
    body.appendChild(tr);
  });
  renderTiePanel(ranking);
}

function renderTiePanel(ranking) {
  const panel = document.getElementById("tiePanel");
  panel.innerHTML = "";
  const groups = {};
  ranking.results.forEach(r => { if (r.tied) (groups[r.rank] = groups[r.rank] || []).push(r); });
  Object.keys(groups).forEach(rank => {
    const div = document.createElement("div");
    div.innerHTML = "<p>第 " + rank + " 名并列,可人工调整并列顺序(自动重算不会覆盖):</p>";
    const list = document.createElement("ol");
    groups[rank].forEach(r => {
      const li = document.createElement("li");
      li.textContent = r.name + " ";
      const up = document.createElement("button");
      up.textContent = "上移";
      up.onclick = () => {
        const ids = Array.from(list.children).map(x => x.dataset.sid);
        const i = ids.indexOf(r.supplierId);
        if (i > 0) { [ids[i - 1], ids[i]] = [ids[i], ids[i - 1]]; saveTie(ranking.id, ids); }
      };
      li.dataset.sid = r.supplierId;
      li.appendChild(up);
      list.appendChild(li);
    });
    div.appendChild(list);
    panel.appendChild(div);
  });
}

async function saveTie(rankingId, order) {
  await api("/api/tie", "POST", { rankingId, order, note: "人工调整并列顺序" });
  await reload();
}

function renderConclusions(st) {
  const box = document.getElementById("conclusions");
  box.innerHTML = "";
  st.suppliers.forEach(s => {
    const div = document.createElement("div");
    div.className = "conclusion-row";
    const existing = st.conclusions[s.id];
    div.innerHTML = "<label>" + s.name + "</label><br>";
    const ta = document.createElement("textarea");
    ta.value = existing ? existing.text : "";
    ta.placeholder = "人工结论(自动重算与汇率回刷不会覆盖)";
    const btn = document.createElement("button");
    btn.textContent = "保存";
    btn.onclick = async () => {
      await api("/api/conclusion", "POST", { supplierId: s.id, text: ta.value });
      await reload();
    };
    div.appendChild(ta); div.appendChild(btn);
    if (existing) {
      const t = document.createElement("span");
      t.className = "hint";
      t.textContent = "更新于 " + existing.updatedAt;
      div.appendChild(t);
    }
    box.appendChild(div);
  });
}

function renderRecommend(st, ranking) {
  const box = document.getElementById("recommend");
  box.innerHTML = "";
  if (!ranking) return;
  ranking.results.forEach(r => {
    if (r.rank === 0) return;
    const div = document.createElement("div");
    div.className = "rec-row";
    const cb = document.createElement("input");
    cb.type = "checkbox"; cb.dataset.sid = r.supplierId;
    const reason = document.createElement("input");
    reason.type = "text"; reason.placeholder = "推荐理由"; reason.dataset.sid = r.supplierId;
    div.appendChild(cb);
    div.appendChild(document.createTextNode(" " + r.name + " "));
    div.appendChild(reason);
    box.appendChild(div);
  });
}

function renderHistory() {
  const ul = document.getElementById("history");
  ul.innerHTML = "";
  HISTORY.slice().reverse().forEach(h => {
    const li = document.createElement("li");
    li.textContent = h.createdAt + " | " + h.trigger + " | 榜首: " + (h.top || "—") + " | " + h.id;
    ul.appendChild(li);
  });
}

document.getElementById("recompute").onclick = async () => {
  const weights = {};
  document.querySelectorAll("#weights input").forEach(i => {
    weights[i.dataset.metric] = parseFloat(i.value) || 0;
  });
  await api("/api/weights", "POST", { weights });
  await reload();
};

document.getElementById("refreshFx").onclick = async () => {
  const rates = {};
  document.querySelectorAll("#fx input").forEach(i => {
    rates[i.dataset.currency] = parseFloat(i.value) || 0;
  });
  const res = await api("/api/fx", "POST", { rates });
  const names = Object.keys(res.affected).filter(k => res.affected[k]);
  document.getElementById("fxResult").textContent =
    "已回刷,仅影响供应商: " + (names.join("、") || "无");
  await reload();
};

document.getElementById("saveSnapshot").onclick = async () => {
  const recommended = [], reasons = {};
  document.querySelectorAll("#recommend input[type=checkbox]").forEach(cb => {
    if (cb.checked) recommended.push(cb.dataset.sid);
  });
  document.querySelectorAll("#recommend input[type=text]").forEach(t => {
    if (t.value.trim()) reasons[t.dataset.sid] = t.value.trim();
  });
  const res = await api("/api/snapshot", "POST", { recommended, reasons });
  document.getElementById("snapshotResult").textContent =
    "已写入 data/snapshots/" + res.file;
};

reload().catch(e => alert(e.message));
