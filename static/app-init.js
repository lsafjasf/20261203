/* 标签页绑定与启动入口。 */
"use strict";

$$(".tab").forEach((tab) => {
  tab.addEventListener("click", () => switchTab(tab.dataset.tab));
});

document.addEventListener("click", (e) => {
  const btn = e.target.closest("[data-action='switch-tab']");
  if (btn) switchTab(btn.dataset.tab);
});

document.addEventListener("keydown", (e) => {
  if ((e.key === "Enter" || e.key === " ") && e.target.matches("[data-action='open-draft']")) {
    e.preventDefault();
    openDraft(e.target.dataset.id);
  }
});

async function boot() {
  try {
    const health = await api("/api/health");
    const badge = $("#healthBadge");
    badge.textContent = `后端在线 · ${health.go}`;
    badge.className = "badge badge-green";
  } catch {
    const badge = $("#healthBadge");
    badge.textContent = "后端离线，请先运行 go run .";
    badge.className = "badge badge-red";
  }
  try {
    state.boot = await api("/api/bootstrap");
    renderTopics();
    await refreshAll();
  } catch (err) {
    toast(`加载初始数据失败：${err.message}`, true);
  }
}

boot();
