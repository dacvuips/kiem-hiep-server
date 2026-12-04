package main

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// Bảng "Chiến trường vô song mãnh tướng" (Quân Nhu Quan Tống Kim, gốc songjin_shophead.lua wushuangmengjiang): điểm tích lũy
// Tống Kim nhận trong TUẦN (thứ Hai 00:00 giờ Việt Nam). Game server ghi vào hồ sơ nhân vật khoá songjin_week
// {w: tuần, p: điểm tuần w, pw: tuần trước, pp: điểm tuần pw, ...} (SongjinExchange trong game) — số tuần tính y hệt songjinWeek.
// Top 3 tuần trước nhận thưởng EXP ở Quân Nhu Quan (game server hỏi /internal/game/songjin_top).
const songjinTopN = 10

// Số thứ tự tuần, khớp SongjinExchange.week_of: floor((unix + 7h + 3 ngày) / 7 ngày) — epoch là thứ Năm, +3 ngày = tuần bắt đầu thứ Hai.
func songjinWeek(t time.Time) int64 {
	return (t.Unix() + 7*3600 + 3*86400) / (7 * 86400)
}

type songjinTopEntry struct {
	CharacterID int64  `json:"character_id"`
	Name        string `json:"name"`
	SectID      string `json:"sect_id"`
	Gender      int    `json:"gender"`
	Level       int    `json:"level"`
	Points      int64  `json:"points"`
}

const songjinTopQuery = `WITH c AS (
	SELECT id, name, sect_id, gender, level,
		CASE WHEN jsonb_typeof(data->'songjin_week') = 'object' THEN data->'songjin_week' ELSE '{}'::jsonb END AS sw
	FROM characters WHERE server_id = $1 AND deleted_at IS NULL
), p AS (
	SELECT id, name, sect_id, gender, level,
		CASE WHEN jsonb_typeof(sw->'w') = 'number' AND (sw->>'w')::numeric = $2 AND jsonb_typeof(sw->'p') = 'number'
				THEN (sw->>'p')::numeric
			WHEN jsonb_typeof(sw->'pw') = 'number' AND (sw->>'pw')::numeric = $2 AND jsonb_typeof(sw->'pp') = 'number'
				THEN (sw->>'pp')::numeric
			ELSE 0 END::bigint AS pts
	FROM c
)
SELECT id, name, sect_id, gender, level, pts FROM p WHERE pts > 0 ORDER BY pts DESC, level DESC, id LIMIT $3`

// Top `limit` điểm Tống Kim của tuần `week` trên máy chủ.
func (s *server) songjinTop(ctx context.Context, serverID int, week int64, limit int) ([]songjinTopEntry, error) {
	rows, err := s.db.Query(ctx, songjinTopQuery, serverID, week, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []songjinTopEntry{}
	for rows.Next() {
		var e songjinTopEntry
		if err := rows.Scan(&e.CharacterID, &e.Name, &e.SectID, &e.Gender, &e.Level, &e.Points); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Tuần này + tuần trước (hiển thị bảng xếp hạng, game server xét thưởng top 3 tuần trước).
func (s *server) songjinBoards(ctx context.Context, serverID int, now time.Time) (this, last []songjinTopEntry, err error) {
	w := songjinWeek(now)
	if this, err = s.songjinTop(ctx, serverID, w, songjinTopN); err != nil {
		return nil, nil, err
	}
	if last, err = s.songjinTop(ctx, serverID, w-1, songjinTopN); err != nil {
		return nil, nil, err
	}
	return this, last, nil
}

// GET /internal/game/songjin_top?server_id=N -> {week, this_week: [...], last_week: [...]} (có character_id — chỉ game server).
func (s *server) handleInternalSongjinTop(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	sid, err := strconv.Atoi(r.URL.Query().Get("server_id"))
	if err != nil || sid <= 0 {
		return errBadRequest
	}
	now := time.Now()
	this, last, err := s.songjinBoards(r.Context(), sid, now)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"week": songjinWeek(now), "this_week": this, "last_week": last})
}
