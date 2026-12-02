const $ = (sel) => document.querySelector(sel);

let state = { rules: [], explanations: [], exceptions: [], conflicts: [] };

async function api(path, method, body) {
  const res = await fetch(path, {
    method: method || "GET",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg) {
  const el = $("#toast");
  el.textContent = msg;
  el.hidden = false;
  setTimeout(() => (el.hidden = true), 2500);
}

function fmtDate(iso) {
  return iso ? iso.slice(0, 10) : "";
}

function ruleById(id) {
  return state.rules.find((r) => r.id === id);
}

function discountText(rule) {
  return rule.discount.kind === "percent"
    ? `按 ${rule.discount.value}% 结算`
    : `立减 ¥${rule.discount.value}`;
}

async function refresh() {
  state = await api("/api/state");
  renderConflicts();
  renderRules();
  renderExplanations();
  renderExceptions();
}

function renderConflicts() {
  const box = $("#conflicts");
  box.innerHTML = "";
  if (!state.conflicts.length) {
    box.innerHTML = '<div class="empty">当前没有地域与生效期均重叠的冲突规则。</div>';
    return;
  }
  for (const g of state.conflicts) {
    const group = document.createElement("div");
    group.className = "conflict-group";
    const cols = g.ruleIds
      .map((id) => {
        const r = ruleById(id);
        if (!r) return "";
        return `<div class="col">
          <strong>${r.name}</strong><br>
          优先级 ${r.priority} · ${discountText(r)}<br>
          ${fmtDate(r.start)} ~ ${fmtDate(r.end)}
        </div>`;
      })
      .join("");
    group.innerHTML = `
      <div class="title">地区「${g.region}」在 ${fmtDate(g.overlapStart)} ~ ${fmtDate(g.overlapEnd)} 存在 ${g.ruleIds.length} 条规则重叠，请对照处理：</div>
      <div class="conflict-cols">${cols}</div>`;
    box.appendChild(group);
  }
}

function renderRules() {
  const box = $("#rules");
  const rows = state.rules
    .map((r) => {
      const status = r.active
        ? ""
        : '<span class="badge inactive">已停用</span>';
      const revoke = r.prev
        ? `<button class="ghost" data-act="revoke" data-id="${r.id}">撤销变更</button>`
        : "";
      return `<tr>
        <td>${r.name}<br>${status}</td>
        <td>${r.priority}</td>
        <td>${r.regions.join("、")}</td>
        <td>${fmtDate(r.start)} ~ ${fmtDate(r.end)}</td>
        <td>${discountText(r)}</td>
        <td>
          ${r.active ? `<button class="warn" data-act="deactivate" data-id="${r.id}">停用</button>` : ""}
          <button class="ghost" data-act="period" data-id="${r.id}">改期</button>
          ${revoke}
          <button class="ghost" data-act="history" data-id="${r.id}">历史</button>
          <button class="ghost" data-act="exception" data-id="${r.id}">加例外</button>
        </td>
      </tr>`;
    })
    .join("");
  box.innerHTML = `<table>
    <thead><tr><th>规则</th><th>优先级</th><th>地域</th><th>生效期</th><th>优惠</th><th>操作</th></tr></thead>
    <tbody>${rows}</tbody></table>`;
}

function renderExplanations() {
  const box = $("#explanations");
  box.innerHTML = "";
  if (!state.explanations.length) {
    box.innerHTML = '<div class="empty">暂无说明。</div>';
    return;
  }
  for (const e of state.explanations) {
    const r = ruleById(e.ruleId);
    const card = document.createElement("div");
    card.className = "exp-card";
    const badges =
      (e.affected ? '<span class="badge affected">受影响待确认</span>' : "") +
      (e.manualEdit ? '<span class="badge manual">人工修改</span>' : "");
    card.innerHTML = `
      <div class="meta">${r ? r.name : e.ruleId} · ${e.region} · 版本 v${e.version} ${badges}</div>
      <div class="text">${e.text}</div>
      <div class="example">${e.example}</div>
      <textarea data-exp="${e.id}" placeholder="员工可在此修改说明，修改后重算不会覆盖">${e.text}</textarea>
      <button class="ghost" data-act="save-exp" data-id="${e.id}">保存修改</button>`;
    box.appendChild(card);
  }
}

function renderExceptions() {
  const box = $("#exceptions");
  if (!state.exceptions.length) {
    box.innerHTML = '<div class="empty">暂无例外。</div>';
    return;
  }
  box.innerHTML = state.exceptions
    .map((x) => {
      const r = ruleById(x.ruleId);
      return `<div class="exc-item">
        <strong>${x.subject}</strong>（${r ? r.name : x.ruleId} · ${x.region}）<br>
        ${x.explanation}
      </div>`;
    })
    .join("");
}

async function onRuleAction(act, id) {
  try {
    if (act === "deactivate") {
      if (!confirm("停用该规则？受影响说明只会被标记，不会被删除。")) return;
      await api(`/api/rules/${id}/deactivate`, "POST");
      toast("已停用并标记受影响说明");
    } else if (act === "period") {
      const start = prompt("新的生效日期 (YYYY-MM-DD)");
      if (!start) return;
      const end = prompt("新的失效日期 (YYYY-MM-DD)");
      if (!end) return;
      await api(`/api/rules/${id}/period`, "POST", { start, end });
      toast("生效期已修改并标记受影响说明");
    } else if (act === "revoke") {
      await api(`/api/rules/${id}/revoke`, "POST");
      toast("已撤销变更并恢复旧说明");
    } else if (act === "history") {
      const h = await api(`/api/rules/${id}/history`);
      const lines = h.map(
        (x) => `v${x.version} [${x.reason}] ${x.createdAt.slice(0, 19)}\n${x.text}`
      );
      alert(lines.length ? lines.join("\n\n") : "暂无历史版本");
      return;
    } else if (act === "exception") {
      const region = prompt("例外地域");
      if (!region) return;
      const subject = prompt("例外对象（如类目/商品）");
      if (!subject) return;
      await api("/api/exceptions", "POST", { ruleId: id, region, subject });
      toast("例外已添加");
    }
    await refresh();
  } catch (err) {
    toast("操作失败：" + err.message);
  }
}

document.addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-act]");
  if (!btn) return;
  const { act, id } = btn.dataset;
  if (act === "save-exp") {
    const ta = document.querySelector(`textarea[data-exp="${id}"]`);
    try {
      await api(`/api/explanations/${id}/edit`, "POST", { text: ta.value });
      toast("修改已保存，重算不会覆盖");
      await refresh();
    } catch (err) {
      toast("保存失败：" + err.message);
    }
    return;
  }
  onRuleAction(act, id);
});

$("#rule-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = new FormData(e.target);
  try {
    await api("/api/rules", "POST", {
      name: f.get("name"),
      priority: Number(f.get("priority")),
      regions: f.get("regions").split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      start: f.get("start"),
      end: f.get("end"),
      kind: f.get("kind"),
      value: Number(f.get("value")),
    });
    e.target.reset();
    toast("规则已新增并生成说明");
    await refresh();
  } catch (err) {
    toast("新增失败：" + err.message);
  }
});

$("#btn-recompute").addEventListener("click", async () => {
  await api("/api/recompute", "POST");
  toast("已重算（人工修改保持不变）");
  await refresh();
});

$("#btn-refresh").addEventListener("click", refresh);

refresh().catch((err) => toast("加载失败：" + err.message));
