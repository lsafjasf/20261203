const STATUS_LABEL = {
  not_executed: "未执行",
  success: "成功",
  failed_retryable: "失败可重试",
  unknown: "结果未知",
  ended: "已手工结束",
};

const $ = (id) => document.getElementById(id);

function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.style.display = "block";
  setTimeout(() => (el.style.display = "none"), 2500);
}

async function api(path, opts) {
  const res = await fetch(path, opts);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || res.statusText);
  return body;
}

function fmtTime(iso) {
  return new Date(iso).toLocaleString("zh-CN", { hour12: false });
}

function badge(status) {
  return `<span class="badge st-${status}">${STATUS_LABEL[status] || status}</span>`;
}

async function loadChains() {
  const status = $("f-filter").value;
  const { chains } = await api("/api/chains" + (status ? `?status=${status}` : ""));
  const tbody = $("chains");
  tbody.innerHTML = "";
  for (const c of chains || []) {
    const tr = document.createElement("tr");
    const actions =
      c.status === "unknown"
        ? `<button class="ghost" data-act="reconcile" data-id="${c.id}">重新对账</button>
           <button class="warn" data-act="end" data-id="${c.id}">手工结束</button>`
        : "";
    tr.innerHTML = `
      <td>${badge(c.status)}</td>
      <td>${c.tool}</td>
      <td class="mono">${c.idempotency_key}</td>
      <td>${c.attempts.length}</td>
      <td>${fmtTime(c.updated_at)}</td>
      <td class="row-actions">
        <button class="ghost" data-act="toggle" data-id="${c.id}">明细</button>${actions}
      </td>`;
    tbody.appendChild(tr);
    const detail = document.createElement("tr");
    detail.style.display = "none";
    detail.dataset.detailFor = c.id;
    const items = c.attempts
      .map(
        (a) =>
          `<li>#${a.seq} ${badge(a.outcome)} ${fmtTime(a.finished_at)} — ${a.detail}</li>`
      )
      .join("");
    detail.innerHTML = `<td></td><td colspan="5"><ul class="attempts">${items}</ul></td>`;
    tbody.appendChild(detail);
  }
}

async function loadRecords() {
  const rec = await api("/api/records");
  $("records").textContent = JSON.stringify(rec, null, 2);
}

async function refresh() {
  await Promise.all([loadChains(), loadRecords()]);
}

$("btn-gen").addEventListener("click", () => {
  $("f-key").value = "idem-" + crypto.randomUUID().slice(0, 8);
});

$("btn-submit").addEventListener("click", async () => {
  try {
    const { chain, created } = await api("/api/calls", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        tool: $("f-tool").value,
        payload: $("f-payload").value,
        idempotency_key: $("f-key").value,
        mock_outcome: $("f-outcome").value,
      }),
    });
    toast(created ? `调用链 ${chain.id} 已创建` : "幂等键命中，返回既有调用链");
    await refresh();
  } catch (e) {
    toast("提交失败：" + e.message);
  }
});

$("btn-refresh").addEventListener("click", refresh);
$("f-filter").addEventListener("change", loadChains);

$("chains").addEventListener("click", async (e) => {
  const btn = e.target.closest("button");
  if (!btn) return;
  const id = btn.dataset.id;
  try {
    if (btn.dataset.act === "toggle") {
      const row = document.querySelector(`tr[data-detail-for="${id}"]`);
      row.style.display = row.style.display === "none" ? "" : "none";
    } else if (btn.dataset.act === "reconcile") {
      await api(`/api/chains/${id}/reconcile`, { method: "POST" });
      toast("已重新对账");
      await refresh();
    } else if (btn.dataset.act === "end") {
      const reason = prompt("结束原因（写入补偿记录）", "人工确认不再推进");
      if (reason === null) return;
      await api(`/api/chains/${id}/end`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason }),
      });
      toast("已手工结束并写入补偿记录");
      await refresh();
    }
  } catch (err) {
    toast("操作失败：" + err.message);
  }
});

refresh();
