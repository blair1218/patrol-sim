package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 每个用例前重置机器人状态，避免互相影响。
func resetRobot() {
	robot = robotResponse{X: 1, Y: 1, Facing: "上", Status: "待机"}
}

// postMove 是发送移动指令的测试辅助函数。
func postMove(dir string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"dir": dir})
	req := httptest.NewRequest(http.MethodPost, "/api/robot/move", bytes.NewReader(body))
	w := httptest.NewRecorder()
	moveHandler(w, req)
	return w
}

// 正常移动：向右应 x+1，状态为移动。
func TestMoveRight(t *testing.T) {
	resetRobot()
	postMove("right")
	if robot.X != 2 || robot.Y != 1 {
		t.Fatalf("期望位置 (2,1)，实际 (%d,%d)", robot.X, robot.Y)
	}
	if robot.Status != "移动" {
		t.Fatalf("期望状态 移动，实际 %s", robot.Status)
	}
}

// 越界拦截：一路向左到 x=0，再左应停在原地且状态受阻。
func TestMoveOutOfBounds(t *testing.T) {
	resetRobot()
	postMove("left")  // x:1->0
	postMove("left")  // 越界
	if robot.X != 0 {
		t.Fatalf("越界后应停在 x=0，实际 x=%d", robot.X)
	}
	if robot.Status != "受阻" {
		t.Fatalf("期望状态 受阻，实际 %s", robot.Status)
	}
}

// 撞墙拦截：(2,1) 向右会撞 (3,1) 墙，应受阻且位置不变。
func TestMoveIntoWall(t *testing.T) {
	resetRobot()
	postMove("right") // (1,1)->(2,1)
	postMove("right") // 撞 (3,1) 墙
	if robot.X != 2 || robot.Y != 1 {
		t.Fatalf("撞墙后应停在 (2,1)，实际 (%d,%d)", robot.X, robot.Y)
	}
	if robot.Status != "受阻" {
		t.Fatalf("期望状态 受阻，实际 %s", robot.Status)
	}
}

// 非法指令：返回 400。
func TestInvalidDirection(t *testing.T) {
	resetRobot()
	w := postMove("upward")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法方向应返回 400，实际 %d", w.Code)
	}
}

// 停止：状态应回到待机。
func TestStop(t *testing.T) {
	resetRobot()
	postMove("down")
	req := httptest.NewRequest(http.MethodPost, "/api/robot/stop", nil)
	w := httptest.NewRecorder()
	stopHandler(w, req)
	if robot.Status != "待机" {
		t.Fatalf("停止后应为 待机，实际 %s", robot.Status)
	}
}

// 地图接口：返回的墙和巡检点数量应与约定一致。
func TestMap(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/map", nil)
	w := httptest.NewRecorder()
	mapHandler(w, req)
	var m mapResponse
	if err := json.NewDecoder(w.Body).Decode(&m); err != nil {
		t.Fatalf("地图返回不是合法 JSON: %v", err)
	}
	if m.Cols != mapCols || m.Rows != mapRows {
		t.Fatalf("地图尺寸不符: %+v", m)
	}
	if len(m.Walls) == 0 || len(m.Targets) == 0 {
		t.Fatalf("地图应包含墙和巡检点: %+v", m)
	}
}
