package main

import (
	"encoding/json"
	"testing"
)

// Lưu HTTP ngoài map (guardClientSave): game sửa file / tự gửi request không được tăng cấp, chỉ số, skill, đồ, tiền.
func seenSave(extra map[string]any) map[string]any {
	p := map[string]any{
		"server_seen": 1.0, "level": 50.0, "exp": 1000.0, "gold": 5000.0, "storage_gold": 0.0,
		"strength": 30.0, "dexterity": 20.0, "vitality": 20.0, "energy": 10.0, "potential_points": 5.0,
		"skill_points": 2.0, "skill_levels": map[string]any{"a": 10.0, "b": 5.0},
		"inventory": []any{map[string]any{"uid": "sword1", "mid": "0_0_1_1", "magic": []any{}, "rx": 0.0, "ry": 0.0, "rb": 0.0}},
	}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

func guardJSON(t *testing.T, old, in map[string]any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(old)
	b, _ := json.Marshal(in)
	var incoming map[string]any
	_ = json.Unmarshal(b, &incoming)
	return guardClientSave(raw, incoming)
}

func invUIDs(p map[string]any) []string {
	out := []string{}
	for _, it := range asList(p["inventory"]) {
		out = append(out, it.(map[string]any)["uid"].(string))
	}
	return out
}

func TestGuardDropsUnknownItem(t *testing.T) {
	in := seenSave(nil)
	in["inventory"] = []any{
		map[string]any{"uid": "sword1", "mid": "0_0_1_1"},
		map[string]any{"uid": "deadbeefdeadbeef", "mid": "0_0_1_1", "gold": 5.0, "magic": []any{}},
		map[string]any{"mid": "0_0_1_1"},
	}
	got := invUIDs(guardJSON(t, seenSave(nil), in))
	if len(got) != 1 || got[0] != "sword1" {
		t.Fatalf("món lạ / không uid phải bị bỏ, còn: %v", got)
	}
}

func TestGuardKeepsItemStatsFromServer(t *testing.T) {
	in := seenSave(nil)
	in["inventory"] = []any{map[string]any{"uid": "sword1", "mid": "0_0_1_1", "magic": []any{"x"}, "rx": 3.0}}
	got := asList(guardJSON(t, seenSave(nil), in)["inventory"])[0].(map[string]any)
	if len(asList(got["magic"])) != 0 || num(got["rx"]) != 3 {
		t.Fatalf("món đã có: giữ chỉ số bản đã lưu, nhận vị trí: %v", got)
	}
}

func TestGuardLevelExpFromServer(t *testing.T) {
	got := guardJSON(t, seenSave(nil), seenSave(map[string]any{"level": 200.0, "exp": 9e9}))
	if num(got["level"]) != 50 || num(got["exp"]) != 1000 {
		t.Fatalf("cấp / EXP phải giữ bản đã lưu: level=%v exp=%v", got["level"], got["exp"])
	}
}

func TestGuardStatsTotalNotIncrease(t *testing.T) {
	got := guardJSON(t, seenSave(nil), seenSave(map[string]any{"strength": 999.0}))
	if num(got["strength"]) != 30 {
		t.Fatalf("tổng chỉ số tăng phải trả bản cũ: strength=%v", got["strength"])
	}
	// Cộng điểm tiềm năng vào chỉ số (tổng giữ nguyên) thì nhận.
	got = guardJSON(t, seenSave(nil), seenSave(map[string]any{"strength": 35.0, "potential_points": 0.0}))
	if num(got["strength"]) != 35 || num(got["potential_points"]) != 0 {
		t.Fatalf("phân điểm tiềm năng phải nhận: %v / %v", got["strength"], got["potential_points"])
	}
}

func TestGuardSkillTotalNotIncrease(t *testing.T) {
	got := guardJSON(t, seenSave(nil), seenSave(map[string]any{"skill_levels": map[string]any{"a": 20.0, "b": 20.0}}))
	if sk := got["skill_levels"].(map[string]any); num(sk["a"]) != 10 || num(sk["b"]) != 5 {
		t.Fatalf("tổng skill tăng phải trả bản cũ: %v", sk)
	}
	got = guardJSON(t, seenSave(nil), seenSave(map[string]any{"skill_points": 0.0, "skill_levels": map[string]any{"a": 12.0, "b": 5.0}}))
	if sk := got["skill_levels"].(map[string]any); num(sk["a"]) != 12 || num(got["skill_points"]) != 0 {
		t.Fatalf("cộng điểm kỹ năng phải nhận: %v / %v", sk, got["skill_points"])
	}
}

func TestGuardTestAttribsFromServer(t *testing.T) {
	got := guardJSON(t, seenSave(nil), seenSave(map[string]any{"test_attribs": map[string]any{"steallife_p": 100.0}}))
	if _, ok := got["test_attribs"]; ok {
		t.Fatalf("test_attribs không được thêm qua lưu HTTP: %v", got["test_attribs"])
	}
}

func TestGuardGoldNotIncrease(t *testing.T) {
	got := guardJSON(t, seenSave(nil), seenSave(map[string]any{"gold": 999999.0}))
	if num(got["gold"]) != 5000 {
		t.Fatalf("tiền tăng phải trả bản cũ: %v", got["gold"])
	}
}

// Thịt Sơn Trang (farm_meat) chỉ game server ghi: lưu HTTP không tự tăng, không tự thêm được.
func TestGuardFarmMeat(t *testing.T) {
	old := seenSave(map[string]any{"farm_meat": map[string]any{"produce_pork": 2.0}})
	out := guardJSON(t, old, seenSave(map[string]any{"farm_meat": map[string]any{"produce_pork": 999.0}}))
	if got := num(out["farm_meat"].(map[string]any)["produce_pork"]); got != 2 {
		t.Fatalf("farm_meat = %v, muốn 2", got)
	}
	out = guardJSON(t, seenSave(nil), seenSave(map[string]any{"farm_meat": map[string]any{"produce_pork": 999.0}}))
	if _, ok := out["farm_meat"]; ok {
		t.Fatal("game không được tự thêm farm_meat")
	}
}
