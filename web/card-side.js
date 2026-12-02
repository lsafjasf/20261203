(function () {
  "use strict";

  const editor = window.cardEditor;
  const cardId = editor.getId();

  async function loadQuestions() {
    const items = await editor.api("/api/cards/" + encodeURIComponent(cardId) + "/questions");
    document.getElementById("question-list").innerHTML = items.length
      ? items.map(function (item) {
          return "<li class='" + (item.resolved ? "done" : "") + "'>" +
            editor.escapeHtml(item.text) +
            (item.resolved ? " <span class='badge'>已确认</span>" :
              " <button type='button' data-question='" + editor.escapeHtml(item.id) + "'>标记已确认</button>") +
            "</li>";
        }).join("")
      : "<li>暂无待确认项</li>";
  }

  async function loadConflicts() {
    const items = await editor.api("/api/cards/" + encodeURIComponent(cardId) + "/conflicts");
    document.getElementById("conflict-list").innerHTML = items.length
      ? items.map(function (item) {
          return "<li class='" + (item.resolved ? "done" : "") + "'>" +
            "[" + editor.escapeHtml(item.field) + "] " + editor.escapeHtml(item.detail) +
            "（涉及 " + item.issueIds.map(editor.escapeHtml).join(", ") + "）" +
            (item.resolved ? " <span class='badge'>已解决</span>" :
              " <button type='button' data-conflict='" + editor.escapeHtml(item.id) + "'>标记已解决</button>") +
            "</li>";
        }).join("")
      : "<li>暂无冲突记录</li>";
  }

  document.getElementById("question-list").addEventListener("click", async function (event) {
    const id = event.target.dataset.question;
    if (!id) return;
    await editor.api("/api/questions/" + encodeURIComponent(id) + "/resolve", { method: "POST" });
    await loadQuestions();
    editor.flash("待确认项已标记为确认", true);
  });

  document.getElementById("conflict-list").addEventListener("click", async function (event) {
    const id = event.target.dataset.conflict;
    if (!id) return;
    await editor.api("/api/conflicts/" + encodeURIComponent(id) + "/resolve", { method: "POST" });
    await loadConflicts();
    editor.flash("冲突已标记为解决", true);
  });

  document.getElementById("btn-add-question").addEventListener("click", async function () {
    const input = document.getElementById("new-question");
    const text = input.value.trim();
    if (!text) return;
    await editor.api("/api/cards/" + encodeURIComponent(cardId) + "/questions", {
      method: "POST",
      body: JSON.stringify({ text: text })
    });
    input.value = "";
    await loadQuestions();
  });

  document.getElementById("btn-split").addEventListener("click", async function () {
    const picked = Array.from(document.querySelectorAll(".split-ac:checked"))
      .map(function (input) { return input.value; });
    if (!picked.length) {
      editor.flash("请勾选要拆到新卡的验收条件", false);
      return;
    }
    try {
      const cards = await editor.api("/api/cards/" + encodeURIComponent(cardId) + "/split", {
        method: "POST",
        body: JSON.stringify({ groups: [[], picked] })
      });
      editor.flash("拆分完成，新卡数量：" + cards.length, true);
      setTimeout(function () {
        window.location.href = "/card.html?id=" + encodeURIComponent(cards[cards.length - 1].id);
      }, 600);
    } catch (err) {
      editor.flash(err.message, false);
    }
  });

  loadQuestions().catch(function (err) { editor.flash(err.message, false); });
  loadConflicts().catch(function (err) { editor.flash(err.message, false); });
})();
