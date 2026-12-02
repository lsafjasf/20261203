// Renders branch comparison data and merge conflicts as native DOM.

function effectRows(effects) {
  if (!effects.length) return '<p class="muted">无工具副作用</p>';
  return effects.map((effect) => `
    <div class="effect-row">
      <code>${escapeHtml(effect.effectKey)}</code>
      <pre>${escapeHtml(effect.content)}</pre>
    </div>`).join("");
}

function messageRows(messages) {
  if (!messages.length) return '<p class="muted">该分支自身没有新消息（继承消息见会话视图）</p>';
  return messages.map((message) => `
    <div class="effect-row">
      <strong>${message.role}</strong>
      <pre>${escapeHtml(message.content)}</pre>
    </div>`).join("");
}

export function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

export function renderComparison(container, comparison) {
	const baseName = comparison.base ? comparison.base.name : "无共同基点";
  container.innerHTML = `
    <p class="muted">合并基点：<strong>${escapeHtml(baseName)}</strong>
      · 模型配置${comparison.configDiff.same ? "相同" : "不同（历史配置不可改写）"}</p>
    <div class="diff-grid">
      <div class="diff-col">
        <h3>源分支：${escapeHtml(comparison.source.name)}</h3>
        ${messageRows(comparison.sourceMessages)}
        <h3>工具副作用</h3>
        ${effectRows(comparison.sourceEffects)}
      </div>
      <div class="diff-col">
        <h3>目标分支：${escapeHtml(comparison.target.name)}</h3>
        ${messageRows(comparison.targetMessages)}
        <h3>工具副作用</h3>
        ${effectRows(comparison.targetEffects)}
      </div>
    </div>`;
}

export function renderConflicts(container, conflicts, onResolve, onComplete) {
  if (!conflicts.length) {
    container.innerHTML = '<p class="muted">当前没有合并冲突。发起合并后，共享工具副作用会在这里列出。</p>';
    return;
  }
  container.innerHTML = conflicts.map((conflict) => `
    <div class="conflict-row ${conflict.resolution !== "unresolved" ? "resolved" : ""}">
      <div><code>${escapeHtml(conflict.effectKey || conflict.kind)}</code></div>
      <div class="conflict-values">
        <div><strong>源分支值</strong><pre>${escapeHtml(conflict.sourceValue)}</pre></div>
        <div><strong>目标分支值</strong><pre>${escapeHtml(conflict.targetValue)}</pre></div>
      </div>
      <p class="muted">状态：${escapeHtml(conflict.resolution)}
        ${conflict.resolvedAt ? "· 已解决" : ""}</p>
      <div class="conflict-actions">
        <button data-action="source" data-id="${conflict.id}">采用源分支</button>
        <button class="secondary" data-action="target" data-id="${conflict.id}">保留目标分支</button>
        <button class="secondary" data-action="custom" data-id="${conflict.id}">自定义…</button>
      </div>
    </div>`).join("") +
    '<div class="conflict-actions"><button id="completeMergeBtn">完成合并</button></div>';

  container.querySelectorAll("[data-action]").forEach((button) => {
    button.addEventListener("click", () => {
      let customValue = "";
      if (button.dataset.action === "custom") {
        customValue = window.prompt("输入自定义合并值") ?? "";
        if (!customValue) return;
      }
      onResolve(button.dataset.id, button.dataset.action, customValue);
    });
  });
  const completeButton = container.querySelector("#completeMergeBtn");
  if (completeButton) completeButton.addEventListener("click", onComplete);
}
