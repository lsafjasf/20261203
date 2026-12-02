(function () {
  "use strict";

  const cardId = new URLSearchParams(location.search).get("id");
  let card = null;

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  async function api(path, options) {
    const res = await fetch(path, Object.assign({
      headers: { "Content-Type": "application/json" }
    }, options));
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(body.error || ("请求失败：" + res.status));
    }
    return body;
  }

  function flash(message, ok) {
    const el = document.getElementById("card-msg");
    el.textContent = message;
    el.className = "msg " + (ok ? "ok" : "error");
  }

  function render() {
    document.getElementById("card-title").textContent = card.title;
    document.getElementById("card-meta").textContent =
      "ID " + card.id + " · 状态 " + card.status +
      (card.parentCardId ? " · 拆分自 " + card.parentCardId : "");

    document.getElementById("source-rows").innerHTML = card.sources.map(function (source) {
      return "<tr><td>" + escapeHtml(source.issueId) + "</td><td>" + escapeHtml(source.title) +
        "</td><td>" + escapeHtml(source.reporter) + "</td><td>v" + source.version +
        "</td><td>" + escapeHtml(source.channel) + "</td></tr>";
    }).join("");

    const form = document.getElementById("card-form");
    form.title.value = card.title;
    form.roleId.value = card.roleId || "";
    form.goal.value = card.goal || "";
    form.owner.value = card.owner || "";
    const ownerInput = document.getElementById("owner-input");
    ownerInput.disabled = card.ownerConfirmed;
    document.getElementById("owner-hint").textContent = card.ownerConfirmed
      ? "负责人已确认，新草稿无法覆盖"
      : "负责人尚未确认，保存草稿可更新";

    const scenarioByAC = {};
    card.scenarios.forEach(function (scenario) {
      scenarioByAC[scenario.acid] = scenario;
    });
    document.getElementById("ac-rows").innerHTML = card.acceptance.map(function (ac) {
      const scenario = scenarioByAC[ac.id];
      const badge = scenario && scenario.recomputed
        ? "<span class='badge warn'>已重算 v" + scenario.version + "</span>"
        : "<span class='badge'>v" + (scenario ? scenario.version : 1) + "</span>";
      return "<tr><td>" + escapeHtml(ac.id) + "</td><td>" + escapeHtml(ac.text) +
        "</td><td>" + escapeHtml(ac.priority) + "</td><td>" +
        (scenario ? "v" + scenario.version : "-") + "</td><td>" + badge + "</td></tr>";
    }).join("");

    document.getElementById("split-picker").innerHTML = card.acceptance.map(function (ac) {
      return "<label class='checkline'><input type='checkbox' class='split-ac' value='" +
        escapeHtml(ac.id) + "'> " + escapeHtml(ac.id) + " — " + escapeHtml(ac.text) + "</label>";
    }).join("");
  }

  async function refresh() {
    card = await api("/api/cards/" + encodeURIComponent(cardId));
    render();
    await Promise.all([loadQuestions(), loadConflicts()]);
  }

  document.getElementById("card-form").addEventListener("submit", async function (event) {
    event.preventDefault();
    const form = new FormData(event.target);
    try {
      card = await api("/api/cards/" + encodeURIComponent(cardId), {
        method: "PATCH",
        body: JSON.stringify({
          title: form.get("title"),
          roleId: form.get("roleId"),
          goal: form.get("goal"),
          owner: form.get("owner")
        })
      });
      render();
      flash("草稿已保存", true);
    } catch (err) {
      flash(err.message, false);
    }
  });

  document.getElementById("btn-confirm-owner").addEventListener("click", async function () {
    const owner = new FormData(document.getElementById("card-form")).get("owner");
    if (!owner) {
      flash("请先填写负责人", false);
      return;
    }
    try {
      card = await api("/api/cards/" + encodeURIComponent(cardId) + "/confirm-owner", {
        method: "POST",
        body: JSON.stringify({ owner: owner })
      });
      render();
      flash("负责人已确认并锁定", true);
    } catch (err) {
      flash(err.message, false);
    }
  });

  document.getElementById("btn-add-ac").addEventListener("click", async function () {
    const ac = {
      id: document.getElementById("new-ac-id").value.trim(),
      text: document.getElementById("new-ac-text").value.trim(),
      priority: document.getElementById("new-ac-priority").value.trim() || "P2"
    };
    if (!ac.id || !ac.text) {
      flash("AC ID 与文本必填", false);
      return;
    }
    try {
      card = await api("/api/cards/" + encodeURIComponent(cardId), {
        method: "PATCH",
        body: JSON.stringify({ acceptance: [ac], replaceAcceptance: false })
      });
      document.getElementById("new-ac-id").value = "";
      document.getElementById("new-ac-text").value = "";
      render();
      flash("验收条件已更新，仅受影响场景被重算", true);
    } catch (err) {
      flash(err.message, false);
    }
  });

  window.cardEditor = { api: api, escapeHtml: escapeHtml, flash: flash, refresh: refresh, getId: function () { return cardId; } };
})();
