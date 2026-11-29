package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

const (
	mapCols = 32
	mapRows = 20
)

type healthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type robotResponse struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Facing string `json:"facing"`
	Status string `json:"status"`
}

type moveRequest struct {
	Dir string `json:"dir"`
}

type cell struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type dormPoint struct {
	Name string `json:"name"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type mapResponse struct {
	Cols    int         `json:"cols"`
	Rows    int         `json:"rows"`
	Walls   []cell      `json:"walls"`
	Targets []dormPoint `json:"targets"`
	Gate    cell        `json:"gate"`
	Start   cell        `json:"start"`
}

// 校园原图上的道路被抽象成隐藏网格；前端只显示原图，不显示这些格子。
var roadCells = buildRoadCells()

func buildRoadCells() map[cell]bool {
	roads := make(map[cell]bool)
	segments := [][2]cell{
		{{X: 22, Y: 19}, {X: 22, Y: 18}}, // 唯一入口：图书馆前方大门
		{{X: 22, Y: 18}, {X: 16, Y: 18}}, // 接驳路至景行路
		{{X: 16, Y: 18}, {X: 16, Y: 10}}, // 景行路
		{{X: 16, Y: 10}, {X: 8, Y: 10}},  // 中部横向道路
		{{X: 8, Y: 10}, {X: 8, Y: 5}},    // 知行路：沿楼群西侧黄线，避开海智、海信
		{{X: 8, Y: 8}, {X: 6, Y: 8}},     // 海和楼北侧道路
		{{X: 6, Y: 8}, {X: 6, Y: 6}},     // 宿舍区内纵向道路
		{{X: 18, Y: 19}, {X: 23, Y: 19}}, // 校外待命区
	}
	for _, segment := range segments {
		a, b := segment[0], segment[1]
		dx := 0
		if b.X > a.X {
			dx = 1
		} else if b.X < a.X {
			dx = -1
		}
		dy := 0
		if b.Y > a.Y {
			dy = 1
		} else if b.Y < a.Y {
			dy = -1
		}
		for pos := a; ; pos = (cell{X: pos.X + dx, Y: pos.Y + dy}) {
			roads[pos] = true
			if pos == b {
				break
			}
		}
	}
	return roads
}

var dorms = []dormPoint{
	{Name: "海富宿舍", X: 6, Y: 8},
	{Name: "海强宿舍", X: 6, Y: 6},
	{Name: "海德宿舍", X: 8, Y: 5},
}

var (
	gateCell  = cell{X: 22, Y: 18}
	startCell = cell{X: 22, Y: 19}
)

type deliveryOrder struct {
	ID     string `json:"id"`
	Dorm   string `json:"dorm"`
	Status string `json:"status"`
}

type deliveryState struct {
	Phase     string          `json:"phase"`
	Message   string          `json:"message"`
	Orders    []deliveryOrder `json:"orders"`
	Steps     int             `json:"steps"`
	Completed int             `json:"completed"`
	Total     int             `json:"total"`
	Route     []cell          `json:"route"`
}

var robot = initialRobot()
var delivery = initialDelivery()

// 以下三个字段是当前配送任务的内部进度，不直接暴露给前端。
var route []cell
var stage string
var current int

func initialRobot() robotResponse {
	return robotResponse{X: startCell.X, Y: startCell.Y, Facing: "左", Status: "待机"}
}

func initialDelivery() deliveryState {
	return deliveryState{
		Phase:   "等待人工接驳",
		Message: "等待人工将友谊便利店的快递送到图书馆前方校门",
		Orders: []deliveryOrder{
			{ID: "YD001", Dorm: dorms[0].Name, Status: "待接驳"},
			{ID: "YD002", Dorm: dorms[1].Name, Status: "待接驳"},
			{ID: "YD003", Dorm: dorms[2].Name, Status: "待接驳"},
		},
		Total: len(dorms),
		Route: []cell{},
	}
}

func resetDelivery() {
	robot = initialRobot()
	delivery = initialDelivery()
	route = []cell{}
	stage = ""
	current = 0
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(value)
}

func writeDeliveryState(w http.ResponseWriter) {
	writeJSON(w, map[string]interface{}{"robot": robot, "delivery": delivery})
}

func syncRoute() {
	delivery.Route = append([]cell{}, route...)
}

func isWall(x, y int) bool {
	return !roadCells[cell{X: x, Y: y}]
}

// bfsPath 返回包含起点与终点的最短可行路径。
func bfsPath(start, goal cell) ([]cell, bool) {
	if start == goal {
		return []cell{start}, true
	}
	visited := map[cell]bool{start: true}
	prev := map[cell]cell{}
	queue := []cell{start}
	dirs := []cell{{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0}}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, dir := range dirs {
			next := cell{X: cur.X + dir.X, Y: cur.Y + dir.Y}
			if next.X < 0 || next.X >= mapCols || next.Y < 0 || next.Y >= mapRows || isWall(next.X, next.Y) || visited[next] {
				continue
			}
			visited[next] = true
			prev[next] = cur
			if next == goal {
				path := []cell{goal}
				for pos := goal; pos != start; pos = prev[pos] {
					path = append([]cell{prev[pos]}, path...)
				}
				return path, true
			}
			queue = append(queue, next)
		}
	}
	return nil, false
}

func planRoute(goal cell) bool {
	path, ok := bfsPath(cell{X: robot.X, Y: robot.Y}, goal)
	if !ok {
		delivery.Phase = "异常"
		delivery.Message = "目标点不可达，配送已停止"
		robot.Status = "受阻"
		route = []cell{}
		syncRoute()
		return false
	}
	route = path
	syncRoute()
	return true
}

func faceAndMove(next cell) {
	switch {
	case next.X > robot.X:
		robot.Facing = "右"
	case next.X < robot.X:
		robot.Facing = "左"
	case next.Y > robot.Y:
		robot.Facing = "下"
	case next.Y < robot.Y:
		robot.Facing = "上"
	}
	robot.X = next.X
	robot.Y = next.Y
}

// handleArrival 处理到达接驳点或宿舍楼下后的状态流转。
func handleArrival() {
	if stage == "toGate" {
		stage = "toDorm"
		current = 0
		delivery.Orders[current].Status = "配送中"
		delivery.Message = "已进入图书馆前方校门并取件，前往" + dorms[current].Name
		robot.Status = "配送中"
		planRoute(cell{X: dorms[current].X, Y: dorms[current].Y})
		return
	}

	delivery.Orders[current].Status = "已送达"
	delivery.Completed++
	if current+1 >= len(dorms) {
		delivery.Phase = "已完成"
		delivery.Message = "全部快递已送达宿舍楼下"
		robot.Status = "配送完成"
		route = []cell{}
		syncRoute()
		return
	}

	current++
	delivery.Orders[current].Status = "配送中"
	delivery.Message = "继续前往" + dorms[current].Name
	robot.Status = "配送中"
	planRoute(cell{X: dorms[current].X, Y: dorms[current].Y})
}

func mapHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, mapResponse{Cols: mapCols, Rows: mapRows, Walls: []cell{}, Targets: dorms, Gate: gateCell, Start: startCell})
}

func robotHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, robot)
}

func moveHandler(w http.ResponseWriter, r *http.Request) {
	if delivery.Phase == "配送中" {
		http.Error(w, "自动配送期间不能手动移动", http.StatusConflict)
		return
	}
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}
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
	if next.X < 0 || next.X >= mapCols || next.Y < 0 || next.Y >= mapRows || isWall(next.X, next.Y) {
		robot.Status = "受阻"
		writeJSON(w, robot)
		return
	}
	robot = next
	robot.Status = "移动"
	writeJSON(w, robot)
}

func stopHandler(w http.ResponseWriter, r *http.Request) {
	if delivery.Phase == "配送中" {
		delivery.Phase = "已暂停"
		delivery.Message = "配送已暂停，可点击继续配送"
	}
	robot.Status = "待机"
	writeDeliveryState(w)
}

// arriveHandler 只模拟人工交接，不让机器人驶出校园。
func arriveHandler(w http.ResponseWriter, r *http.Request) {
	if delivery.Phase != "等待人工接驳" {
		writeDeliveryState(w)
		return
	}
	for i := range delivery.Orders {
		delivery.Orders[i].Status = "待配送"
	}
	delivery.Phase = "待取件"
	delivery.Message = "快递已到达图书馆前方校门，可以开始校内配送"
	writeDeliveryState(w)
}

func startDeliveryHandler(w http.ResponseWriter, r *http.Request) {
	switch delivery.Phase {
	case "等待人工接驳":
		delivery.Message = "请先确认人工已将快递送到校园门口"
	case "待取件":
		delivery.Phase = "配送中"
		stage = "toGate"
		current = 0
		robot.Status = "前往取件"
		delivery.Message = "正在前往校园门口取件"
		planRoute(gateCell)
	case "已暂停":
		delivery.Phase = "配送中"
		robot.Status = "配送中"
		delivery.Message = "继续校内配送"
	}
	writeDeliveryState(w)
}

// stepDeliveryHandler 每次最多前进一格，前端通过连续调用形成动画。
func stepDeliveryHandler(w http.ResponseWriter, r *http.Request) {
	if delivery.Phase != "配送中" {
		writeDeliveryState(w)
		return
	}
	if len(route) <= 1 {
		handleArrival()
		writeDeliveryState(w)
		return
	}

	faceAndMove(route[1])
	route = route[1:]
	delivery.Steps++
	if stage == "toGate" {
		robot.Status = "前往取件"
	} else {
		robot.Status = "配送中"
	}
	syncRoute()
	if len(route) == 1 {
		handleArrival()
	}
	writeDeliveryState(w)
}

func deliveryStateHandler(w http.ResponseWriter, r *http.Request) {
	writeDeliveryState(w)
}

func deliveryResetHandler(w http.ResponseWriter, r *http.Request) {
	resetDelivery()
	writeDeliveryState(w)
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, healthResponse{Status: "ok", Message: "后端已启动，链路正常"})
}

func main() {
	http.HandleFunc("/api/health", healthHandler)
	http.HandleFunc("/api/robot", robotHandler)
	http.HandleFunc("/api/robot/move", moveHandler)
	http.HandleFunc("/api/robot/stop", stopHandler)
	http.HandleFunc("/api/map", mapHandler)
	http.HandleFunc("/api/delivery/arrive", arriveHandler)
	http.HandleFunc("/api/delivery/start", startDeliveryHandler)
	http.HandleFunc("/api/delivery/step", stepDeliveryHandler)
	http.HandleFunc("/api/delivery/state", deliveryStateHandler)
	http.HandleFunc("/api/delivery/reset", deliveryResetHandler)

	frontendDir := filepath.Join("..", "frontend")
	if _, err := os.Stat(frontendDir); err == nil {
		http.Handle("/", http.FileServer(http.Dir(frontendDir)))
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	http.ListenAndServe(":"+port, nil)
}
