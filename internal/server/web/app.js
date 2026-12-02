(() => {
  "use strict";

  const id = location.pathname.split("/").filter(Boolean).pop();
  const els = {
    loading: document.getElementById("loading"),
    detail: document.getElementById("detail"),
    status: document.getElementById("status"),
    tool: document.getElementById("tool"),
    version: document.getElementById("version"),
    hash: document.getElementById("hash"),
    expiry: document.getElementById("expiry"),
    countdown: document.getElementById("countdown"),
    params: document.getElementById("params"),
    impact: document.getElementById("impact"),
    scope: document.getElementById("scope"),
    message: document.getElementById("message"),
    result: document.getElementById("result"),
    approve: document.getElementById("btn-approve"),
    reject: document.getElementById("btn-reject"),
    execute: document.getElementById("btn-execute"),
  };

  let current = null;
  let timer = null;

  function setMessage(text, kind) {
    els.message.textContent = text || "";
    els.message.className = kind || "";
  }

  function list(items) {
    return (items && items.length ? items : ["（空）"])
      .map((item) => `<li><code>${escapeHTML(String(item))}</code></li>`)
      .join("");
  }

  function escapeHTML(value) {
    return value
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  async function api(path, options) {
    const response = await fetch(path, {
      headers: { "Content-Type": "application/json" },
      ...options,
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(payload.error || `HTTP ${response.status}`);
    }
    return payload;
  }

  function render(data) {
    current = data;
    els.loading.hidden = true;
    els.detail.hidden = false;

    els.status.textContent = data.status;
    els.status.className = `badge ${data.status}`;
    els.tool.textContent = data.plan.tool;
    els.version.textContent = data.plan.version;
    els.hash.textContent = data.plan.hash;
    els.expiry.textContent = new Date(data.plan.expiresAt).toLocaleString();
    els.params.textContent = JSON.stringify(data.plan.params, null, 2);

    els.impact.innerHTML = list([
      data.impact.summary,
      ...data.impact.resources.map((resource) => `resource: ${resource}`),
    ]);
    els.scope.innerHTML = list([
      ...data.plan.scope.actions,
      ...data.plan.scope.resources.map((resource) => `resource: ${resource}`),
    ]);

    if (data.result) {
      els.result.textContent = JSON.stringify(data.result, null, 2);
    }

    const pending = data.status === "pending";
    els.approve.hidden = !pending;
    els.reject.hidden = !pending;
    els.execute.hidden = data.status !== "approved";

    if (["rejected", "expired"].includes(data.status)) {
      setMessage("该确认已终止，需要重新发起审批。", "error");
      els.countdown.textContent = "已失效";
    } else if (data.status === "executed") {
      setMessage("工具已执行，副作用仅发生一次。", "ok");
      els.countdown.textContent = "已执行";
    } else {
      startCountdown();
    }
  }

  function startCountdown() {
    if (timer) clearInterval(timer);
    const tick = () => {
      const remaining = new Date(current.plan.expiresAt).getTime() - Date.now();
      if (remaining <= 0) {
        els.countdown.textContent = "已过期";
        clearInterval(timer);
        return;
      }
      const seconds = Math.floor(remaining / 1000);
      els.countdown.textContent = `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`;
    };
    tick();
    timer = setInterval(tick, 1000);
  }

  async function refresh() {
    try {
      render(await api(`/api/confirmations/${id}`));
    } catch (err) {
      els.loading.textContent = `加载失败：${err.message}`;
    }
  }

  async function decide(path, okMessage) {
    setMessage("");
    try {
      const updated = await api(path, {
        method: "POST",
        body: JSON.stringify({ planHash: current.plan.hash }),
      });
      render(updated);
      setMessage(okMessage, "ok");
    } catch (err) {
      setMessage(err.message, "error");
    }
  }

  els.approve.addEventListener("click", () =>
    decide(`/api/confirmations/${id}/approve`, "已确认，计划版本与过期时间已绑定。")
  );
  els.reject.addEventListener("click", () =>
    decide(`/api/confirmations/${id}/reject`, "已拒绝该工具动作。")
  );
  els.execute.addEventListener("click", async () => {
    setMessage("");
    try {
      render(await api(`/api/confirmations/${id}/execute`, { method: "POST" }));
      setMessage("执行完成，结果已归档。", "ok");
    } catch (err) {
      setMessage(err.message, "error");
    }
  });

  refresh();
})();
