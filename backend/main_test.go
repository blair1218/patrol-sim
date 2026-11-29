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

func postDelivery(handler http.HandlerFunc, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	w := httptest.NewRecorder()
	handler(w, req)
	return w
}

func TestMoveRight(t *testing.T) {
	resetDelivery()
	postMove("right")
	if robot.X != 23 || robot.Y != 19 || robot.Status != "移动" {
		t.Fatalf("正常移动结果错误: %+v", robot)
	}
}

func TestMoveOutOfBounds(t *testing.T) {
	resetDelivery()
	robot.X, robot.Y = 0, 0
	postMove("left")
	if robot.X != 0 || robot.Status != "受阻" {
		t.Fatalf("越界应停在原地并受阻: %+v", robot)
	}
}

func TestMoveIntoWall(t *testing.T) {
	resetDelivery()
	robot.X, robot.Y = 16, 15
	postMove("right")
	if robot.X != 16 || robot.Y != 15 || robot.Status != "受阻" {
		t.Fatalf("驶离道路应停在原地并受阻: %+v", robot)
	}
}

func TestInvalidDirection(t *testing.T) {
	resetDelivery()
	if w := postMove("upward"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法方向应返回 400，实际 %d", w.Code)
	}
}

func TestStop(t *testing.T) {
	resetDelivery()
	postMove("left")
	postDelivery(stopHandler, "/api/robot/stop")
	if robot.Status != "待机" {
		t.Fatalf("停止后应为待机，实际 %s", robot.Status)
	}
}

func TestBFSPath(t *testing.T) {
	start := gateCell
	goal := cell{X: dorms[0].X, Y: dorms[0].Y}
	path, ok := bfsPath(start, goal)
	if !ok {
		t.Fatal("应能找到沿校园道路通往宿舍的最短路径")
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

// 行健运动场的大致网格区域不得成为配送捷径。
func TestRouteAvoidsSportsField(t *testing.T) {
	for _, dorm := range dorms {
		path, ok := bfsPath(gateCell, cell{X: dorm.X, Y: dorm.Y})
		if !ok {
			t.Fatalf("校门到 %s 应有可行道路", dorm.Name)
		}
		for _, point := range path {
			if point.X >= 9 && point.X <= 12 && point.Y >= 11 && point.Y <= 15 {
				t.Fatalf("通往 %s 的路线穿过运动场: %+v", dorm.Name, path)
			}
		}
	}
}

// 海智、海信所在楼群西侧不得被路网当作纵向道路。
func TestRouteAvoidsHaizhiHaixin(t *testing.T) {
	forbidden := []cell{
		{X: 9, Y: 5}, {X: 9, Y: 6}, {X: 9, Y: 7}, {X: 9, Y: 8}, {X: 9, Y: 9},
	}
	for _, point := range forbidden {
		if roadCells[point] {
			t.Fatalf("海智、海信楼群区域被误设为道路: %+v", point)
		}
	}

	for _, dorm := range dorms {
		path, ok := bfsPath(gateCell, cell{X: dorm.X, Y: dorm.Y})
		if !ok {
			t.Fatalf("校门到 %s 应有可行道路", dorm.Name)
		}
		for _, point := range path {
			for _, blocked := range forbidden {
				if point == blocked {
					t.Fatalf("通往 %s 的路线穿过海智、海信楼群: %+v", dorm.Name, path)
				}
			}
		}
	}
}

// 海和楼圆形商业中心不得成为道路或配送捷径。
func TestRouteAvoidsHaiheBuilding(t *testing.T) {
	forbidden := []cell{
		{X: 5, Y: 9}, {X: 6, Y: 9}, {X: 7, Y: 9},
		{X: 5, Y: 10}, {X: 6, Y: 10}, {X: 7, Y: 10},
		{X: 5, Y: 11}, {X: 6, Y: 11}, {X: 7, Y: 11},
	}
	for _, point := range forbidden {
		if roadCells[point] {
			t.Fatalf("海和楼区域被误设为道路: %+v", point)
		}
	}

	for _, dorm := range dorms {
		path, ok := bfsPath(gateCell, cell{X: dorm.X, Y: dorm.Y})
		if !ok {
			t.Fatalf("校门到 %s 应有可行道路", dorm.Name)
		}
		for _, point := range path {
			for _, blocked := range forbidden {
				if point == blocked {
					t.Fatalf("通往 %s 的路线穿过海和楼: %+v", dorm.Name, path)
				}
			}
		}
	}
}

func TestDeliveryEntersGateFirst(t *testing.T) {
	resetDelivery()
	postDelivery(arriveHandler, "/api/delivery/arrive")
	postDelivery(startDeliveryHandler, "/api/delivery/start")
	postDelivery(stepDeliveryHandler, "/api/delivery/step")
	if robot.X != gateCell.X || robot.Y != gateCell.Y {
		t.Fatalf("机器人应先进入校门，实际位置: %+v", robot)
	}
	if delivery.Steps != 1 || delivery.Orders[0].Status != "配送中" {
		t.Fatalf("入门后的订单状态错误: %+v", delivery)
	}
}

func TestDeliveryFlow(t *testing.T) {
	resetDelivery()
	postDelivery(arriveHandler, "/api/delivery/arrive")
	postDelivery(startDeliveryHandler, "/api/delivery/start")

	for i := 0; i < 200 && delivery.Phase == "配送中"; i++ {
		postDelivery(stepDeliveryHandler, "/api/delivery/step")
	}
	if delivery.Phase != "已完成" {
		t.Fatalf("配送应完成，当前阶段: %s，提示: %s", delivery.Phase, delivery.Message)
	}
	if delivery.Completed != len(dorms) || delivery.Steps == 0 {
		t.Fatalf("配送统计错误: %+v", delivery)
	}
	for _, order := range delivery.Orders {
		if order.Status != "已送达" {
			t.Fatalf("订单 %s 未送达: %s", order.ID, order.Status)
		}
	}
	wantOrder := []string{"海富宿舍", "海强宿舍", "海德宿舍"}
	for i, want := range wantOrder {
		if delivery.Orders[i].Dorm != want {
			t.Fatalf("配送顺序应为富→强→德，实际: %+v", delivery.Orders)
		}
	}
}

func TestManualMoveLockedDuringDelivery(t *testing.T) {
	resetDelivery()
	postDelivery(arriveHandler, "/api/delivery/arrive")
	postDelivery(startDeliveryHandler, "/api/delivery/start")
	if w := postMove("up"); w.Code != http.StatusConflict {
		t.Fatalf("自动配送时手动移动应返回 409，实际 %d", w.Code)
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
	if m.Cols != mapCols || m.Rows != mapRows || len(m.Targets) != len(dorms) {
		t.Fatalf("地图数据不符: %+v", m)
	}
	if m.Gate != gateCell || m.Start != startCell {
		t.Fatalf("接驳点或待命点不符: %+v", m)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
