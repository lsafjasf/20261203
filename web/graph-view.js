// Renders the branch DAG as native SVG. Fork edges are solid blue lines,
// merge edges are dashed orange lines. Nodes are clickable for switching.
const SVG_NS = "http://www.w3.org/2000/svg";

function el(name, attrs = {}) {
  const node = document.createElementNS(SVG_NS, name);
  for (const [key, value] of Object.entries(attrs)) {
    node.setAttribute(key, value);
  }
  return node;
}

export function renderGraph(svg, view, activeBranchId, onSelect) {
  svg.innerHTML = "";
  const byId = new Map(view.nodes.map((node) => [node.id, node]));
  const depth = new Map();
  const children = new Map();
  view.nodes.forEach((node) => {
    depth.set(node.id, 0);
    children.set(node.id, []);
  });
  view.edges.forEach((edge) => {
    if (children.has(edge.from)) children.get(edge.from).push(edge.to);
  });
  const walk = (id, level) => {
    if (level <= depth.get(id)) return;
    depth.set(id, level);
    (children.get(id) || []).forEach((child) => walk(child, level + 1));
  };
  view.nodes.filter((node) => !node.parentId).forEach((root) => walk(root.id, 0));

  const levels = new Map();
  view.nodes.forEach((node) => {
    const level = depth.get(node.id) || 0;
    if (!levels.has(level)) levels.set(level, []);
    levels.get(level).push(node);
  });
  const positions = new Map();
  const colWidth = 220;
  const rowHeight = 110;
  levels.forEach((nodes, level) => {
    nodes.forEach((node, index) => {
      positions.set(node.id, {
        x: 40 + level * colWidth,
        y: 30 + index * rowHeight,
      });
    });
  });

  view.edges.forEach((edge) => {
    const from = positions.get(edge.from);
    const to = positions.get(edge.to);
    if (!from || !to) return;
    const path = el("path", {
      d: `M ${from.x + 150} ${from.y + 30} C ${from.x + 190} ${from.y + 30}, ${to.x - 30} ${to.y + 30}, ${to.x} ${to.y + 30}`,
      class: edge.kind === "merge" ? "edge-merge" : "edge-fork",
    });
    svg.appendChild(path);
  });

  view.nodes.forEach((node) => {
    const pos = positions.get(node.id);
    const group = el("g", {
      class: "branch-node",
      transform: `translate(${pos.x},${pos.y})`,
    });
    const isActive = node.id === activeBranchId;
    group.appendChild(el("rect", {
      width: 160,
      height: 64,
      rx: 10,
      fill: "#171e2e",
      stroke: isActive ? "#7ad06d" : node.color || "#4f8cff",
    }));
    const title = el("text", { x: 12, y: 26, fill: "#e8edf7", "font-size": 13 });
    title.textContent = node.name;
    group.appendChild(title);
    const meta = el("text", { x: 12, y: 46, fill: "#93a0b8", "font-size": 11 });
    meta.textContent = `config v${node.modelConfig.version} · ${node.modelConfig.model}`;
    group.appendChild(meta);
    group.addEventListener("click", () => onSelect(node));
    svg.appendChild(group);
  });

  const width = Math.max(760, 40 + (levels.size || 1) * colWidth);
  svg.setAttribute("viewBox", `0 0 ${width} 320`);
}
