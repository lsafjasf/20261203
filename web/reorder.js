let draggedCard = null;

function bindDrag(card) {
  card.addEventListener("dragstart", (event) => {
    draggedCard = card;
    card.classList.add("dragging");
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", card.dataset.id);
  });

  card.addEventListener("dragend", () => {
    card.classList.remove("dragging");
    document
      .querySelectorAll(".section-card.drag-over")
      .forEach((el) => el.classList.remove("drag-over"));
    draggedCard = null;
  });

  card.addEventListener("dragover", (event) => {
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    if (draggedCard && draggedCard !== card) {
      card.classList.add("drag-over");
    }
  });

  card.addEventListener("dragleave", () => {
    card.classList.remove("drag-over");
  });

  card.addEventListener("drop", async (event) => {
    event.preventDefault();
    card.classList.remove("drag-over");
    if (!draggedCard || draggedCard === card) {
      return;
    }
    const orderedIDs = Array.from(
      document.querySelectorAll("#section-list .section-card")
    ).map((el) => el.dataset.id);

    const from = orderedIDs.indexOf(draggedCard.dataset.id);
    const to = orderedIDs.indexOf(card.dataset.id);
    if (from < 0 || to < 0) {
      return;
    }
    orderedIDs.splice(to, 0, orderedIDs.splice(from, 1)[0]);

    try {
      state.briefing = await api("/api/briefing/order", {
        method: "PUT",
        body: JSON.stringify({ orderedIds: orderedIDs }),
      });
      renderBriefing();
      toast("段落顺序已保存");
    } catch (err) {
      toast(err.message);
    }
  });
}

document.getElementById("btn-generate").addEventListener("click", async () => {
  const payload = {
    metricIds: selectedIDs("metric"),
    conclusionIds: selectedIDs("conclusion"),
  };
  if (!payload.metricIds.length && !payload.conclusionIds.length) {
    toast("请至少勾选一个指标卡或分析结论");
    return;
  }
  try {
    state.briefing = await api("/api/briefing/generate", {
      method: "POST",
      body: JSON.stringify(payload),
    });
    document.getElementById("refresh-report").classList.add("hidden");
    renderBriefing();
    toast("简报已生成并写入 JSON 文件");
  } catch (err) {
    toast(err.message);
  }
});

(async function init() {
  try {
    await loadCatalog();
    await loadBriefing();
  } catch (err) {
    toast("初始化失败：" + err.message);
  }
})();
