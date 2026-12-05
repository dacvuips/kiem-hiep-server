package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Nhật ký GM trong game: GM xoá / tháo đồ, trừ tiền (lượng, tiền rương, xu, KNB) của người chơi qua cửa sổ "Xem Tài Khoản".
// Ghi vào account_gm_logs — bảng RIÊNG gắn theo tài khoản bị thao tác (account_id + nhân vật), không gộp với nhật ký admin;
// CHỈ THÊM (trigger chặn sửa/xoá), giữ vĩnh viễn. GM trong game (trang "Nhật ký GM") và web Admin (chi tiết tài khoản) đều đọc
// theo tài khoản. Game server ghi nhật ký TRƯỚC khi sửa hồ sơ: ghi không được thì không làm (không thao tác nào mất dấu vết).

type gmLogEntry struct {
	ID            int64          `json:"id"`
	CharacterID   int64          `json:"character_id"`
	CharacterName string         `json:"character_name"`
	Action        string         `json:"action"`
	Reason        string         `json:"reason"`
	GM            string         `json:"gm"`
	GMAccountID   int64          `json:"gm_account_id"`
	Detail        map[string]any `json:"detail"`
	CreatedAt     time.Time      `json:"created_at"`
}

// POST /internal/game/gm-log {account_id, character_id, character_name, action, reason, gm, gm_account_id, detail}
func (s *server) handleInternalGmLog(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	var req struct {
		AccountID     int64          `json:"account_id"`
		CharacterID   int64          `json:"character_id"`
		CharacterName string         `json:"character_name"`
		Action        string         `json:"action"`
		Reason        string         `json:"reason"`
		GM            string         `json:"gm"`
		GMAccountID   int64          `json:"gm_account_id"`
		Detail        map[string]any `json:"detail"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	act := strings.TrimSpace(req.Action)
	if req.AccountID <= 0 || req.CharacterID <= 0 || act == "" || len(act) > 40 {
		return errBadRequest
	}
	if req.Detail == nil {
		req.Detail = map[string]any{}
	}
	d, err := json.Marshal(req.Detail)
	if err != nil || len(d) > 64<<10 {
		return errBadRequest
	}
	reason := clip(strings.TrimSpace(req.Reason), 200)
	if reason == "" {
		reason = "GM trong game"
	}
	var id int64
	if err := s.db.QueryRow(r.Context(), `INSERT INTO account_gm_logs(account_id, character_id, character_name, action, reason,
		gm_name, gm_account_id, detail, ip) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		req.AccountID, req.CharacterID, clip(req.CharacterName, 64), act, reason, clip(req.GM, 64), req.GMAccountID, d,
		clientIP(r, s.cfg.TrustProxy)).Scan(&id); err != nil {
		return err // không ghi được nhật ký -> game server không được làm thao tác
	}
	return writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// GET /internal/game/gm-log?account_id=&limit= — nhật ký GM của tài khoản (mọi nhân vật), mới nhất trước.
func (s *server) handleInternalGmLogList(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	q := r.URL.Query()
	accountID, err := strconv.ParseInt(q.Get("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		return errBadRequest
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	logs, err := s.gmLogs(r.Context(), accountID, limit)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

// gmLogs: nhật ký GM của 1 tài khoản, mới nhất trước (limit 1..500, mặc định 100).
func (s *server) gmLogs(ctx context.Context, accountID int64, limit int) ([]gmLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(ctx, `SELECT id, character_id, character_name, action, reason, gm_name, gm_account_id, detail, created_at
		FROM account_gm_logs WHERE account_id = $1 ORDER BY id DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []gmLogEntry{}
	for rows.Next() {
		var e gmLogEntry
		if err := rows.Scan(&e.ID, &e.CharacterID, &e.CharacterName, &e.Action, &e.Reason, &e.GM, &e.GMAccountID, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// không cắt giữa ký tự UTF-8
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
