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

type recordRequest struct {
	Status string `json:"status"`
}

type cell struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type patrolPointDef struct {
	Name string `json:"name"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type mapResponse struct {
	Cols    int              `json:"cols"`
	Rows    int              `json:"rows"`
	Walls   []cell           `json:"walls"`
	Targets []patrolPointDef `json:"targets"`
	Gate    cell             `json:"gate"`
	Start   cell             `json:"start"`
}

// 园区导览图上的巡检道路被抽象成隐藏网格；前端只显示导览图，不显示这些格子。
var roadCells = buildRoadCells()

func buildRoadCells() map[cell]bool {
	roads := make(map[cell]bool)
	segments := [][2]cell{
		{{X: 22, Y: 19}, {X: 22, Y: 18}}, // 唯一入口：园区主门
		{{X: 22, Y: 18}, {X: 16, Y: 18}}, // 主门至园区环路
		{{X: 16, Y: 18}, {X: 16, Y: 10}}, // 园区环路
		{{X: 16, Y: 10}, {X: 8, Y: 10}},  // 中部横向道路
		{{X: 8, Y: 10}, {X: 8, Y: 5}},    // 西侧纵向道路：沿楼群西侧，避开东侧楼群
		{{X: 8, Y: 8}, {X: 6, Y: 8}},     // 楼群北侧道路
		{{X: 6, Y: 8}, {X: 6, Y: 6}},     // 楼群区内纵向道路
		{{X: 18, Y: 19}, {X: 23, Y: 19}}, // 机器人待命区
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

var patrolPoints = []patrolPointDef{
	{Name: "消防通道（东区）", X: 6, Y: 8},
	{Name: "设备间（北区）", X: 6, Y: 6},
	{Name: "停车场出入口", X: 8, Y: 5},
}

var (
	gateCell  = cell{X: 22, Y: 18}
	startCell = cell{X: 22, Y: 19}
)

// 允许记录的模拟点位状态；不接入真实摄像头识别。
var allowedRecordStatuses = map[string]bool{
	"正常":   true,
	"疑似异常": true,
	"告警":   true,
}

type pointState struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Recorded string `json:"recorded"`
}

type patrolRecord struct {
	Point  string `json:"point"`
	Status string `json:"status"`
	Step   int    `json:"step"`
}

type patrolState struct {
	Phase     string         `json:"phase"`
	Message   string         `json:"message"`
	Points    []pointState   `json:"points"`
	Records   []patrolRecord `json:"records"`
	Steps     int            `json:"steps"`
	Completed int            `json:"completed"`
	Total     int            `json:"total"`
	Route     []cell         `json:"route"`
}

var robot = initialRobot()
var patrol = initialPatrol()

// 以下三个字段是当前巡检任务的内部进度，不直接暴露给前端。
var route []cell
var stage string
var current int

func initialRobot() robotResponse {
	return robotResponse{X: startCell.X, Y: startCell.Y, Facing: "左", Status: "待机"}
}

func initialPatrol() patrolState {
	return patrolState{
		Phase:   "待命中",
		Message: "等待管理员确认开始巡检班次",
		Points: []pointState{
			{ID: "P001", Name: patrolPoints[0].Name, Status: "待巡查", Recorded: "-"},
			{ID: "P002", Name: patrolPoints[1].Name, Status: "待巡查", Recorded: "-"},
			{ID: "P003", Name: patrolPoints[2].Name, Status: "待巡查", Recorded: "-"},
		},
		Records: []patrolRecord{},
		Total:   len(patrolPoints),
		Route:   []cell{},
	}
}

func resetPatrol() {
	robot = initialRobot()
	patrol = initialPatrol()
	route = []cell{}
	stage = ""
	current = 0
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(value)
}

func writePatrolState(w http.ResponseWriter) {
	writeJSON(w, map[string]interface{}{"robot": robot, "patrol": patrol})
}

func syncRoute() {
	patrol.Route = append([]cell{}, route...)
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
		patrol.Phase = "异常"
		patrol.Message = "目标点位不可达，巡检已停止"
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

// handleArrival 处理到达园区主门或巡检点位后的状态流转。
func handleArrival() {
	if stage == "toEntry" {
		stage = "toPoint"
		current = 0
		patrol.Points[current].Status = "巡查中"
		patrol.Message = "已进入园区主门，前往" + patrolPoints[current].Name
		robot.Status = "巡检中"
		planRoute(cell{X: patrolPoints[current].X, Y: patrolPoints[current].Y})
		return
	}

	patrol.Points[current].Status = "待记录"
	patrol.Phase = "待记录"
	patrol.Message = "已到达" + patrol.Points[current].Name + "，请记录点位状态"
	robot.Status = "记录中"
	route = []cell{}
	syncRoute()
}

func mapHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, mapResponse{Cols: mapCols, Rows: mapRows, Walls: []cell{}, Targets: patrolPoints, Gate: gateCell, Start: startCell})
}

func robotHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, robot)
}

func moveHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase == "巡检中" {
		http.Error(w, "自动巡检期间不能手动移动", http.StatusConflict)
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
	if patrol.Phase == "巡检中" {
		patrol.Phase = "已暂停"
		patrol.Message = "巡检已暂停，可点击继续巡查"
	}
	robot.Status = "待机"
	writePatrolState(w)
}

// beginHandler 模拟管理员确认开始班次，不让机器人自行出勤。
func beginHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase == "待命中" {
		patrol.Phase = "待出发"
		patrol.Message = "班次已确认，机器人可以出发巡查"
	}
	writePatrolState(w)
}

func startPatrolHandler(w http.ResponseWriter, r *http.Request) {
	switch patrol.Phase {
	case "待命中":
		patrol.Message = "请先确认巡检班次已开始"
	case "待出发":
		patrol.Phase = "巡检中"
		stage = "toEntry"
		current = 0
		robot.Status = "前往主门"
		patrol.Message = "正在前往园区主门"
		planRoute(gateCell)
	case "已暂停":
		patrol.Phase = "巡检中"
		robot.Status = "巡检中"
		patrol.Message = "继续园区巡查"
	}
	writePatrolState(w)
}

// stepPatrolHandler 每次最多前进一格，前端通过连续调用形成动画。
func stepPatrolHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase != "巡检中" {
		writePatrolState(w)
		return
	}
	if len(route) <= 1 {
		handleArrival()
		writePatrolState(w)
		return
	}

	faceAndMove(route[1])
	route = route[1:]
	patrol.Steps++
	if stage == "toEntry" {
		robot.Status = "前往主门"
	} else {
		robot.Status = "巡检中"
	}
	syncRoute()
	if len(route) == 1 {
		handleArrival()
	}
	writePatrolState(w)
}

// recordHandler 在到达点位后写入模拟状态记录；不承诺真实识别结果。
func recordHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase != "待记录" {
		http.Error(w, "当前没有待记录的点位", http.StatusConflict)
		return
	}
	var req recordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}
	if !allowedRecordStatuses[req.Status] {
		http.Error(w, "点位状态只能是 正常/疑似异常/告警", http.StatusBadRequest)
		return
	}

	patrol.Points[current].Status = "已记录"
	patrol.Points[current].Recorded = req.Status
	patrol.Records = append(patrol.Records, patrolRecord{
		Point:  patrol.Points[current].Name,
		Status: req.Status,
		Step:   patrol.Steps,
	})
	patrol.Completed++

	if current+1 >= len(patrolPoints) {
		patrol.Phase = "巡检完成"
		patrol.Message = "全部点位已记录，巡检台账已生成"
		robot.Status = "巡检完成"
		route = []cell{}
		syncRoute()
		writePatrolState(w)
		return
	}

	current++
	patrol.Points[current].Status = "巡查中"
	patrol.Phase = "巡检中"
	patrol.Message = "继续前往" + patrol.Points[current].Name
	robot.Status = "巡检中"
	planRoute(cell{X: patrolPoints[current].X, Y: patrolPoints[current].Y})
	writePatrolState(w)
}

func patrolStateHandler(w http.ResponseWriter, r *http.Request) {
	writePatrolState(w)
}

func patrolResetHandler(w http.ResponseWriter, r *http.Request) {
	resetPatrol()
	writePatrolState(w)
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
	http.HandleFunc("/api/patrol/begin", beginHandler)
	http.HandleFunc("/api/patrol/start", startPatrolHandler)
	http.HandleFunc("/api/patrol/step", stepPatrolHandler)
	http.HandleFunc("/api/patrol/record", recordHandler)
	http.HandleFunc("/api/patrol/state", patrolStateHandler)
	http.HandleFunc("/api/patrol/reset", patrolResetHandler)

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
