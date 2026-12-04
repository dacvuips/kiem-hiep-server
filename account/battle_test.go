package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Mỗi máy chủ chỉ 1 chiến trường Tống Kim: battle server thứ 2 (địa chỉ khác) báo cùng server_id bị từ chối, không ghi đè.
func TestBattleOneServerPerWorld(t *testing.T) {
	s := &server{}
	s.cfg.GameServiceKey = "k"
	defer func() { battleStates.Lock(); delete(battleStates.m, 98); battleStates.Unlock() }()
	report := func(port string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/internal/game/battle",
			strings.NewReader(`{"server_id":98,"host":"127.0.0.1","port":`+port+`,"phase":"signup","phase_left":600}`))
		r.Header.Set("X-Service-Key", "k")
		if err := s.handleInternalBattle(w, r); err != nil {
			t.Fatal(err)
		}
		return w.Code
	}
	if c := report("7787"); c != 200 {
		t.Fatalf("battle server đầu phải nhận: %d", c)
	}
	if c := report("7957"); c != 409 {
		t.Fatalf("battle server thứ 2 phải bị từ chối: %d", c)
	}
	if c := report("7787"); c != 200 {
		t.Fatalf("battle server đang giữ chỗ báo tiếp phải nhận: %d", c)
	}
	battleStates.Lock()
	port := battleStates.m[98].Port
	battleStates.Unlock()
	if port != 7787 {
		t.Fatalf("trạng thái phải là của battle server đầu: %d", port)
	}
}
