"use strict";

const fmt = (ms) => {
  if (ms === undefined || ms === null || ms < 0) return "—";
  if (ms < 1000) return `${ms} ms`;
  return `${(ms / 1000).toFixed(1)} s`;
};

const badge = (status) =>
  `<span class="badge ${status}">${status}</span>`;

function toast(message, isError = false) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.className = isError ? "toast error" : "toast";
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 3500);
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

function renderCapacity(snap) {
  document.getElementById("capTotal").textContent = snap.globalCapacity;
  document.getElementById("capInUse").textContent = snap.globalInUse;
  document.getElementById("capAvailable").textContent = snap.globalAvailable;
  document.getElementById("capQueued").textContent = snap.queued;
  document.getElementById("capCompleted").textContent = snap.completed;
  document.getElementById("capCanceled").textContent = snap.canceled;

  const body = document.querySelector("#tenantTable tbody");
  body.innerHTML = snap.tenants
    .map(
      (t) => `<tr>
        <td>${t.tenantId}</td>
        <td>${t.plan}</td>
        <td>${t.capacity}</td>
        <td>${t.running}</td>
        <td>${t.queued}</td>
        <td>${t.completed}</td>
        <td>${t.canceled}</td>
        <td>${t.rejected}</td>
        <td>${t.consumedMs}</td>
      </tr>`
    )
    .join("");
}

function renderJobs(jobs) {
  const body = document.querySelector("#jobTable tbody");
  body.innerHTML = jobs
    .map((job) => {
      const progress =
        job.status === "running"
          ? `<div class="progress"><i style="width:${job.progressPct || 0}%"></i></div>`
          : '<span class="muted">—</span>';
      const position = job.position ? `#${job.position}` : '<span class="muted">—</span>';
      const canCancel = job.status === "queued" || job.status === "running";
      const cancel = canCancel
        ? `<button class="danger" data-cancel="${job.id}">取消</button>`
        : '<span class="muted">—</span>';
      return `<tr>
        <td title="${job.id}">${job.id.slice(0, 18)}…</td>
        <td>${job.tenantId}</td>
        <td>${job.priority} <span class="muted">(${job.agingScore})</span></td>
        <td>${badge(job.status)}</td>
        <td>${position}</td>
        <td>${fmt(job.waitMs)}</td>
        <td>${fmt(job.estimatedWaitMs)}</td>
        <td>${progress}</td>
        <td>${job.mock ? "是" : "否"}</td>
        <td>${cancel}</td>
      </tr>`;
    })
    .join("");
  document.getElementById("jobMeta").textContent =
    `${jobs.length} 个任务 · 排队任务显示等待位置与预计等待时间`;

  body.querySelectorAll("button[data-cancel]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      btn.disabled = true;
      try {
        const job = await api(`/api/jobs/${btn.dataset.cancel}/cancel`, { method: "POST" });
        toast(`任务 ${job.id} 已取消`);
        refresh();
      } catch (err) {
        toast(err.message, true);
        btn.disabled = false;
      }
    });
  });
}

function renderStarvations(events) {
  const body = document.querySelector("#starveTable tbody");
  body.innerHTML = events
    .map(
      (ev) => `<tr>
        <td>${ev.jobId}</td>
        <td>${ev.tenantId}</td>
        <td>${ev.priority}</td>
        <td>${new Date(ev.triggeredAt).toLocaleTimeString()}</td>
        <td>${ev.waitMs}</td>
        <td>${ev.resolved ? '<span class="badge completed">已解除</span>' : '<span class="badge queued">持续中</span>'}</td>
      </tr>`
    )
    .join("");
}

async function refresh() {
  try {
    const q = document.getElementById("searchInput").value.trim();
    const status = document.getElementById("statusFilter").value;
    const params = new URLSearchParams();
    if (q) params.set("q", q);
    if (status) params.set("status", status);
    params.set("limit", "200");

    const [capacity, jobs, starvations] = await Promise.all([
      api("/api/capacity"),
      api(`/api/jobs?${params.toString()}`),
      api("/api/starvations"),
    ]);
    renderCapacity(capacity);
    renderJobs(jobs);
    renderStarvations(starvations);
  } catch (err) {
    toast(err.message, true);
  }
}

document.getElementById("btnMockStart").addEventListener("click", async () => {
  await api("/api/mock/start", { method: "POST" });
  toast("模拟套餐消耗已启动");
  refresh();
});

document.getElementById("btnMockStop").addEventListener("click", async () => {
  await api("/api/mock/stop", { method: "POST" });
  toast("模拟套餐消耗已停止");
  refresh();
});

document.getElementById("btnBurst").addEventListener("click", async () => {
  const res = await api("/api/mock/burst", {
    method: "POST",
    body: JSON.stringify({ count: 8 }),
  });
  toast(`突发提交 ${res.submitted} 个模拟任务`);
  refresh();
});

document.getElementById("submitForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const duration = Number(document.getElementById("newDuration").value) || undefined;
  try {
    const job = await api("/api/jobs", {
      method: "POST",
      body: JSON.stringify({
        tenantId: document.getElementById("newTenant").value.trim(),
        priority: document.getElementById("newPriority").value,
        durationMs: duration,
      }),
    });
    toast(`已提交 ${job.id}，状态 ${job.status}`);
    refresh();
  } catch (err) {
    toast(err.message, true);
  }
});

let timer = null;
function scheduleAutoRefresh() {
  clearInterval(timer);
  if (document.getElementById("autoRefresh").checked) {
    timer = setInterval(refresh, 2000);
  }
}
document.getElementById("autoRefresh").addEventListener("change", scheduleAutoRefresh);
document.getElementById("searchInput").addEventListener("input", refresh);
document.getElementById("statusFilter").addEventListener("change", refresh);

refresh();
scheduleAutoRefresh();
