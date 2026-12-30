package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

// Bảng GM trong game tra nhân vật KHÔNG online (CHỈ XEM): game server chỉ giữ hồ sơ của người đang kết nối, nên hỏi bản đã lưu ở đây.
// Sửa nhân vật offline vẫn làm ở web Admin.

type gmCharacter struct {
	ID          int64           `json:"id"`
	AccountID   int64           `json:"account_id"`
	Name        string          `json:"name"`
	Level       int             `json:"level"`
	SectID      string          `json:"sect_id"`
	SavedAgoSec int64           `json:"saved_ago_sec"`
	Online      bool            `json:"online"` // đang online ở tiến trình game khác (Tống Kim, đấu trường...)
	Xu          int64           `json:"xu"`     // ví tài khoản — như lúc vào map
	Data        json.RawMessage `json:"data"`
}

// GET /internal/game/gm-character?server_id=N&q=<ID nhân vật | đúng tên> -> {character: {...} | null}
func (s *server) handleInternalGmCharacter(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	serverID, err := strconv.Atoi(r.URL.Query().Get("server_id"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if err != nil || q == "" || len(q) > 128 {
		return errBadRequest
	}
	id, key := gmQuery(q)
	var c gmCharacter
	err = s.db.QueryRow(r.Context(), `SELECT c.id, c.account_id, c.name, c.level, c.sect_id,
		extract(epoch FROM now() - c.updated_at)::bigint, coalesce(c.online_at > now() - $4::interval, false),
		coalesce(w.xu, 0), c.data
		FROM characters c LEFT JOIN wallets w ON w.account_id=c.account_id
		WHERE c.server_id=$1 AND c.deleted_at IS NULL AND (c.id=$2 OR c.name_key=$3)
		ORDER BY (c.id=$2) DESC LIMIT 1`, serverID, id, key, onlineWindow).
		Scan(&c.ID, &c.AccountID, &c.Name, &c.Level, &c.SectID, &c.SavedAgoSec, &c.Online, &c.Xu, &c.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return writeJSON(w, http.StatusOK, map[string]any{"character": nil})
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"character": c})
}

const gmCharacterListMax = 200

// GET /internal/game/gm-characters?server_id=N&q= -> {characters: [{id, name, level, sect_id, saved_ago_sec, online}], total}
// Bộ lọc Offline / Tất cả của bảng GM: nhân vật đã lưu trên máy chủ (mới lưu trước, tối đa 200); q rỗng = mọi nhân vật.
func (s *server) handleInternalGmCharacterList(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	serverID, err := strconv.Atoi(r.URL.Query().Get("server_id"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if err != nil || len(q) > 128 {
		return errBadRequest
	}
	id, key := gmQuery(q)
	where := `server_id=$1 AND deleted_at IS NULL AND ($3='' OR id=$2 OR name_key=$3)`
	var total int
	if err := s.db.QueryRow(r.Context(), `SELECT count(*) FROM characters WHERE `+where, serverID, id, key).Scan(&total); err != nil {
		return err
	}
	rows, err := s.db.Query(r.Context(), `SELECT id, name, level, sect_id, extract(epoch FROM now() - updated_at)::bigint,
		coalesce(online_at > now() - $4::interval, false)
		FROM characters WHERE `+where+` ORDER BY updated_at DESC LIMIT $5`, serverID, id, key, onlineWindow, gmCharacterListMax)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var cid, ago int64
		var name, sect string
		var level int
		var online bool
		if err := rows.Scan(&cid, &name, &level, &sect, &ago, &online); err != nil {
			return err
		}
		out = append(out, map[string]any{"id": cid, "name": name, "level": level, "sect_id": sect, "saved_ago_sec": ago, "online": online})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"characters": out, "total": total})
}

// gmQuery: chuỗi GM gõ -> (ID nhân vật hoặc 0, name_key cùng cách chuẩn hoá của normalizeName).
func gmQuery(q string) (int64, string) {
	id, err := strconv.ParseInt(q, 10, 64)
	if err != nil {
		id = 0
	}
	return id, strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(q)), " "))
}
