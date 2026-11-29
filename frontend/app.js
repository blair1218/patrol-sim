const canvas = document.getElementById("map");
const ctx = canvas.getContext("2d");
const campusImage = new Image();
campusImage.src = "/assets/campus-map-3d.png";
campusImage.onload = () => renderAll();

let mapData = { cols: 32, rows: 20, walls: [], targets: [], gate: { x: 19, y: 17 } };
let robot = { x: 19, y: 19, facing: "左", status: "待机" };
let delivery = { phase: "等待人工接驳", message: "", orders: [], steps: 0, completed: 0, total: 3, route: [] };
let timer = null;

const COLORS = { route: "#00e5ff", target: "#20d994", gate: "#ff9f43", robot: "#4aa8ff" };

async function request(path, options = {}) {
  const res = await fetch(path, options);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

function applyState(data) {
  robot = data.robot;
  delivery = data.delivery;
  renderAll();
}

async function loadAll() {
  try {
    const [map, state] = await Promise.all([request("/api/map"), request("/api/delivery/state")]);
    mapData = map;
    applyState(state);
    document.getElementById("health").textContent = "后端：已连接";
  } catch (err) {
    document.getElementById("health").textContent = "后端：未连接（请先启动后端）";
    console.error(err);
  }
}

function pixel(position) {
  return {
    x: (position.x + 0.5) * canvas.width / mapData.cols,
    y: (position.y + 0.5) * canvas.height / mapData.rows,
  };
}

function drawCampus() {
  if (campusImage.complete && campusImage.naturalWidth) {
    ctx.drawImage(campusImage, 0, 0, canvas.width, canvas.height);
  } else {
    ctx.fillStyle = "#b8e8df";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
  }
  // 轻微暗角帮助发光路线和立体标记从彩色底图上凸显。
  const shade = ctx.createLinearGradient(0, 0, 0, canvas.height);
  shade.addColorStop(0, "rgba(3,25,35,.02)");
  shade.addColorStop(1, "rgba(3,25,35,.13)");
  ctx.fillStyle = shade;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
}

function drawRoute() {
  if (!delivery.route || delivery.route.length < 2) return;
  ctx.save();
  ctx.lineJoin = "round";
  ctx.lineCap = "round";
  ctx.beginPath();
  delivery.route.forEach((position, index) => {
    const p = pixel(position);
    if (index === 0) ctx.moveTo(p.x, p.y); else ctx.lineTo(p.x, p.y);
  });
  ctx.strokeStyle = "rgba(0,40,60,.65)";
  ctx.lineWidth = 10;
  ctx.stroke();
  ctx.shadowColor = COLORS.route;
  ctx.shadowBlur = 14;
  ctx.strokeStyle = COLORS.route;
  ctx.lineWidth = 4;
  ctx.stroke();
  ctx.restore();
}

function roundedRect(x, y, width, height, radius) {
  ctx.beginPath();
  ctx.moveTo(x + radius, y);
  ctx.arcTo(x + width, y, x + width, y + height, radius);
  ctx.arcTo(x + width, y + height, x, y + height, radius);
  ctx.arcTo(x, y + height, x, y, radius);
  ctx.arcTo(x, y, x + width, y, radius);
  ctx.closePath();
}

function drawPin(position, color, label, subtitle) {
  const p = pixel(position);
  ctx.save();
  // 地面阴影与图钉支柱形成立体层次。
  ctx.fillStyle = "rgba(0,20,30,.28)";
  ctx.beginPath(); ctx.ellipse(p.x, p.y + 5, 14, 5, 0, 0, Math.PI * 2); ctx.fill();
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.moveTo(p.x - 9, p.y - 22);
  ctx.lineTo(p.x + 9, p.y - 22);
  ctx.lineTo(p.x, p.y + 3);
  ctx.closePath(); ctx.fill();

  const gradient = ctx.createRadialGradient(p.x - 4, p.y - 29, 2, p.x, p.y - 25, 14);
  gradient.addColorStop(0, "#ffffff");
  gradient.addColorStop(.25, color);
  gradient.addColorStop(1, "#153b48");
  ctx.fillStyle = gradient;
  ctx.beginPath(); ctx.arc(p.x, p.y - 25, 12, 0, Math.PI * 2); ctx.fill();
  ctx.strokeStyle = "rgba(255,255,255,.75)";
  ctx.lineWidth = 1.5;
  ctx.stroke();

  ctx.font = "bold 12px system-ui";
  const width = Math.max(ctx.measureText(label).width + 20, 82);
  roundedRect(p.x - width / 2, p.y - 61, width, subtitle ? 34 : 24, 8);
  ctx.fillStyle = "rgba(5,28,38,.88)";
  ctx.shadowColor = "rgba(0,0,0,.25)";
  ctx.shadowBlur = 8;
  ctx.fill();
  ctx.shadowBlur = 0;
  ctx.textAlign = "center";
  ctx.fillStyle = "#fff";
  ctx.fillText(label, p.x, p.y - 46);
  if (subtitle) {
    ctx.font = "10px system-ui";
    ctx.fillStyle = color;
    ctx.fillText(subtitle, p.x, p.y - 33);
  }
  ctx.restore();
}

function orderForDorm(name) {
  return delivery.orders.find((order) => order.dorm === name);
}

function drawTargets() {
  mapData.targets.forEach((target) => {
    const order = orderForDorm(target.name);
    const done = order && order.status === "已送达";
    const active = order && order.status === "配送中";
    const color = done ? COLORS.target : active ? COLORS.gate : "#8b5cf6";
    drawPin(target, color, target.name, done ? "已送达 ✓" : active ? "配送中" : "等待配送");
  });
  drawPin(mapData.gate, COLORS.gate, "校园门口", "人工接驳点");
}

function drawPackage(x, y) {
  ctx.save();
  // 包裹的三个可见面。
  ctx.fillStyle = "#ffd166";
  ctx.beginPath(); ctx.moveTo(x - 8, y - 8); ctx.lineTo(x, y - 12); ctx.lineTo(x + 9, y - 8); ctx.lineTo(x + 1, y - 4); ctx.closePath(); ctx.fill();
  ctx.fillStyle = "#e89b32";
  ctx.beginPath(); ctx.moveTo(x - 8, y - 8); ctx.lineTo(x + 1, y - 4); ctx.lineTo(x + 1, y + 6); ctx.lineTo(x - 8, y + 2); ctx.closePath(); ctx.fill();
  ctx.fillStyle = "#c67a24";
  ctx.beginPath(); ctx.moveTo(x + 1, y - 4); ctx.lineTo(x + 9, y - 8); ctx.lineTo(x + 9, y + 2); ctx.lineTo(x + 1, y + 6); ctx.closePath(); ctx.fill();
  ctx.restore();
}

function drawRobot() {
  const p = pixel(robot);
  const x = p.x, y = p.y - 7;
  ctx.save();
  ctx.fillStyle = "rgba(0,20,35,.35)";
  ctx.beginPath(); ctx.ellipse(x, p.y + 8, 20, 7, 0, 0, Math.PI * 2); ctx.fill();

  // 轮子
  ctx.fillStyle = "#183042";
  roundedRect(x - 18, y - 1, 7, 17, 3); ctx.fill();
  roundedRect(x + 11, y - 1, 7, 17, 3); ctx.fill();

  // 车身正面、顶面与右侧，构成轻量 2.5D 外观。
  ctx.fillStyle = "#2476c9";
  roundedRect(x - 14, y - 8, 28, 22, 5); ctx.fill();
  ctx.fillStyle = "#79c7ff";
  ctx.beginPath(); ctx.moveTo(x - 12, y - 8); ctx.lineTo(x - 5, y - 16); ctx.lineTo(x + 18, y - 16); ctx.lineTo(x + 13, y - 8); ctx.closePath(); ctx.fill();
  ctx.fillStyle = "#155b9e";
  ctx.beginPath(); ctx.moveTo(x + 13, y - 8); ctx.lineTo(x + 18, y - 16); ctx.lineTo(x + 18, y + 5); ctx.lineTo(x + 13, y + 12); ctx.closePath(); ctx.fill();

  // 方向灯
  ctx.fillStyle = "#dff6ff";
  if (robot.facing === "左") ctx.fillRect(x - 14, y - 2, 4, 6);
  else if (robot.facing === "右") ctx.fillRect(x + 10, y - 2, 4, 6);
  else ctx.fillRect(x - 3, y + 8, 6, 4);

  if (delivery.orders.some((order) => order.status === "配送中")) drawPackage(x + 2, y - 18);
  ctx.restore();
}

function statusClass(status) {
  if (["配送中", "已送达"].includes(status)) return "done";
  if (["待配送", "待接驳"].includes(status)) return "waiting";
  return "active";
}

function renderPanel() {
  document.getElementById("pos-x").textContent = robot.x;
  document.getElementById("pos-y").textContent = robot.y;
  document.getElementById("facing").textContent = robot.facing;
  document.getElementById("steps").textContent = delivery.steps;
  document.getElementById("minutes").textContent = (delivery.steps * 0.2).toFixed(1);
  document.getElementById("completed").textContent = `${delivery.completed}/${delivery.total}`;
  document.getElementById("message").textContent = delivery.message;

  const badge = document.getElementById("status-badge");
  badge.textContent = robot.status;
  const moving = robot.status.includes("配送") || robot.status.includes("取件");
  badge.className = "badge" + (moving ? " moving" : robot.status === "受阻" ? " blocked" : "");

  document.getElementById("orders").innerHTML = delivery.orders.map((order) => `
    <div class="order ${statusClass(order.status)}">
      <div><strong>${order.id}</strong><span>${order.dorm}</span></div>
      <em>${order.status}</em>
    </div>`).join("");

  document.getElementById("arrive").disabled = delivery.phase !== "等待人工接驳";
  document.getElementById("start").disabled = !["待取件", "已暂停"].includes(delivery.phase);
  document.getElementById("start").textContent = delivery.phase === "已暂停" ? "继续校内配送" : "② 开始校内配送";
  document.querySelectorAll(".controls button[data-dir]").forEach((button) => {
    button.disabled = delivery.phase === "配送中";
  });
}

function renderAll() {
  drawCampus();
  drawRoute();
  drawTargets();
  drawRobot();
  renderPanel();
}

async function sendMove(dir) {
  try {
    robot = await request("/api/robot/move", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ dir }),
    });
    renderAll();
  } catch (err) {
    document.getElementById("message").textContent = err.message;
  }
}

async function deliveryTick() {
  timer = null;
  try {
    applyState(await request("/api/delivery/step", { method: "POST" }));
    if (delivery.phase === "配送中") timer = setTimeout(deliveryTick, 180);
  } catch (err) {
    document.getElementById("message").textContent = err.message;
  }
}

function startAnimation() {
  if (timer === null && delivery.phase === "配送中") deliveryTick();
}

document.getElementById("arrive").addEventListener("click", async () => {
  applyState(await request("/api/delivery/arrive", { method: "POST" }));
});
document.getElementById("start").addEventListener("click", async () => {
  applyState(await request("/api/delivery/start", { method: "POST" }));
  startAnimation();
});
document.getElementById("reset").addEventListener("click", async () => {
  if (timer !== null) { clearTimeout(timer); timer = null; }
  applyState(await request("/api/delivery/reset", { method: "POST" }));
});
document.getElementById("stop").addEventListener("click", async () => {
  if (timer !== null) { clearTimeout(timer); timer = null; }
  applyState(await request("/api/robot/stop", { method: "POST" }));
});
document.querySelectorAll(".controls button[data-dir]").forEach((button) => {
  button.addEventListener("click", () => sendMove(button.dataset.dir));
});

setInterval(async () => {
  if (timer === null && delivery.phase !== "配送中") {
    try { applyState(await request("/api/delivery/state")); } catch (_) { /* 保留当前画面 */ }
  }
}, 2500);

loadAll();
