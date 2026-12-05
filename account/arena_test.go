package main

import (
	"encoding/json"
	"testing"
)

// Dữ liệu arena server (net/server/arena_server.gd _report/_public_room) gửi lên: sect_id là mã phái dạng chữ.
// Trước đây SectID kiểu int -> giải mã lỗi -> 400 -> /v1/arena không bao giờ có phòng, người khác không thấy phòng.
func TestArenaStateDecodesGamePayload(t *testing.T) {
	raw := `{"server_id": 1, "host": "api.example", "port": 7797, "ws_url": "wss://api.example/ws/arena", "open": true,
		"rooms": [{"id": "123456", "mode": 4, "team_size": 1, "brawl_type": "solo", "map_id": 319, "target_kills": 20,
			"host": "Hỏa Nhẫn", "level": 120, "sect_name": "Hoa Sơn", "locked": false, "state": "waiting",
			"fighters": ["Hỏa Nhẫn"], "team_a": [{"cid": 123456789, "name": "Hỏa Nhẫn", "level": 120, "sect_id": "hoa_son",
				"sect_name": "Hoa Sơn", "ready": false, "is_host": true}], "team_b": [], "spectators": 0, "left": 0, "winner": ""}]}`
	var st arenaState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		t.Fatalf("giải mã trạng thái đấu trường lỗi: %v", err)
	}
	if len(st.Rooms) != 1 || len(st.Rooms[0].TeamA) != 1 || st.Rooms[0].TeamA[0].SectID != "hoa_son" {
		t.Fatalf("sai dữ liệu phòng: %+v", st.Rooms)
	}
}
