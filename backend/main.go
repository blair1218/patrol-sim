package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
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

type resolveRequest struct {
	ID string `json:"id"`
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

// 校园导览图上的巡检道路被抽象成隐藏网格；前端只显示导览图，不显示这些格子。
var roadCells = buildRoadCells()

func buildRoadCells() map[cell]bool {
	roads := make(map[cell]bool)
	segments := [][2]cell{
		{{X: 22, Y: 19}, {X: 22, Y: 18}}, // 唯一入口：校园主门（锦绣大道）
		{{X: 22, Y: 18}, {X: 16, Y: 18}}, // 主门至校园环路
		{{X: 16, Y: 18}, {X: 16, Y: 10}}, // 校园环路
		{{X: 16, Y: 10}, {X: 8, Y: 10}},  // 中部横向道路
		{{X: 8, Y: 10}, {X: 8, Y: 5}},    // 西侧纵向道路：知行路，沿公寓楼群西侧
		{{X: 10, Y: 6}, {X: 10, Y: 10}},  // 公寓区与嘉禾食堂之间的南北步道（楼群东侧）
		{{X: 14, Y: 12}, {X: 16, Y: 12}}, // 行健运动场东侧道路（昱行路）
		{{X: 18, Y: 19}, {X: 23, Y: 19}}, // 机器人待命区（校园主门内）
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
	{Name: "学生公寓区", X: 10, Y: 8},  // 图上海智·海信·海义·海礼楼群旁，夜间巡查重点
	{Name: "嘉禾食堂", X: 10, Y: 6},   // 图上真实标注，用气用电与消防重点部位
	{Name: "行健运动场", X: 14, Y: 12}, // 图上真实标注，沿昱行路一侧的周界巡查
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
	Kind   string `json:"kind"` // 巡检 / 复检
}

// workOrder 隐患工单：记录异常自动开单，处置完成后由机器人复检销项。
type workOrder struct {
	ID          string `json:"id"`
	PointID     string `json:"pointId"`
	PointName   string `json:"pointName"`
	Level       string `json:"level"`
	Status      string `json:"status"` // 处置中 / 待复检 / 已销项
	CreatedStep int    `json:"createdStep"`
	ClosedStep  int    `json:"closedStep"`
	Rounds      int    `json:"rounds"`
}

type patrolState struct {
	Phase     string         `json:"phase"`
	Message   string         `json:"message"`
	Points    []pointState   `json:"points"`
	Records   []patrolRecord `json:"records"`
	Orders    []workOrder    `json:"orders"`
	Steps     int            `json:"steps"`
	Completed int            `json:"completed"`
	Total     int            `json:"total"`
	Route     []cell         `json:"route"`
}

// shiftArchive 已完成班次的落盘档案：台账是本产品宣称的核心价值，必须重启可查。
type shiftArchive struct {
	FinishedAt string         `json:"finishedAt"`
	Steps      int            `json:"steps"`
	Completed  int            `json:"completed"`
	Total      int            `json:"total"`
	OpenOrders int            `json:"openOrders"`
	Points     []pointState   `json:"points"`
	Records    []patrolRecord `json:"records"`
	Orders     []workOrder    `json:"orders"`
}

func dataDirPath() string {
	if dir := os.Getenv("PATROL_DATA_DIR"); dir != "" {
		return dir
	}
	return "data"
}

// persistShift 将完成班次追加写入 shifts.json；写盘失败仅降级，不中断演示。
func persistShift() {
	dir := dataDirPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, "shifts.json")
	shifts := []shiftArchive{}
	if content, err := os.ReadFile(path); err == nil {
		json.Unmarshal(content, &shifts)
	}
	shifts = append(shifts, shiftArchive{
		FinishedAt: time.Now().Format("2006-01-02 15:04:05"),
		Steps:      patrol.Steps,
		Completed:  patrol.Completed,
		Total:      patrol.Total,
		OpenOrders: openOrderCount(),
		Points:     patrol.Points,
		Records:    patrol.Records,
		Orders:     patrol.Orders,
	})
	if content, err := json.MarshalIndent(shifts, "", "  "); err == nil {
		os.WriteFile(path, content, 0o644)
	}
}

func shiftsHandler(w http.ResponseWriter, r *http.Request) {
	shifts := []shiftArchive{}
	if content, err := os.ReadFile(filepath.Join(dataDirPath(), "shifts.json")); err == nil {
		json.Unmarshal(content, &shifts)
	}
	writeJSON(w, map[string]interface{}{"shifts": shifts})
}

var robot = initialRobot()
var patrol = initialPatrol()

// 以下字段是当前巡检任务的内部进度，不直接暴露给前端。
var route []cell
var stage string
var nextPoint int
var pendingOrder string
var orderSeq int

// goalTask 是机器人的待抵达目标：point 为 scheduled 巡检点位索引；
// orderID 非空表示这是一次工单复检任务（动态插队的改道目标）。
type goalTask struct {
	point   int
	orderID string
}

var goalQueue []goalTask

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
		Orders:  []workOrder{},
		Total:   len(patrolPoints),
		Route:   []cell{},
	}
}

func resetPatrol() {
	robot = initialRobot()
	patrol = initialPatrol()
	route = []cell{}
	stage = ""
	nextPoint = 0
	pendingOrder = ""
	orderSeq = 0
	goalQueue = []goalTask{}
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

func pointCell(index int) cell {
	return cell{X: patrolPoints[index].X, Y: patrolPoints[index].Y}
}

func openOrderCount() int {
	count := 0
	for _, order := range patrol.Orders {
		if order.Status != "已销项" {
			count++
		}
	}
	return count
}

// finishPatrol 结束班次并归档；若仍有未销项工单，在提示中如实说明。
func finishPatrol() {
	patrol.Phase = "巡检完成"
	if open := openOrderCount(); open > 0 {
		patrol.Message = fmt.Sprintf("巡检台账已生成并归档，尚有 %d 项工单未销项", open)
	} else {
		patrol.Message = "全部点位已记录，隐患全部销项，巡检台账已生成并归档"
	}
	robot.Status = "巡检完成"
	route = []cell{}
	syncRoute()
	persistShift()
}

// advanceToNextGoal 弹出目标队列的下一个任务并规划路线；
// 队列为空时返回 false，由调用方结束班次。
func advanceToNextGoal() bool {
	if len(goalQueue) == 0 {
		return false
	}
	task := goalQueue[0]
	goalQueue = goalQueue[1:]
	pendingOrder = task.orderID
	nextPoint = task.point
	name := patrolPoints[task.point].Name
	patrol.Phase = "巡检中"
	if task.orderID == "" {
		patrol.Points[nextPoint].Status = "巡查中"
		patrol.Message = "继续前往" + name
		robot.Status = "巡检中"
	} else {
		patrol.Message = "复检任务：改道前往" + name
		robot.Status = "前往复检"
	}
	planRoute(pointCell(task.point))
	return true
}

// handleArrival 处理到达校园主门或目标任务点后的状态流转。
func handleArrival() {
	if stage == "toEntry" {
		stage = "visit"
		advanceToNextGoal()
		return
	}

	if pendingOrder != "" {
		patrol.Phase = "待复检"
		patrol.Message = "已到达" + patrolPoints[nextPoint].Name + "，请复核隐患处置结果"
		robot.Status = "复检中"
		route = []cell{}
		syncRoute()
		return
	}

	patrol.Points[nextPoint].Status = "待记录"
	patrol.Phase = "待记录"
	patrol.Message = "已到达" + patrol.Points[nextPoint].Name + "，请记录点位状态"
	robot.Status = "记录中"
	route = []cell{}
	syncRoute()
}

func createWorkOrder(pointIndex int, level string) workOrder {
	orderSeq++
	order := workOrder{
		ID:          fmt.Sprintf("W%03d", orderSeq),
		PointID:     patrol.Points[pointIndex].ID,
		PointName:   patrol.Points[pointIndex].Name,
		Level:       level,
		Status:      "处置中",
		CreatedStep: patrol.Steps,
	}
	patrol.Orders = append(patrol.Orders, order)
	return order
}

func mapHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, mapResponse{Cols: mapCols, Rows: mapRows, Walls: []cell{}, Targets: patrolPoints, Gate: gateCell, Start: startCell})
}

func robotHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, robot)
}

func moveHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase == "巡检中" || patrol.Phase == "待复检" {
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
		nextPoint = 0
		goalQueue = []goalTask{{point: 0}, {point: 1}, {point: 2}}
		robot.Status = "前往主门"
		patrol.Message = "正在前往校园主门"
		planRoute(gateCell)
	case "已暂停":
		patrol.Phase = "巡检中"
		robot.Status = "巡检中"
		patrol.Message = "继续校园巡查"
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
	} else if pendingOrder != "" {
		robot.Status = "前往复检"
	} else {
		robot.Status = "巡检中"
	}
	syncRoute()
	if len(route) == 1 {
		handleArrival()
	}
	writePatrolState(w)
}

// recordHandler 在到达点位后写入模拟状态记录；异常状态自动开出隐患工单。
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

	patrol.Points[nextPoint].Status = "已记录"
	patrol.Points[nextPoint].Recorded = req.Status
	patrol.Records = append(patrol.Records, patrolRecord{
		Point:  patrol.Points[nextPoint].Name,
		Status: req.Status,
		Step:   patrol.Steps,
		Kind:   "巡检",
	})
	patrol.Completed++

	if req.Status != "正常" {
		order := createWorkOrder(nextPoint, req.Status)
		patrol.Message = "已记录" + req.Status + "，工单 " + order.ID + " 已派发处置"
	} else {
		patrol.Message = "已记录" + patrol.Points[nextPoint].Name + "状态正常"
	}

	if !advanceToNextGoal() {
		finishPatrol()
	}
	writePatrolState(w)
}

// resolveOrderHandler 保安确认隐患处置完成，工单转为待复检，
// 复检任务插队进入机器人目标队列，实现路线动态重规划。
func resolveOrderHandler(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}
	index := -1
	for i := range patrol.Orders {
		if patrol.Orders[i].ID == req.ID {
			index = i
			break
		}
	}
	if index < 0 {
		http.Error(w, "工单不存在", http.StatusNotFound)
		return
	}
	order := &patrol.Orders[index]
	if order.Status != "处置中" {
		http.Error(w, "仅处置中的工单可以确认完成", http.StatusConflict)
		return
	}
	order.Status = "待复检"

	pointIndex := -1
	for i := range patrolPoints {
		if patrol.Points[i].ID == order.PointID {
			pointIndex = i
			break
		}
	}
	task := goalTask{point: pointIndex, orderID: order.ID}

	switch patrol.Phase {
	case "巡检完成":
		patrol.Phase = "巡检中"
		stage = "visit"
		pendingOrder = order.ID
		robot.Status = "前往复检"
		patrol.Message = "工单 " + order.ID + " 处置完成，机器人出发复检"
		planRoute(pointCell(pointIndex))
		writePatrolState(w)
		return
	default:
		// 复检任务插队：当前路线走完后优先复核该点位。
		goalQueue = append([]goalTask{task}, goalQueue...)
		patrol.Message = "工单 " + order.ID + " 处置完成，已插入复检任务"
	}
	writePatrolState(w)
}

// recheckHandler 机器人到达隐患点位后的复核记录：通过则销项，未通过则重新处置。
func recheckHandler(w http.ResponseWriter, r *http.Request) {
	if patrol.Phase != "待复检" {
		http.Error(w, "当前没有待复检的点位", http.StatusConflict)
		return
	}
	var req recordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
		return
	}
	if !allowedRecordStatuses[req.Status] {
		http.Error(w, "复核结果只能是 正常/疑似异常/告警", http.StatusBadRequest)
		return
	}
	var order *workOrder
	for i := range patrol.Orders {
		if patrol.Orders[i].ID == pendingOrder {
			order = &patrol.Orders[i]
			break
		}
	}
	if order == nil {
		http.Error(w, "复检任务没有关联工单", http.StatusConflict)
		return
	}

	patrol.Records = append(patrol.Records, patrolRecord{
		Point:  order.PointName,
		Status: req.Status,
		Step:   patrol.Steps,
		Kind:   "复检",
	})
	patrol.Points[nextPoint].Recorded = req.Status
	order.Rounds++

	if req.Status == "正常" {
		order.Status = "已销项"
		order.ClosedStep = patrol.Steps
		patrol.Message = "复检通过，工单 " + order.ID + " 已销项"
	} else {
		order.Status = "处置中"
		patrol.Message = "复检未通过（" + req.Status + "），工单 " + order.ID + " 重新进入处置"
	}
	pendingOrder = ""

	if !advanceToNextGoal() {
		finishPatrol()
	}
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
	http.HandleFunc("/api/patrol/order/resolve", resolveOrderHandler)
	http.HandleFunc("/api/patrol/recheck", recheckHandler)
	http.HandleFunc("/api/patrol/state", patrolStateHandler)
	http.HandleFunc("/api/patrol/shifts", shiftsHandler)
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
