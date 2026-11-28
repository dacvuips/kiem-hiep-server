package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// API nội bộ ĐẤU GIÁ cho game server thế giới (khoá dịch vụ). Sổ phiên nằm trong RAM game server; mỗi thao tác đổi tiền / đồ
// gửi 1 lệnh commit: hồ sơ nhân vật (theo version) + phiên + Hòm Nhận + sổ cái ghi trong CÙNG 1 transaction — hoặc ghi hết,
// hoặc không ghi gì (sập giữa chừng không mất / nhân bản tiền đồ).

var (
	errAuctionMoney = newErr(http.StatusConflict, "auction_money", "Số tiền không khớp với dữ liệu đang lưu — thao tác bị huỷ")
	errAuctionInbox = newErr(http.StatusConflict, "auction_inbox_gone", "Mục trong Hòm Nhận đã được nhận rồi")
)

var errCharacterInAuction = newErr(http.StatusConflict, "character_in_auction",
	"Nhân vật còn phiên đấu giá đang chạy / đang dẫn giá hoặc Hòm Nhận còn đồ — xử lý xong mới xoá được")

// Giới hạn tiền (khớp PlayerProfile.MAX_GOLD / MAX_JADE của game).
const (
	auctionMaxGold = 2_000_000_000
	auctionMaxJade = 10_000_000
)

// GET /internal/game/auction?server_id=N -> {auctions: [data], inbox: [{id, character_id, data}]}
func (s *server) handleInternalAuction(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	sid, err := strconv.Atoi(r.URL.Query().Get("server_id"))
	if err != nil {
		return errBadRequest
	}
	ctx := r.Context()
	auctions := []json.RawMessage{}
	rows, err := s.db.Query(ctx, `SELECT data FROM auctions WHERE server_id=$1`, sid)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d json.RawMessage
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return err
		}
		auctions = append(auctions, d)
	}
	rows.Close()
	inbox := []map[string]any{}
	rows, err = s.db.Query(ctx, `SELECT id, character_id, data FROM auction_inbox WHERE server_id=$1 ORDER BY created_at`, sid)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var cid int64
		var d json.RawMessage
		if err := rows.Scan(&id, &cid, &d); err != nil {
			return err
		}
		inbox = append(inbox, map[string]any{"id": id, "character_id": cid, "data": d})
	}
	return writeJSON(w, http.StatusOK, map[string]any{"auctions": auctions, "inbox": inbox})
}

type auctionCharSave struct {
	ID        int64           `json:"id"`
	Version   int             `json:"version"`
	Data      json.RawMessage `json:"data"`
	GoldDelta int64           `json:"gold_delta"`
	JadeDelta int64           `json:"jade_delta"`
}

type auctionRow struct {
	ID       string          `json:"id"`
	SellerID int64           `json:"seller_id"`
	LeaderID int64           `json:"leader_id"`
	State    string          `json:"state"`
	Data     json.RawMessage `json:"data"`
}

type auctionInboxRow struct {
	ID          string          `json:"id"`
	CharacterID int64           `json:"character_id"`
	Data        json.RawMessage `json:"data"`
}

type auctionLedgerRow struct {
	AuctionID   string          `json:"auction_id"`
	CharacterID int64           `json:"character_id"`
	Kind        string          `json:"kind"`
	Cur         int             `json:"cur"`
	Amount      int64           `json:"amount"`
	ItemUID     string          `json:"item_uid"`
	Detail      json.RawMessage `json:"detail"`
}

// Tiền trong hồ sơ nhân vật (JSON PlayerProfile.to_dict): gold (lượng trong túi), jade (KNB).
func profileMoney(raw []byte) (gold, jade int64, err error) {
	var m struct {
		Gold *float64 `json:"gold"`
		Jade *float64 `json:"jade"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0, 0, errBadRequest
	}
	if m.Gold != nil {
		gold = int64(*m.Gold)
	}
	if m.Jade != nil {
		jade = int64(*m.Jade)
	}
	return gold, jade, nil
}

// POST /internal/game/auction/commit
//
//	{server_id, req_id, chars: [{id, version, data, gold_delta, jade_delta}], auctions: [{id, seller_id, leader_id, state, data}],
//	 auctions_delete: [id], inbox_add: [{id, character_id, data}], inbox_delete: [{id, character_id}], ledger: [...]}
//
// -> {versions: {character_id: version}}
//
// Quy tắc lưu tiền: đọc tiền ĐANG LƯU trong DB (khoá dòng FOR UPDATE), tiền mới phải đúng = tiền đang lưu + khoản đổi, không âm,
// không vượt trần; lệch -> huỷ cả lệnh (không ghi gì) + log. Ghi hồ sơ có điều kiện version (lệch -> stale_save, không ghi gì).
func (s *server) handleInternalAuctionCommit(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireService(r); err != nil {
		return err
	}
	var req struct {
		ServerID       int                `json:"server_id"`
		ReqID          string             `json:"req_id"`
		Chars          []auctionCharSave  `json:"chars"`
		Auctions       []auctionRow       `json:"auctions"`
		AuctionsDelete []string           `json:"auctions_delete"`
		InboxAdd       []auctionInboxRow  `json:"inbox_add"`
		InboxDelete    []auctionInboxRow  `json:"inbox_delete"`
		Ledger         []auctionLedgerRow `json:"ledger"`
	}
	if err := readLargeJSON(r, &req); err != nil {
		return err
	}
	if len(req.Chars) > 4 || len(req.Auctions) > 200 || len(req.AuctionsDelete) > 200 || len(req.InboxAdd) > 200 ||
		len(req.InboxDelete) > 100 || len(req.Ledger) > 400 || len(req.ReqID) > 64 {
		return errBadRequest
	}
	for _, a := range req.Auctions {
		if a.ID == "" || len(a.ID) > 64 || a.SellerID <= 0 || len(a.Data) == 0 || a.State == "" {
			return errBadRequest
		}
	}
	for _, it := range req.InboxAdd {
		if it.ID == "" || len(it.ID) > 64 || it.CharacterID <= 0 || len(it.Data) == 0 {
			return errBadRequest
		}
	}
	ctx := r.Context()
	versions := map[string]int{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, c := range req.Chars {
			var name string
			var oldData []byte
			var oldVersion int
			err := tx.QueryRow(ctx, `SELECT name, data, version FROM characters WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, c.ID).
				Scan(&name, &oldData, &oldVersion)
			if errors.Is(err, pgx.ErrNoRows) {
				return errNoCharacter
			}
			if err != nil {
				return err
			}
			if oldVersion != c.Version {
				return errStaleSave
			}
			oldGold, oldJade, err := profileMoney(oldData)
			if err != nil {
				return err
			}
			newGold, newJade, err := profileMoney(c.Data)
			if err != nil {
				return err
			}
			if newGold != oldGold+c.GoldDelta || newJade != oldJade+c.JadeDelta || newGold < 0 || newJade < 0 ||
				newGold > auctionMaxGold || newJade > auctionMaxJade {
				log.Printf("auction money_check: char=%d req=%s gold %d%+d->%d jade %d%+d->%d", c.ID, req.ReqID,
					oldGold, c.GoldDelta, newGold, oldJade, c.JadeDelta, newJade)
				return errAuctionMoney
			}
			data, gender, sect, level, err := profileSummary(c.Data, name)
			if err != nil {
				return err
			}
			var v int
			err = tx.QueryRow(ctx, `UPDATE characters SET data=$2, gender=$3, sect_id=$4, level=$5, version=version+1, updated_at=now()
				WHERE id=$1 AND version=$6 AND deleted_at IS NULL RETURNING version`, c.ID, data, gender, sect, level, c.Version).Scan(&v)
			if errors.Is(err, pgx.ErrNoRows) {
				return errStaleSave
			}
			if err != nil {
				return err
			}
			versions[strconv.FormatInt(c.ID, 10)] = v
		}
		// Nhận khỏi Hòm: mỗi mục phải xoá ĐÚNG 1 dòng của đúng chủ — đã nhận rồi (bấm 2 lần, 2 server) thì huỷ cả lệnh.
		for _, it := range req.InboxDelete {
			tag, err := tx.Exec(ctx, `DELETE FROM auction_inbox WHERE server_id=$1 AND id=$2 AND character_id=$3`,
				req.ServerID, it.ID, it.CharacterID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return errAuctionInbox
			}
		}
		for _, it := range req.InboxAdd {
			if _, err := tx.Exec(ctx, `INSERT INTO auction_inbox(server_id, id, character_id, data) VALUES ($1,$2,$3,$4)`,
				req.ServerID, it.ID, it.CharacterID, it.Data); err != nil {
				return err
			}
		}
		for _, a := range req.Auctions {
			if _, err := tx.Exec(ctx, `INSERT INTO auctions(server_id, id, seller_id, leader_id, state, data) VALUES ($1,$2,$3,$4,$5,$6)
				ON CONFLICT (server_id, id) DO UPDATE SET leader_id=EXCLUDED.leader_id, state=EXCLUDED.state, data=EXCLUDED.data, updated_at=now()`,
				req.ServerID, a.ID, a.SellerID, a.LeaderID, a.State, a.Data); err != nil {
				return err
			}
		}
		for _, id := range req.AuctionsDelete {
			if _, err := tx.Exec(ctx, `DELETE FROM auctions WHERE server_id=$1 AND id=$2`, req.ServerID, id); err != nil {
				return err
			}
		}
		for _, l := range req.Ledger {
			detail := l.Detail
			if len(detail) == 0 {
				detail = json.RawMessage(`{}`)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO auction_ledger(server_id, auction_id, character_id, kind, cur, amount, item_uid, req_id, detail)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, req.ServerID, l.AuctionID, l.CharacterID, l.Kind, l.Cur, l.Amount, l.ItemUID,
				req.ReqID, detail); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

// Nhân vật còn dính đấu giá (đang rao, đang dẫn = tiền đang giữ, hoặc Hòm Nhận còn mục) -> không cho xoá.
func (s *server) characterInAuction(r *http.Request, characterID int64) (bool, error) {
	var busy bool
	err := s.db.QueryRow(r.Context(), `SELECT
		EXISTS(SELECT 1 FROM auctions WHERE (seller_id=$1 OR leader_id=$1) AND state IN ('on','closing','paused'))
		OR EXISTS(SELECT 1 FROM auction_inbox WHERE character_id=$1)`, characterID).Scan(&busy)
	return busy, err
}
