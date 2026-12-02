(function () {
  "use strict";

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  async function load() {
    const res = await fetch("/api/cards");
    if (!res.ok) throw new Error("加载失败：" + res.status);
    const cards = await res.json();
    const rows = document.getElementById("card-rows");
    if (!cards.length) {
      rows.innerHTML = "<tr><td colspan='6'>暂无故事卡，请到问题单页转换</td></tr>";
      return;
    }
    rows.innerHTML = cards.map(function (card) {
      const sources = card.sources.map(function (source) {
        return escapeHtml(source.issueId) + "@v" + source.version;
      }).join(", ");
      const owner = card.owner
        ? escapeHtml(card.owner) + (card.ownerConfirmed ? "（已确认）" : "（草稿）")
        : "未分配";
      return "<tr>" +
        "<td><a href='/card.html?id=" + encodeURIComponent(card.id) + "'>" + escapeHtml(card.title) + "</a></td>" +
        "<td>" + sources + "</td>" +
        "<td>" + owner + "</td>" +
        "<td>" + card.acceptance.length + " 条</td>" +
        "<td>" + escapeHtml(card.status) + "</td>" +
        "<td>" + escapeHtml(card.parentCardId || "-") + "</td>" +
        "</tr>";
    }).join("");
  }

  load().catch(function (err) {
    document.getElementById("card-rows").innerHTML =
      "<tr><td colspan='6'>" + escapeHtml(err.message) + "</td></tr>";
  });
})();
