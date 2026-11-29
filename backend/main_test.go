package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
