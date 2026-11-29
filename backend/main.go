// main.go 是后端程序的入口文件。
// 程序从 main() 函数开始执行。
package main

import (
	"encoding/json" // 把结构体转成 JSON 文本
	"net/http"     // 标准库自带的 Web 服务能力
	"os"
	"path/filepath"
)

// healthResponse 是 /api/health 接口要返回的数据结构。
// 结构体里每个字段后面的 `json:"..."` 标签，决定它在 JSON 里叫什么名字。
type healthResponse struct {
	Status string `json:"status"`
	Message string `json:"message"`
}

// robotResponse 是 /api/robot 接口返回的机器人状态。
type robotResponse struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing"`
	Status string `json:"status"`
}

// moveRequest 是前端发送移动指令时的请求体。
type moveRequest struct {
	Dir string `json:"dir"` // up / down / left / right
}

// cell 是地图上的一个坐标点（墙或巡检点）。
type cell struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// mapResponse 是 /api/map 返回的地图结构。
type mapResponse struct {
	Cols    int    `json:"cols"`
	Rows    int    `json:"rows"`
	Walls   []cell `json:"walls"`
	Targets []cell `json:"targets"`
}

// 地图边界：8 列 8 行，坐标从 0 开始，合法范围 0~7。
const (
	mapCols = 8
	mapRows = 8
)

// walls 是不可通行的墙格。
var walls = []cell{
	{X: 3, Y: 0}, {X: 3, Y: 1}, {X: 3, Y: 2},
	{X: 5, Y: 5}, {X: 5, Y: 6}, {X: 5, Y: 7},
	{X: 1, Y: 4}, {X: 2, Y: 4},
}

// targets 是巡检点（机器人要去的地方）。
var targets = []cell{
	{X: 6, Y: 1}, {X: 1, Y: 6}, {X: 7, Y: 7},
}

// isWall 判断某坐标是不是墙。
func isWall(x, y int) bool {
	for _, w := range walls {
		if w.X == x && w.Y == y {
			return true
		}
	}
	return false
}

// mapHandler 返回地图：尺寸、墙和巡检点。
func mapHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(mapResponse{
		Cols:    mapCols,
		Rows:    mapRows,
		Walls:   walls,
		Targets: targets,
	})
}

// robot 是保存在后端内存里的机器人当前状态。
// 基础版用内存即可；重启服务会回到初始位置。
var robot = robotResponse{
	X:      1,
	Y:      1,
	Facing: "上",
	Status: "待机",
}

// robotHandler 返回机器人当前的位置、朝向和状态。
func robotHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(robot)
}

// moveHandler 处理移动指令：先算下一步位置，越界就留在原地并记受阻。
func moveHandler(w http.ResponseWriter, r *http.Request) {
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}

	// 按指令算出候选位置和朝向。方向用英文标识：up/down/left/right。
	next := robotResponse{X: robot.X, Y: robot.Y, Facing: robot.Facing}
	switch req.Dir {
	case "up":
		next.Y--
		next.Facing = "上"
	case "down":
		next.Y++
		next.Facing = "下"
	case "left":
		next.X--
		next.Facing = "左"
	case "right":
		next.X++
		next.Facing = "右"
	default:
		http.Error(w, "方向只能是 up/down/left/right", http.StatusBadRequest)
		return
	}

	// 边界判断：候选位置出界或撞墙就不移动，状态记受阻。
	if next.X < 0 || next.X >= mapCols || next.Y < 0 || next.Y >= mapRows || isWall(next.X, next.Y) {
		robot.Status = "受阻"
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(robot)
		return
	}

	// 在界内：真正更新位置。
	robot.X = next.X
	robot.Y = next.Y
	robot.Facing = next.Facing
	robot.Status = "移动"

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(robot)
}

// stopHandler 停止当前动作：位置不变，状态置为待机。
func stopHandler(w http.ResponseWriter, r *http.Request) {
	robot.Status = "待机"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(robot)
}

// healthHandler 是处理 /api/health 请求的函数（处理器）。
// 它的固定写法：接收 http.ResponseWriter（用来写回响应）和 *http.Request（请求信息）。
func healthHandler(w http.ResponseWriter, r *http.Request) {
	// 组装要返回的数据
	resp := healthResponse{
		Status:  "ok",
		Message: "后端已启动，链路正常",
	}

	// 告诉浏览器：返回的内容是 JSON 格式
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// 把结构体编码成 JSON 并写回响应；出错时返回 500
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func main() {
	// 注册路由：访问 /api/health 时，交给 healthHandler 处理
	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/robot", robotHandler)
	http.HandleFunc("/api/robot/move", moveHandler)
	http.HandleFunc("/api/robot/stop", stopHandler)
	http.HandleFunc("/api/map", mapHandler)

	// 托管前端静态页面：frontend 目录里的 HTML/CSS/JS。
	// 开发期后端同时负责出页面，避免单独再起一个前端服务做跨域转发。
	frontendDir := filepath.Join("..", "frontend")
	if _, err := os.Stat(frontendDir); err == nil {
		http.Handle("/", http.FileServer(http.Dir(frontendDir)))
	}

	// 启动服务，监听本机 8080 端口。
	// 第二个参数 nil 表示用默认的路由管理器。
	// 这一行会一直运行，阻塞在这里，等待浏览器来访问。
	http.ListenAndServe(":8080", nil)
}
