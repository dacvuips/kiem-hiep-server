package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// POST /internal/game/gm-sanction {account_id, action: ban|mute|unmute, minutes, reason, by} — GM trong game (game server đã kiểm
// tài khoản GM) khoá nick / cấm chat người chơi. Ghi thẳng vào accounts như web Admin, nên lần đăng nhập sau và web Admin đều thấy;
// ghi admin_audit (admin_id NULL, detail.gm = tên GM). Ban còn thu hồi phiên đăng nhập (đăng xuất mọi nơi).
func (s *server) handleInternalGmSanction(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	var req struct {
		AccountID int64  `json:"account_id"`
		Action    string `json:"action"`
		Minutes   int64  `json:"minutes"`
		Reason    string `json:"reason"`
		By        string `json:"by"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.AccountID <= 0 {
		return errBadRequest
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "GM trong game"
	}
	if len(reason) > 200 {
		reason = reason[:200]
	}
	by := req.By
	if len(by) > 64 {
		by = by[:64]
	}
	ctx := r.Context()
	until := time.Now().Add(time.Duration(req.Minutes) * time.Minute)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var tag interface{ RowsAffected() int64 }
	switch req.Action {
	case "ban":
		if req.Minutes <= 0 || req.Minutes > 60*24*365*10 {
			return errBadRequest
		}
		t, err := tx.Exec(ctx, `UPDATE accounts SET status='banned', banned_until=$2, ban_reason=$3 WHERE id=$1`, req.AccountID, until, reason)
		if err != nil {
			return err
		}
		tag = t
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL`, req.AccountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET password_changed_at=now() WHERE id=$1`, req.AccountID); err != nil {
			return err
		}
	case "mute":
		if req.Minutes <= 0 || req.Minutes > 60*24*365 {
			return errBadRequest
		}
		t, err := tx.Exec(ctx, `UPDATE accounts SET muted_until=$2 WHERE id=$1`, req.AccountID, until)
		if err != nil {
			return err
		}
		tag = t
	case "unmute":
		t, err := tx.Exec(ctx, `UPDATE accounts SET muted_until=NULL WHERE id=$1`, req.AccountID)
		if err != nil {
			return err
		}
		tag = t
	default:
		return errBadRequest
	}
	if tag.RowsAffected() == 0 {
		return errNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.audit(ctx, r, 0, "account."+req.Action, "account", strconv.FormatInt(req.AccountID, 10), reason,
		map[string]any{"gm": by, "minutes": req.Minutes, "source": "game"})
	log.Printf("GM %s: %s tài khoản %d (%d phút) — %s", by, req.Action, req.AccountID, req.Minutes, reason)
	resp := map[string]any{"ok": true}
	if req.Action != "unmute" {
		resp["until"] = until.UTC().Format(time.RFC3339)
	}
	return writeJSON(w, http.StatusOK, resp)
}
