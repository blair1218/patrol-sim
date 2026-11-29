const canvas = document.getElementById("map");
const ctx = canvas.getContext("2d");
const campusImage = new Image();
campusImage.src = "/assets/campus-map-3d.png";
campusImage.onload = () => renderAll();

let mapData = { cols: 32, rows: 20, walls: [], targets: [], gate: { x: 22, y: 18 } };
let robot = { x: 22, y: 19, facing: "左", status: "待机" };
let patrol = { phase: "待命中", message: "", points: [], records: [], orders: [], steps: 0, completed: 0, total: 3, route: [] };
let timer = null;

const COLORS = { route: "#00e5ff", target: "#20d994", gate: "#ff9f43", robot: "#4aa8ff" };
const RECORDED_COLORS = { "正常": "#43d6a0", "疑似异常": "#f6b756", "告警": "#fb7185" };
const ORDER_COLORS = { "处置中": "#fb7185", "待复检": "#58a6ff", "已销项": "#43d6a0" };

async function request(path, options = {}) {
  const res = await fetch(path, options);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

function applyState(data) {
  robot = data.robot;
  patrol = data.patrol;
  renderAll();
}

async function loadShifts() {
  try {
    const data = await request("/api/patrol/shifts");
    const el = document.getElementById("shifts");
    if (!data.shifts || data.shifts.length === 0) {
      el.innerHTML = '<p class="muted">暂无历史班次。</p>';
      return;
    }
    el.innerHTML = data.shifts.map((shift, index) => `
      <div class="shift-row">
        <strong>第 ${index + 1} 次班次</strong>
        <span>${shift.finishedAt} · ${shift.steps} 格 · 已记录 ${shift.completed}/${shift.total}${shift.openOrders > 0 ? ` · 未销项 ${shift.openOrders}` : " · 全部销项"}</span>
      </div>`).join("");
  } catch (_) { /* 历史班次加载失败不阻塞页面 */ }
}

async function loadAll() {
  try {
    const [map, state] = await Promise.all([request("/api/map"), request("/api/patrol/state")]);
    mapData = map;
    applyState(state);
    document.getElementById("health").textContent = "后端：已连接";
  } catch (err) {
    document.getElementById("health").textContent = "后端：未连接（请先启动后端）";
    console.error(err);
  }
  loadShifts();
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
  if (!patrol.route || patrol.route.length < 2) return;
  ctx.save();
  ctx.lineJoin = "round";
  ctx.lineCap = "round";
  ctx.beginPath();
  patrol.route.forEach((position, index) => {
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

function pointForTarget(name) {
  return patrol.points.find((point) => point.name === name);
}

function activeOrderFor(point) {
  return (patrol.orders || []).find((order) => order.pointId === point.id && order.status !== "已销项");
}

function drawTargets() {
  mapData.targets.forEach((target) => {
    const point = pointForTarget(target.name);
    const order = point ? activeOrderFor(point) : null;
    const done = point && point.status === "已记录";
    const pending = point && point.status === "待记录";
    const active = point && point.status === "巡查中";
    let color = done && RECORDED_COLORS[point.recorded] ? RECORDED_COLORS[point.recorded]
      : done ? COLORS.target
      : pending || active ? COLORS.gate
      : "#8b5cf6";
    let subtitle = done ? `${point.recorded} ✓`
      : pending ? "待记录"
      : active ? "巡查中"
      : "待巡查";
    if (order) {
      color = ORDER_COLORS[order.status];
      subtitle = `工单${order.status}`;
    }
    drawPin(target, color, target.name, subtitle);
  });
  drawPin(mapData.gate, COLORS.gate, "校园主门", "巡检入口");
}

// 巡检记录标记：到点记录时机器人顶部显示的轻量 2.5D 卡片。
function drawRecordTag(x, y) {
  ctx.save();
  ctx.fillStyle = "#7ef0d0";
  ctx.beginPath(); ctx.moveTo(x - 8, y - 8); ctx.lineTo(x, y - 12); ctx.lineTo(x + 9, y - 8); ctx.lineTo(x + 1, y - 4); ctx.closePath(); ctx.fill();
  ctx.fillStyle = "#35b892";
  ctx.beginPath(); ctx.moveTo(x - 8, y - 8); ctx.lineTo(x + 1, y - 4); ctx.lineTo(x + 1, y + 6); ctx.lineTo(x - 8, y + 2); ctx.closePath(); ctx.fill();
  ctx.fillStyle = "#22906f";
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

  if (patrol.phase === "待记录") drawRecordTag(x + 2, y - 18);
  ctx.restore();
}

function statusClass(status) {
  if (status === "已记录") return "done";
  if (status === "待巡查") return "waiting";
  return "active";
}

function recordedClass(recorded) {
  if (recorded === "正常") return "st-normal";
  if (recorded === "疑似异常") return "st-warn";
  if (recorded === "告警") return "st-alert";
  return "";
}

function orderClass(status) {
  if (status === "已销项") return "done";
  if (status === "待复检") return "recheck";
  return "active";
}

function renderPanel() {
  document.getElementById("pos-x").textContent = robot.x;
  document.getElementById("pos-y").textContent = robot.y;
  document.getElementById("facing").textContent = robot.facing;
  document.getElementById("steps").textContent = patrol.steps;
  document.getElementById("minutes").textContent = (patrol.steps * 0.2).toFixed(1);
  document.getElementById("completed").textContent = `${patrol.completed}/${patrol.total}`;
  document.getElementById("message").textContent = patrol.message;

  const badge = document.getElementById("status-badge");
  badge.textContent = robot.status;
  const moving = robot.status.includes("巡检") || robot.status.includes("主门") || robot.status.includes("复检");
  badge.className = "badge" + (moving ? " moving" : robot.status === "受阻" ? " blocked" : "");

  document.getElementById("points").innerHTML = patrol.points.map((point) => {
    const order = activeOrderFor(point);
    const statusText = point.status === "已记录" ? `${point.recorded} · 已记录` : point.status;
    const orderChip = order ? `<em class="wo-chip ${orderClass(order.status)}">工单${order.status}</em>` : "";
    return `
    <div class="order ${statusClass(point.status)}">
      <div><strong>${point.id}</strong><span>${point.name}</span></div>
      <div class="order-right"><em class="${recordedClass(point.recorded)}">${statusText}</em>${orderChip}</div>
    </div>`;
  }).join("");

  const workorders = document.getElementById("workorders");
  if (!patrol.orders || patrol.orders.length === 0) {
    workorders.innerHTML = '<p class="muted">暂无工单，记录异常后自动开单。</p>';
  } else {
    workorders.innerHTML = patrol.orders.map((order) => `
      <div class="wo ${orderClass(order.status)}">
        <div><strong>${order.id}</strong><span>${order.pointName} · ${order.level}</span></div>
        <div class="wo-right">
          <em class="${orderClass(order.status)}">${order.status}</em>
          ${order.status === "处置中" ? `<button class="btn wo-resolve" data-id="${order.id}">处置完成</button>` : ""}
        </div>
      </div>`).join("");
  }

  const ledger = document.getElementById("ledger");
  if (patrol.records.length === 0) {
    ledger.innerHTML = '<p class="muted">暂无记录，完成巡查后自动生成。</p>';
  } else {
    ledger.innerHTML = patrol.records.map((record) => `
      <div class="ledger-row">
        <span class="ledger-point">${record.kind === "复检" ? "[复检] " : ""}${record.point}</span>
        <em class="${recordedClass(record.status)}">${record.status}</em>
        <span class="ledger-step">第 ${record.step} 格</span>
      </div>`).join("");
  }

  document.getElementById("begin").disabled = patrol.phase !== "待命中";
  document.getElementById("start").disabled = !["待出发", "已暂停"].includes(patrol.phase);
  document.getElementById("start").textContent = patrol.phase === "已暂停" ? "继续巡查" : "② 开始巡查";
  document.getElementById("record-actions").style.display = patrol.phase === "待记录" ? "grid" : "none";
  document.getElementById("recheck-actions").style.display = patrol.phase === "待复检" ? "grid" : "none";
  document.querySelectorAll(".controls button[data-dir]").forEach((button) => {
    button.disabled = patrol.phase === "巡检中" || patrol.phase === "待复检";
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

async function patrolTick() {
  timer = null;
  try {
    applyState(await request("/api/patrol/step", { method: "POST" }));
    if (patrol.phase === "巡检中") timer = setTimeout(patrolTick, 180);
  } catch (err) {
    document.getElementById("message").textContent = err.message;
  }
}

function startAnimation() {
  if (timer === null && patrol.phase === "巡检中") patrolTick();
}

document.getElementById("begin").addEventListener("click", async () => {
  applyState(await request("/api/patrol/begin", { method: "POST" }));
});
document.getElementById("start").addEventListener("click", async () => {
  applyState(await request("/api/patrol/start", { method: "POST" }));
  startAnimation();
});
document.querySelectorAll("#record-actions button[data-status]").forEach((button) => {
  button.addEventListener("click", async () => {
    try {
      applyState(await request("/api/patrol/record", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ status: button.dataset.status }),
      }));
      if (patrol.phase === "巡检完成") loadShifts();
      startAnimation();
    } catch (err) {
      document.getElementById("message").textContent = err.message;
    }
  });
});
document.querySelectorAll("#recheck-actions button[data-recheck]").forEach((button) => {
  button.addEventListener("click", async () => {
    try {
      applyState(await request("/api/patrol/recheck", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ status: button.dataset.recheck }),
      }));
      if (patrol.phase === "巡检完成") loadShifts();
      startAnimation();
    } catch (err) {
      document.getElementById("message").textContent = err.message;
    }
  });
});
document.getElementById("workorders").addEventListener("click", async (event) => {
  const button = event.target.closest(".wo-resolve");
  if (!button) return;
  try {
    applyState(await request("/api/patrol/order/resolve", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id: button.dataset.id }),
    }));
    startAnimation();
  } catch (err) {
    document.getElementById("message").textContent = err.message;
  }
});
document.getElementById("reset").addEventListener("click", async () => {
  if (timer !== null) { clearTimeout(timer); timer = null; }
  applyState(await request("/api/patrol/reset", { method: "POST" }));
  loadShifts();
});
document.getElementById("stop").addEventListener("click", async () => {
  if (timer !== null) { clearTimeout(timer); timer = null; }
  applyState(await request("/api/robot/stop", { method: "POST" }));
});
document.querySelectorAll(".controls button[data-dir]").forEach((button) => {
  button.addEventListener("click", () => sendMove(button.dataset.dir));
});

setInterval(async () => {
  if (timer === null && patrol.phase !== "巡检中") {
    try { applyState(await request("/api/patrol/state")); } catch (_) { /* 保留当前画面 */ }
  }
}, 2500);

loadAll();
