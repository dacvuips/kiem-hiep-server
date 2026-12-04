package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Chiến trường Tống Kim: tiến trình game server riêng (GAME_BATTLE=1) đẩy trạng thái trận lên đây vài giây 1 lần
// (POST /internal/game/battle); game đọc qua GET /v1/battle để hiện số người mỗi phe / giai đoạn / địa chỉ vào trận
// TRƯỚC khi kết nối. Trạng thái giữ trong Redis có TTL (hoặc memory fallback).
const battleStaleAfter = 15 * time.Second

type battleState struct {
	ServerID   int    `json:"server_id"`
	MapID      int    `json:"map_id"`
	MapName    string `json:"map_name"`
	Phase      string `json:"phase"`       // signup | fight | ended
	PhaseLeft  int    `json:"phase_left"`  // giây còn lại của giai đoạn hiện tại
	Song       int    `json:"song"`        // số người phe Tống
	Jin        int    `json:"jin"`         // số người phe Kim
	SongPoints int    `json:"song_points"` // điểm tích luỹ phe Tống
	JinPoints  int    `json:"jin_points"`
	Balance    int    `json:"balance"` // chênh lệch tối đa: phe đông hơn đối phương >= balance thì không vào được
	SideCap    int    `json:"side_cap"`
	MinLevel   int    `json:"min_level"`
	Winner     string `json:"winner"` // trận vừa xong: song | jin | ""
	Host       string `json:"host"`   // địa chỉ battle server (ENet / WebSocket)
	Port       int    `json:"port"`
	WSURL      string `json:"ws_url"`
	Open       bool   `json:"open"` // false = battle server không báo về (tắt / mất kết nối)
	// Lúc nhận lần báo gần nhất — xuất JSON để bản lưu Redis giữ được (trước đây trường không xuất nên đọc từ Redis
	// luôn là 0 -> đếm ngược ở game luôn 00:00).
	ReceivedAt time.Time `json:"received_at"`
	// character_id -> phe ("song" | "jin") của mọi người đã báo danh trận đang diễn ra, kể cả người đã thoát ra (phiên giữ tới
	// khi mở trận mới). Chỉ battle server gửi lên; GET /v1/battle KHÔNG trả cả bảng, chỉ trả my_side của nhân vật hỏi.
	Members map[string]string `json:"members,omitempty"`
	// Phe của nhân vật hỏi (?character_id=) nếu đã có phiên trong trận này -> game hiện "Vào lại phe X".
	MySide string `json:"my_side,omitempty"`
}

// Tống Kim truyền thống: MỖI máy chủ chỉ 1 chiến trường, mọi người chơi vào cùng 1 trận. Battle server đang báo về (chưa quá
// battleStaleAfter) "giữ chỗ" máy chủ đó; 1 battle server KHÁC (địa chỉ khác — VD tiến trình thử quên tắt) báo cùng server_id bị
// từ chối, không ghi đè. Trước đây 2 tiến trình thay nhau ghi đè mỗi 3 giây -> người chơi bấm vào lúc khác nhau bị đưa
// sang 2 trận khác nhau, không gặp nhau.
func (st battleState) addr() string {
	return fmt.Sprintf("%s:%d|%s", st.Host, st.Port, st.WSURL)
}

// Trạng thái chiến trường còn hiệu lực của máy chủ serverID (Redis trước, rồi bộ nhớ).
func (s *server) currentBattle(r *http.Request, serverID int) (battleState, bool) {
	var st battleState
	if s.redis != nil {
		if val, err := s.redis.Get(r.Context(), fmt.Sprintf("game:battle:%d", serverID)); err == nil && val != "" {
			if err := json.Unmarshal([]byte(val), &st); err == nil && time.Since(st.ReceivedAt) <= battleStaleAfter {
				return st, true
			}
		}
	}
	battleStates.Lock()
	cached, ok := battleStates.m[serverID]
	battleStates.Unlock()
	if ok && time.Since(cached.ReceivedAt) <= battleStaleAfter {
		return cached, true
	}
	return battleState{}, false
}

var battleStates = struct {
	sync.Mutex
	m map[int]battleState
}{m: map[int]battleState{}}

// POST /internal/game/battle — battle server báo trạng thái.
func (s *server) handleInternalBattle(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	var st battleState
	if err := readLargeJSON(r, &st); err != nil {
		return err
	}
	if st.ServerID <= 0 {
		return errBadRequest
	}
	if cur, ok := s.currentBattle(r, st.ServerID); ok && cur.addr() != st.addr() {
		return writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "battle_taken",
			"message": fmt.Sprintf("Máy chủ %d đã có chiến trường khác (%s) — mỗi máy chủ chỉ 1 chiến trường Tống Kim", st.ServerID, cur.addr())})
	}
	st.ReceivedAt = time.Now()
	battleStates.Lock()
	battleStates.m[st.ServerID] = st
	battleStates.Unlock()

	// Lưu vào Redis cache (TTL 20s)
	if s.redis != nil {
		if raw, err := json.Marshal(st); err == nil {
			_ = s.redis.Set(r.Context(), fmt.Sprintf("game:battle:%d", st.ServerID), string(raw), 20*time.Second)
		}
	}

	return writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// GET /v1/battle?server_id=N
func (s *server) handleBattle(w http.ResponseWriter, r *http.Request) error {
	acc, err := s.requireAccount(r)
	if err != nil {
		return err
	}
	serverID, err := strconv.Atoi(r.URL.Query().Get("server_id"))
	if err != nil || serverID <= 0 {
		return errBadRequest
	}

	st, found := s.currentBattle(r, serverID)
	if !found {
		return writeJSON(w, http.StatusOK, battleState{ServerID: serverID, Open: false})
	}

	// Trừ phần thời gian đã trôi kể từ lần báo gần nhất để đếm ngược ở game không bị "đứng" giữa 2 lần báo.
	st.PhaseLeft = max(0, st.PhaseLeft-int(time.Since(st.ReceivedAt).Seconds()))
	st.Open = true
	if cid := r.URL.Query().Get("character_id"); cid != "" && st.Members[cid] != "" && s.ownsCharacter(r, acc.ID, cid) {
		st.MySide = st.Members[cid]
	}
	st.Members = nil
	return writeJSON(w, http.StatusOK, st)
}

// Nhân vật characterID (chuỗi số) thuộc tài khoản accountID — chỉ trả phe trong trận cho đúng chủ nhân vật.
func (s *server) ownsCharacter(r *http.Request, accountID int64, characterID string) bool {
	id, err := strconv.ParseInt(characterID, 10, 64)
	if err != nil || s.db == nil {
		return false
	}
	var one int
	err = s.db.QueryRow(r.Context(), `SELECT 1 FROM characters WHERE id=$1 AND account_id=$2 AND deleted_at IS NULL`, id, accountID).Scan(&one)
	return err == nil
}
