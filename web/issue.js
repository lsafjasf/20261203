(function () {
  "use strict";

  const id = new URLSearchParams(location.search).get("id");

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  fetch("/api/issues/" + encodeURIComponent(id))
    .then(function (res) {
      if (!res.ok) throw new Error("加载失败：" + res.status);
      return res.json();
    })
    .then(function (issue) {
      document.getElementById("title").textContent = issue.title;
      document.getElementById("meta").textContent =
        "稳定标识 " + issue.id + " · 报告人 " + issue.reporter +
        " · 当前 v" + issue.latestVersion;
      document.getElementById("history").innerHTML = issue.history
        .slice().reverse().map(function (version) {
          const acs = version.acceptance.map(function (ac) {
            return "<li>" + escapeHtml(ac.id) + "｜" + escapeHtml(ac.text) +
              "（" + escapeHtml(ac.priority) + "）</li>";
          }).join("");
          return "<div class='version-card'>" +
            "<h4>v" + version.version + " · 来源 " + escapeHtml(version.source.channel) +
            " · " + escapeHtml(version.receivedAt) + "</h4>" +
            "<p>" + escapeHtml(version.description) + "</p>" +
            "<ul>" + acs + "</ul></div>";
        }).join("");
    })
    .catch(function (err) {
      document.getElementById("history").textContent = err.message;
    });
})();
