-- Nhật ký GM thao tác lên TỪNG tài khoản người chơi (GM trong game: xoá / tháo đồ, trừ lượng / tiền rương / xu / KNB).
-- Gắn thẳng vào tài khoản bị thao tác (account_id) + nhân vật — không gộp chung với nhật ký admin, mở tài khoản là thấy.
-- CHỈ THÊM: không sửa / xoá được (trigger), xoá tài khoản cũng không xoá nhật ký (không ON DELETE CASCADE).
CREATE TABLE IF NOT EXISTS account_gm_logs (
    id              BIGSERIAL PRIMARY KEY,
    account_id      BIGINT      NOT NULL REFERENCES accounts(id),
    character_id    BIGINT      NOT NULL DEFAULT 0,
    character_name  TEXT        NOT NULL DEFAULT '',
    action          TEXT        NOT NULL,            -- money_take | item_delete | item_unequip
    reason          TEXT        NOT NULL DEFAULT '',
    gm_name         TEXT        NOT NULL DEFAULT '',
    gm_account_id   BIGINT      NOT NULL DEFAULT 0,
    detail          JSONB       NOT NULL DEFAULT '{}',  -- tiền: field, amount, before; đồ: uid, item_name, where, part, item (nguyên dữ liệu món)
    ip              TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS account_gm_logs_account_idx ON account_gm_logs (account_id, id DESC);
CREATE INDEX IF NOT EXISTS account_gm_logs_character_idx ON account_gm_logs (character_id, id DESC);

CREATE OR REPLACE FUNCTION account_gm_logs_readonly() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'account_gm_logs chỉ được thêm, không được sửa/xóa';
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS account_gm_logs_no_change ON account_gm_logs;
CREATE TRIGGER account_gm_logs_no_change BEFORE UPDATE OR DELETE ON account_gm_logs
    FOR EACH ROW EXECUTE FUNCTION account_gm_logs_readonly();
