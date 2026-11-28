-- ĐẤU GIÁ (tab Đấu Giá trong Chợ, chỉ online). Game server thế giới giữ sổ trong RAM; mọi thay đổi tiền / đồ đi qua
-- POST /internal/game/auction/commit: ghi hồ sơ nhân vật (theo version) + phiên + Hòm Nhận + sổ cái trong CÙNG 1 transaction.

CREATE TABLE IF NOT EXISTS auctions (
    server_id   INT         NOT NULL,
    id          TEXT        NOT NULL,
    seller_id   BIGINT      NOT NULL,
    leader_id   BIGINT      NOT NULL DEFAULT 0,   -- người đang dẫn (tiền đang giữ trong phiên)
    state       TEXT        NOT NULL,
    data        JSONB       NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (server_id, id)
);
CREATE INDEX IF NOT EXISTS auctions_seller_idx ON auctions (seller_id);
CREATE INDEX IF NOT EXISTS auctions_leader_idx ON auctions (leader_id);

-- Hòm Nhận: đồ thắng / tiền bán / tiền hoàn / đồ không bán được chờ chủ bấm Nhận. Không bao giờ tự xoá.
CREATE TABLE IF NOT EXISTS auction_inbox (
    server_id     INT         NOT NULL,
    id            TEXT        NOT NULL,
    character_id  BIGINT      NOT NULL,
    data          JSONB       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (server_id, id)
);
CREATE INDEX IF NOT EXISTS auction_inbox_char_idx ON auction_inbox (character_id);

-- Sổ cái: mỗi lần tiền / đồ di chuyển 1 dòng. Chỉ thêm, không sửa / xoá.
CREATE TABLE IF NOT EXISTS auction_ledger (
    id            BIGSERIAL   PRIMARY KEY,
    server_id     INT         NOT NULL,
    auction_id    TEXT        NOT NULL DEFAULT '',
    character_id  BIGINT      NOT NULL DEFAULT 0,
    kind          TEXT        NOT NULL,
    cur           SMALLINT    NOT NULL DEFAULT 0,
    amount        BIGINT      NOT NULL DEFAULT 0,
    item_uid      TEXT        NOT NULL DEFAULT '',
    req_id        TEXT        NOT NULL DEFAULT '',
    detail        JSONB       NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS auction_ledger_auction_idx ON auction_ledger (auction_id);
CREATE INDEX IF NOT EXISTS auction_ledger_char_idx ON auction_ledger (character_id, created_at DESC);

CREATE OR REPLACE FUNCTION auction_ledger_readonly() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'auction_ledger chỉ được thêm, không được sửa/xóa';
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS auction_ledger_no_change ON auction_ledger;
CREATE TRIGGER auction_ledger_no_change BEFORE UPDATE OR DELETE ON auction_ledger
    FOR EACH ROW EXECUTE FUNCTION auction_ledger_readonly();
