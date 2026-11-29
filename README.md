# 校园实验室 · 夜间巡检机器人仿真

基于 Web 的智能巡检机器人二维仿真系统。浏览器中查看实验室二维地图，手动控制机器人移动，观察位置、朝向与运行状态变化。

## 在线演示

待部署后填写。

## 技术选型

- 前端：原生 HTML + CSS + JavaScript，地图与机器人使用 Canvas 绘制。
- 后端：Go（标准库 net/http），提供 REST API。
- 仿真逻辑：Go 后端内存维护机器人状态与地图规则。
- CI：GitHub Actions（待补充）。
- Docker 部署：待补充。

## 已实现功能

- `/api/health`：后端健康检查。
- `/api/map`：返回地图尺寸、墙体（不可通行）与巡检点。
- `/api/robot`：返回机器人当前位置、朝向与状态。
- `POST /api/robot/move`：发送移动指令（up/down/left/right），越界或撞墙时拦截并标记"受阻"。
- `POST /api/robot/stop`：停止当前动作，状态回到"待机"。
- 后端测试覆盖：正常移动、越界拦截、撞墙拦截、非法指令、停止、地图返回。

## 本地运行

1. 进入后端目录：`cd backend`
2. 启动服务：`go run .`
3. 浏览器打开：`http://127.0.0.1:8080/`
4. 运行测试：`go test ./...`

## 目录结构

```
patrol-sim/
├── frontend/    网页（HTML/CSS/JS + Canvas）
├── backend/     Go 后端（接口 + 仿真规则 + 测试）
└── docs/        需求、架构、分工、部署文档
```

## 项目文档

见 docs/（待补充）。
