// Native JavaScript for the issue list page. No frameworks, no build step.
(function () {
  "use strict";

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

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  function selectedIssueIds() {
    return Array.from(document.querySelectorAll("input[name='issue-select']:checked"))
      .map(function (input) { return input.value; });
  }

  async function loadIssues() {
    const issues = await api("/api/issues");
    const rows = document.getElementById("issue-rows");
    if (!issues.length) {
      rows.innerHTML = "<tr><td colspan='7'>暂无问题单</td></tr>";
      return;
    }
    rows.innerHTML = issues.map(function (issue) {
      const source = issue.current ? issue.current.source : {};
      const acCount = issue.current ? issue.current.acceptance.length : 0;
      return "<tr>" +
        "<td><input type='checkbox' name='issue-select' value='" + escapeHtml(issue.id) + "'></td>" +
        "<td>" + escapeHtml(issue.id) + "</td>" +
        "<td><a href='/issue.html?id=" + encodeURIComponent(issue.id) + "'>" + escapeHtml(issue.title) + "</a></td>" +
        "<td>" + escapeHtml(issue.reporter) + "</td>" +
        "<td>v" + issue.latestVersion + "（共 " + issue.history.length + " 版）</td>" +
        "<td>" + escapeHtml(source.channel) + "</td>" +
        "<td>" + acCount + " 条</td>" +
        "</tr>";
    }).join("");
  }

  function parseAcceptance(text) {
    return text.split("\n").map(function (line) {
      const parts = line.split("|").map(function (part) { return part.trim(); });
      if (parts.length < 2 || !parts[0]) return null;
      return { id: parts[0], text: parts[1], priority: parts[2] || "P2" };
    }).filter(Boolean);
  }

  document.getElementById("ingest-form").addEventListener("submit", async function (event) {
    event.preventDefault();
    const form = new FormData(event.target);
    const msg = document.getElementById("ingest-msg");
    try {
      const payload = {
        stableId: form.get("stableId"),
        channel: form.get("channel"),
        title: form.get("title"),
        description: form.get("description"),
        reporter: form.get("reporter"),
        acceptance: parseAcceptance(form.get("acceptance") || "")
      };
      const result = await api("/api/issues", { method: "POST", body: JSON.stringify(payload) });
      msg.textContent = result.created ? "已创建问题单并写入第 1 版" : "内容已按稳定标识合并，未产生新版本";
      msg.className = "msg ok";
      await loadIssues();
    } catch (err) {
      msg.textContent = err.message;
      msg.className = "msg error";
    }
  });

  document.getElementById("btn-candidates").addEventListener("click", async function () {
    const ids = selectedIssueIds();
    const box = document.getElementById("candidate-box");
    const content = document.getElementById("candidate-content");
    if (!ids.length) {
      content.textContent = "请先勾选至少一个问题单";
      box.classList.remove("hidden");
      return;
    }
    const result = await api("/api/candidates", { method: "POST", body: JSON.stringify({ issueIds: ids }) });
    content.innerHTML =
      "<h4>角色候选</h4><ul>" + result.roles.map(function (role) {
        return "<li><label><input type='radio' name='role-pick' value='" + escapeHtml(role.id) + "'> " +
          escapeHtml(role.name) + " — " + escapeHtml(role.description) + "</label></li>";
      }).join("") + "</ul>" +
      "<h4>目标候选</h4><ul>" + result.goals.map(function (goal) {
        return "<li><label><input type='radio' name='goal-pick' value='" + escapeHtml(goal.text) + "'> " +
          escapeHtml(goal.text) + "</label></li>";
      }).join("") + "</ul>";
    box.classList.remove("hidden");
  });

  document.getElementById("btn-convert").addEventListener("click", async function () {
    const ids = selectedIssueIds();
    if (!ids.length) {
      alert("请先勾选至少一个问题单");
      return;
    }
    const role = document.querySelector("input[name='role-pick']:checked");
    const goal = document.querySelector("input[name='goal-pick']:checked");
    const owner = window.prompt("负责人（可留空，稍后在编辑页确认）", "");
    const card = await api("/api/cards/convert", {
      method: "POST",
      body: JSON.stringify({
        issueIds: ids,
        roleId: role ? role.value : "",
        goal: goal ? goal.value : "",
        owner: owner || ""
      })
    });
    window.location.href = "/card.html?id=" + encodeURIComponent(card.id);
  });

  loadIssues().catch(function (err) {
    document.getElementById("issue-rows").innerHTML =
      "<tr><td colspan='7'>加载失败：" + escapeHtml(err.message) + "</td></tr>";
  });
})();
