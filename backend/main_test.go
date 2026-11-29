package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postMove(dir string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"dir": dir})
	req := httptest.NewRequest(http.MethodPost, "/api/robot/move", bytes.NewReader(body))
	w := httptest.NewRecorder()
	moveHandler(w, req)
	return w
}

func postPatrol(handler http.HandlerFunc) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/patrol/x", nil)
	w := httptest.NewRecorder()
	handler(w, req)
	return w
}

func postRecord(status string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"status": status})
	req := httptest.NewRequest(http.MethodPost, "/api/patrol/record", bytes.NewReader(body))
	w := httptest.NewRecorder()
	recordHandler(w, req)
	return w
}

func postResolve(id string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"id": id})
	req := httptest.NewRequest(http.MethodPost, "/api/patrol/order/resolve", bytes.NewReader(body))
	w := httptest.NewRecorder()
	resolveOrderHandler(w, req)
	return w
}

func postRecheck(status string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"status": status})
	req := httptest.NewRequest(http.MethodPost, "/api/patrol/recheck", bytes.NewReader(body))
	w := httptest.NewRecorder()
	recheckHandler(w, req)
	return w
}

func beginAndStart() {
	postPatrol(beginHandler)
	postPatrol(startPatrolHandler)
}

// 步进巡检直到到达第一个点位（进入待记录状态）。
func stepUntilRecordPending(t *testing.T) {
	t.Helper()
	for i := 0; i < 200 && patrol.Phase == "巡检中"; i++ {
		postPatrol(stepPatrolHandler)
	}
	if patrol.Phase != "待记录" {
		t.Fatalf("应到达首个点位进入待记录状态，当前阶段: %s，提示: %s", patrol.Phase, patrol.Message)
	}
}

func TestMoveRight(t *testing.T) {
	resetPatrol()
	postMove("right")
	if robot.X != 23 || robot.Y != 19 || robot.Status != "移动" {
		t.Fatalf("正常移动结果错误: %+v", robot)
	}
}

func TestMoveOutOfBounds(t *testing.T) {
	resetPatrol()
	robot.X, robot.Y = 0, 0
	postMove("left")
	if robot.X != 0 || robot.Status != "受阻" {
		t.Fatalf("越界应停在原地并受阻: %+v", robot)
	}
}

func TestMoveIntoWall(t *testing.T) {
	resetPatrol()
	robot.X, robot.Y = 16, 15
	postMove("right")
	if robot.X != 16 || robot.Y != 15 || robot.Status != "受阻" {
		t.Fatalf("驶离道路应停在原地并受阻: %+v", robot)
	}
}

func TestInvalidDirection(t *testing.T) {
	resetPatrol()
	if w := postMove("upward"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法方向应返回 400，实际 %d", w.Code)
	}
}

func TestStop(t *testing.T) {
	resetPatrol()
	postMove("left")
	postPatrol(stopHandler)
	if robot.Status != "待机" {
		t.Fatalf("停止后应为待机，实际 %s", robot.Status)
	}
}

func TestBFSPath(t *testing.T) {
	start := gateCell
	goal := cell{X: patrolPoints[0].X, Y: patrolPoints[0].Y}
	path, ok := bfsPath(start, goal)
	if !ok {
		t.Fatal("应能找到沿园区道路通往巡检点的最短路径")
	}
	if path[0] != start || path[len(path)-1] != goal {
		t.Fatalf("路径起终点错误: %+v", path)
	}
	for i := 1; i < len(path); i++ {
		dx := path[i].X - path[i-1].X
		dy := path[i].Y - path[i-1].Y
		if abs(dx)+abs(dy) != 1 || isWall(path[i].X, path[i].Y) {
			t.Fatalf("路径必须逐格相邻且不能穿墙: %+v", path)
		}
	}
}

// 园区中央绿化活动区的大致网格区域不得成为巡检捷径。
func TestRouteAvoidsGreenZone(t *testing.T) {
	for _, point := range patrolPoints {
		path, ok := bfsPath(gateCell, cell{X: point.X, Y: point.Y})
		if !ok {
			t.Fatalf("园区主门到 %s 应有可行道路", point.Name)
		}
		for _, pos := range path {
			if pos.X >= 9 && pos.X <= 12 && pos.Y >= 11 && pos.Y <= 15 {
				t.Fatalf("通往 %s 的路线穿过绿化活动区: %+v", point.Name, path)
			}
		}
	}
}

// 东侧楼群所在区域不得被路网当作纵向道路。
func TestRouteAvoidsEastBlocks(t *testing.T) {
	forbidden := []cell{
		{X: 9, Y: 5}, {X: 9, Y: 6}, {X: 9, Y: 7}, {X: 9, Y: 8}, {X: 9, Y: 9},
	}
	for _, point := range forbidden {
		if roadCells[point] {
			t.Fatalf("东侧楼群区域被误设为道路: %+v", point)
		}
	}

	for _, target := range patrolPoints {
		path, ok := bfsPath(gateCell, cell{X: target.X, Y: target.Y})
		if !ok {
			t.Fatalf("园区主门到 %s 应有可行道路", target.Name)
		}
		for _, pos := range path {
			for _, blocked := range forbidden {
				if pos == blocked {
					t.Fatalf("通往 %s 的路线穿过东侧楼群: %+v", target.Name, path)
				}
			}
		}
	}
}

// 中央广场区域不得成为道路或巡检捷径。
func TestRouteAvoidsCentralPlaza(t *testing.T) {
	forbidden := []cell{
		{X: 5, Y: 9}, {X: 6, Y: 9}, {X: 7, Y: 9},
		{X: 5, Y: 10}, {X: 6, Y: 10}, {X: 7, Y: 10},
		{X: 5, Y: 11}, {X: 6, Y: 11}, {X: 7, Y: 11},
	}
	for _, point := range forbidden {
		if roadCells[point] {
			t.Fatalf("中央广场区域被误设为道路: %+v", point)
		}
	}

	for _, target := range patrolPoints {
		path, ok := bfsPath(gateCell, cell{X: target.X, Y: target.Y})
		if !ok {
			t.Fatalf("园区主门到 %s 应有可行道路", target.Name)
		}
		for _, pos := range path {
			for _, blocked := range forbidden {
				if pos == blocked {
					t.Fatalf("通往 %s 的路线穿过中央广场: %+v", target.Name, path)
				}
			}
		}
	}
}

func TestStartRequiresBegin(t *testing.T) {
	resetPatrol()
	postPatrol(startPatrolHandler)
	if patrol.Phase != "待命中" {
		t.Fatalf("未确认班次前不应出发，当前阶段: %s", patrol.Phase)
	}
}

func TestPatrolEntersGateFirst(t *testing.T) {
	resetPatrol()
	beginAndStart()
	postPatrol(stepPatrolHandler)
	if robot.X != gateCell.X || robot.Y != gateCell.Y {
		t.Fatalf("机器人应先进入园区主门，实际位置: %+v", robot)
	}
	if patrol.Steps != 1 || patrol.Points[0].Status != "巡查中" {
		t.Fatalf("入门后的点位状态错误: %+v", patrol.Points)
	}
}

func TestPatrolFlow(t *testing.T) {
	resetPatrol()
	beginAndStart()

	for i := 0; i < 500 && patrol.Phase != "巡检完成"; i++ {
		switch patrol.Phase {
		case "巡检中":
			postPatrol(stepPatrolHandler)
		case "待记录":
			if w := postRecord("正常"); w.Code != http.StatusOK {
				t.Fatalf("记录合法状态应成功，实际 %d", w.Code)
			}
		default:
			t.Fatalf("流程进入异常阶段: %s，提示: %s", patrol.Phase, patrol.Message)
			return
		}
	}
	if patrol.Phase != "巡检完成" {
		t.Fatalf("巡检应完成，当前阶段: %s，提示: %s", patrol.Phase, patrol.Message)
	}
	if patrol.Completed != len(patrolPoints) || patrol.Steps == 0 {
		t.Fatalf("巡检统计错误: %+v", patrol)
	}
	if len(patrol.Records) != len(patrolPoints) {
		t.Fatalf("台账记录数应为 3，实际 %d", len(patrol.Records))
	}
	wantOrder := []string{"消防通道（东区）", "设备间（北区）", "停车场出入口"}
	for i, want := range wantOrder {
		if patrol.Points[i].Name != want {
			t.Fatalf("巡检顺序应为消防通道→设备间→停车场，实际: %+v", patrol.Points)
		}
		if patrol.Points[i].Status != "已记录" || patrol.Points[i].Recorded != "正常" {
			t.Fatalf("点位 %s 未正确记录: %+v", want, patrol.Points[i])
		}
	}
}

func TestRecordValidation(t *testing.T) {
	resetPatrol()
	if w := postRecord("正常"); w.Code != http.StatusConflict {
		t.Fatalf("无待记录点位时应返回 409，实际 %d", w.Code)
	}

	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)
	if w := postRecord("人已离开"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法状态值应返回 400，实际 %d", w.Code)
	}
}

func TestStepBlockedWhileRecording(t *testing.T) {
	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)

	before := robot
	postPatrol(stepPatrolHandler)
	if robot.X != before.X || robot.Y != before.Y {
		t.Fatalf("待记录期间步进不应移动机器人")
	}
	if patrol.Phase != "待记录" {
		t.Fatalf("待记录期间步进不应推进流程，当前阶段: %s", patrol.Phase)
	}
}

func TestManualMoveLockedDuringPatrol(t *testing.T) {
	resetPatrol()
	beginAndStart()
	if w := postMove("up"); w.Code != http.StatusConflict {
		t.Fatalf("自动巡检时手动移动应返回 409，实际 %d", w.Code)
	}
}

func TestMap(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/map", nil)
	w := httptest.NewRecorder()
	mapHandler(w, req)
	var m mapResponse
	if err := json.NewDecoder(w.Body).Decode(&m); err != nil {
		t.Fatalf("地图返回不是合法 JSON: %v", err)
	}
	if m.Cols != mapCols || m.Rows != mapRows || len(m.Targets) != len(patrolPoints) {
		t.Fatalf("地图数据不符: %+v", m)
	}
	if m.Gate != gateCell || m.Start != startCell {
		t.Fatalf("主门或待命点不符: %+v", m)
	}
}

// 完成班次后台账应落盘，重启（重置内存）后仍可通过接口查询历史班次。
func TestShiftPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATROL_DATA_DIR", dir)

	resetPatrol()
	beginAndStart()
	for i := 0; i < 500 && patrol.Phase != "巡检完成"; i++ {
		switch patrol.Phase {
		case "巡检中":
			postPatrol(stepPatrolHandler)
		case "待记录":
			postRecord("正常")
		}
	}
	if patrol.Phase != "巡检完成" {
		t.Fatalf("班次应完成，当前阶段: %s", patrol.Phase)
	}

	content, err := os.ReadFile(filepath.Join(dir, "shifts.json"))
	if err != nil {
		t.Fatalf("班次档案应写入 shifts.json: %v", err)
	}
	var shifts []shiftArchive
	if err := json.Unmarshal(content, &shifts); err != nil {
		t.Fatalf("班次档案不是合法 JSON: %v", err)
	}
	if len(shifts) != 1 {
		t.Fatalf("应归档 1 次班次，实际 %d", len(shifts))
	}
	if shifts[0].Completed != len(patrolPoints) || shifts[0].Steps == 0 || shifts[0].FinishedAt == "" {
		t.Fatalf("班次档案字段不完整: %+v", shifts[0])
	}

	// 模拟重启：重置内存后历史班次仍可查询。
	resetPatrol()
	req := httptest.NewRequest(http.MethodGet, "/api/patrol/shifts", nil)
	w := httptest.NewRecorder()
	shiftsHandler(w, req)
	var resp struct {
		Shifts []shiftArchive `json:"shifts"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("历史班次接口返回不合法: %v", err)
	}
	if len(resp.Shifts) != 1 || resp.Shifts[0].Completed != len(patrolPoints) {
		t.Fatalf("重启后应能查到历史班次: %+v", resp.Shifts)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// 步进巡检直到进入指定阶段。
func stepUntilPhase(t *testing.T, target string) {
	t.Helper()
	for i := 0; i < 300 && patrol.Phase != target; i++ {
		if patrol.Phase != "巡检中" {
			break
		}
		postPatrol(stepPatrolHandler)
	}
	if patrol.Phase != target {
		t.Fatalf("应进入阶段 %s，当前阶段: %s，提示: %s", target, patrol.Phase, patrol.Message)
	}
}

// 记录异常后应自动开出处置中的工单。
func TestAnomalyCreatesOrder(t *testing.T) {
	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)

	if w := postRecord("告警"); w.Code != http.StatusOK {
		t.Fatalf("记录告警应成功，实际 %d", w.Code)
	}
	if len(patrol.Orders) != 1 {
		t.Fatalf("异常记录应自动开出 1 张工单，实际 %d", len(patrol.Orders))
	}
	order := patrol.Orders[0]
	if order.Status != "处置中" || order.Level != "告警" || order.PointID != "P001" {
		t.Fatalf("工单初始状态错误: %+v", order)
	}
	if order.ID != "W001" || order.CreatedStep != patrol.Steps {
		t.Fatalf("工单编号或开单步数错误: %+v", order)
	}
}

// 全闭环：异常开单 → 处置完成插队复检 → 复检通过销项 → 继续原路线直至完成。
func TestOrderClosedLoop(t *testing.T) {
	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)

	if w := postRecord("疑似异常"); w.Code != http.StatusOK {
		t.Fatalf("记录疑似异常应成功，实际 %d", w.Code)
	}

	// 机器人正前往第二个点位时，保安确认处置完成。
	if w := postResolve("W001"); w.Code != http.StatusOK {
		t.Fatalf("确认处置应成功，实际 %d: %s", w.Code, w.Body.String())
	}
	if patrol.Orders[0].Status != "待复检" {
		t.Fatalf("确认处置后工单应为待复检: %+v", patrol.Orders[0])
	}

	// 到达第二个点位正常记录，随后机器人应改道前往复检。
	stepUntilPhase(t, "待记录")
	if patrol.Points[1].Name != "设备间（北区）" {
		t.Fatalf("应先按原计划到达设备间: %+v", patrol.Points[1])
	}
	if w := postRecord("正常"); w.Code != http.StatusOK {
		t.Fatalf("记录正常应成功，实际 %d", w.Code)
	}
	stepUntilPhase(t, "待复检")
	if patrol.Message == "" || !strings.Contains(patrol.Message, "消防通道") {
		t.Fatalf("复检到达提示应指向异常点位，实际: %s", patrol.Message)
	}

	// 复检通过：工单销项，记录台账出现复检条目。
	if w := postRecheck("正常"); w.Code != http.StatusOK {
		t.Fatalf("复检通过应成功，实际 %d: %s", w.Code, w.Body.String())
	}
	if patrol.Orders[0].Status != "已销项" || patrol.Orders[0].ClosedStep != patrol.Steps {
		t.Fatalf("复检通过后应销项: %+v", patrol.Orders[0])
	}

	// 继续走完剩余路线（停车场出入口）。
	stepUntilPhase(t, "待记录")
	if patrol.Points[2].Name != "停车场出入口" {
		t.Fatalf("销项后应继续前往停车场出入口: %+v", patrol.Points[2])
	}
	if w := postRecord("正常"); w.Code != http.StatusOK {
		t.Fatalf("记录正常应成功，实际 %d", w.Code)
	}
	if patrol.Phase != "巡检完成" {
		t.Fatalf("全部销项后应完成班次，当前: %s", patrol.Phase)
	}
	recheckCount := 0
	for _, record := range patrol.Records {
		if record.Kind == "复检" {
			recheckCount++
		}
	}
	if recheckCount != 1 {
		t.Fatalf("台账应有 1 条复检记录，实际 %d", recheckCount)
	}
}

// 复检不通过：工单应重新进入处置，班次仍能继续完成。
func TestRecheckReopenOrder(t *testing.T) {
	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)

	postRecord("告警")
	postResolve("W001")
	stepUntilPhase(t, "待记录")
	postRecord("正常")
	stepUntilPhase(t, "待复检")

	if w := postRecheck("疑似异常"); w.Code != http.StatusOK {
		t.Fatalf("复检记录应成功，实际 %d", w.Code)
	}
	if patrol.Orders[0].Status != "处置中" {
		t.Fatalf("复检未通过应重新处置: %+v", patrol.Orders[0])
	}
	if patrol.Orders[0].Rounds != 1 {
		t.Fatalf("复检轮次应记为 1，实际 %d", patrol.Orders[0].Rounds)
	}

	// 剩余路线照常走完，班次完成但如实提示有未销项工单。
	stepUntilPhase(t, "待记录")
	if w := postRecord("正常"); w.Code != http.StatusOK {
		t.Fatalf("记录正常应成功，实际 %d", w.Code)
	}
	if patrol.Phase != "巡检完成" {
		t.Fatalf("有未销项工单也应完成班次，当前: %s", patrol.Phase)
	}
	if !strings.Contains(patrol.Message, "未销项") {
		t.Fatalf("完成提示应说明未销项数量，实际: %s", patrol.Message)
	}
}

// 巡检完成后确认处置，机器人应重新出发完成复检。
func TestResolveAfterCompletion(t *testing.T) {
	resetPatrol()
	beginAndStart()

	// 全程正常记录走完班次，但手工制造一张工单后再处置。
	stepUntilRecordPending(t)
	postRecord("告警")
	stepUntilPhase(t, "待记录")
	postRecord("正常")
	stepUntilPhase(t, "待记录")
	postRecord("正常")
	if patrol.Phase != "巡检完成" {
		t.Fatalf("应完成班次，当前: %s", patrol.Phase)
	}

	if w := postResolve("W001"); w.Code != http.StatusOK {
		t.Fatalf("完成后确认处置应成功，实际 %d: %s", w.Code, w.Body.String())
	}
	if patrol.Phase != "巡检中" {
		t.Fatalf("确认处置后机器人应重新出发，当前: %s", patrol.Phase)
	}
	stepUntilPhase(t, "待复检")
	if w := postRecheck("正常"); w.Code != http.StatusOK {
		t.Fatalf("复检通过应成功，实际 %d", w.Code)
	}
	if patrol.Orders[0].Status != "已销项" || patrol.Phase != "巡检完成" {
		t.Fatalf("复检后应销项并再次完成: %+v 阶段 %s", patrol.Orders[0], patrol.Phase)
	}
}

// 工单操作的状态校验：不存在的工单 404，重复确认 409，复检状态非法 400。
func TestOrderValidation(t *testing.T) {
	resetPatrol()
	beginAndStart()
	stepUntilRecordPending(t)
	postRecord("告警")

	if w := postResolve("W999"); w.Code != http.StatusNotFound {
		t.Fatalf("不存在工单应返回 404，实际 %d", w.Code)
	}
	if w := postResolve("W001"); w.Code != http.StatusOK {
		t.Fatalf("首次确认应成功，实际 %d", w.Code)
	}
	if w := postResolve("W001"); w.Code != http.StatusConflict {
		t.Fatalf("重复确认应返回 409，实际 %d", w.Code)
	}

	stepUntilPhase(t, "待记录")
	postRecord("正常")
	stepUntilPhase(t, "待复检")
	if w := postRecheck("人已离开"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法复核结果应返回 400，实际 %d", w.Code)
	}
	if w := postRecord("正常"); w.Code != http.StatusConflict {
		t.Fatalf("待复检阶段不允许普通点位记录，应返回 409，实际 %d", w.Code)
	}
	if w := postRecheck("正常"); w.Code != http.StatusOK {
		t.Fatalf("合法复核应成功，实际 %d", w.Code)
	}
}
