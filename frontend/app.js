// app.js · 校园实验室夜间巡检
// 流程：先取地图，再取机器人状态，绘制场景；按钮发移动指令后刷新。

const CELL = 60;
const canvas = document.getElementById("map");
const ctx = canvas.getContext("2d");

let mapData = { cols: 8, rows: 8, walls: [], targets: [] };
let robot = { x: 1, y: 1, facing: "上", status: "待机" };

// 颜色与 CSS 保持一致
const COLORS = {
  floor: "#111a2b", grid: "#1d2940",
  wall: "#33405a", target: "#22c55e",
  robot: "#3b82f6", wheel: "#dbe4f0", face: "#ffffff",
};

// 取地图和机器人状态
async function loadAll() {
  try {
    const [m, r] = await Promise.all([
      fetch("/api/map").then((x) => x.json()),
      fetch("/api/robot").then((x) => x.json()),
    ]);
    mapData = m;
    robot = r;
    document.getElementById("health").textContent = "后端：已连接";
    renderAll();
  } catch (err) {
    document.getElementById("health").textContent = "后端：未连接（请先启动后端）";
    console.error(err);
  }
}

// 画地板网格
function drawFloor() {
  ctx.fillStyle = COLORS.floor;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.strokeStyle = COLORS.grid;
  ctx.lineWidth = 1;
  for (let c = 0; c <= mapData.cols; c++) {
    ctx.beginPath(); ctx.moveTo(c * CELL, 0); ctx.lineTo(c * CELL, mapData.rows * CELL); ctx.stroke();
  }
  for (let r = 0; r <= mapData.rows; r++) {
    ctx.beginPath(); ctx.moveTo(0, r * CELL); ctx.lineTo(mapData.cols * CELL, r * CELL); ctx.stroke();
  }
}

// 画墙格
function drawWalls() {
  ctx.fillStyle = COLORS.wall;
  mapData.walls.forEach((w) => {
    ctx.fillRect(w.x * CELL + 3, w.y * CELL + 3, CELL - 6, CELL - 6);
  });
}

// 画巡检点（圆点 + 编号）
function drawTargets() {
  mapData.targets.forEach((t, i) => {
    const cx = t.x * CELL + CELL / 2, cy = t.y * CELL + CELL / 2;
    ctx.strokeStyle = COLORS.target;
    ctx.lineWidth = 2;
    ctx.beginPath(); ctx.arc(cx, cy, CELL / 3, 0, Math.PI * 2); ctx.stroke();
    ctx.fillStyle = COLORS.target;
    ctx.font = "bold 16px system-ui";
    ctx.textAlign = "center"; ctx.textBaseline = "middle";
    ctx.fillText(String(i + 1), cx, cy);
  });
}

// 画小机器人：方块身体 + 两侧轮子 + 朝向箭头
function drawRobot() {
  const cx = robot.x * CELL + CELL / 2;
  const cy = robot.y * CELL + CELL / 2;
  const size = CELL * 0.62;

  // 两侧轮子
  ctx.fillStyle = COLORS.wheel;
  ctx.fillRect(cx - size / 2 - 5, cy - size / 3, 5, size * 0.66);
  ctx.fillRect(cx + size / 2, cy - size / 3, 5, size * 0.66);

  // 身体
  ctx.fillStyle = COLORS.robot;
  roundRect(cx - size / 2, cy - size / 2, size, size, 8);
  ctx.fill();

  // 朝向箭头
  ctx.strokeStyle = COLORS.face;
  ctx.lineWidth = 3;
  ctx.beginPath();
  const len = size / 3;
  ctx.moveTo(cx, cy);
  if (robot.facing === "上") ctx.lineTo(cx, cy - len);
  else if (robot.facing === "下") ctx.lineTo(cx, cy + len);
  else if (robot.facing === "左") ctx.lineTo(cx - len, cy);
  else ctx.lineTo(cx + len, cy);
  ctx.stroke();
}

// 圆角矩形工具
function roundRect(x, y, w, h, r) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

// 更新右侧面板
function renderPanel() {
  document.getElementById("pos-x").textContent = robot.x;
  document.getElementById("pos-y").textContent = robot.y;
  document.getElementById("facing").textContent = robot.facing;

  const badge = document.getElementById("status-badge");
  badge.textContent = robot.status;
  badge.className = "badge" + (robot.status === "移动" ? " moving" : robot.status === "受阻" ? " blocked" : "");

  document.getElementById("targets").innerHTML = mapData.targets
    .map((t, i) => `<span class="target-chip">巡检点 ${i + 1}</span>`).join("");
}

function renderAll() {
  drawFloor();
  drawWalls();
  drawTargets();
  drawRobot();
  renderPanel();
}

// 发移动指令
async function sendMove(dir) {
  try {
    const res = await fetch("/api/robot/move", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ dir }),
    });
    robot = await res.json();
    renderAll();
  } catch (err) {
    document.getElementById("health").textContent = "后端：未连接（请先启动后端）";
    console.error(err);
  }
}

// 绑定按钮
document.querySelectorAll(".controls button[data-dir]").forEach((btn) => {
  btn.addEventListener("click", () => sendMove(btn.dataset.dir));
});
document.getElementById("stop").addEventListener("click", async () => {
  try {
    const res = await fetch("/api/robot/stop", { method: "POST" });
    robot = await res.json();
    renderAll();
  } catch (err) {
    document.getElementById("health").textContent = "后端：未连接（请先启动后端）";
    console.error(err);
  }
});

// 启动
loadAll();
