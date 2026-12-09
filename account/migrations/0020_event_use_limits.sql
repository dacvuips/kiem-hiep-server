-- Giới hạn số lần dùng / mở từng vật phẩm sự kiện năm (mỗi tài khoản / kỳ) do GM đặt trong game. Game server (đã kiểm GM) ghi qua
-- POST /internal/game/event-use-limit; heartbeat trả về cho MỌI tiến trình. Không có dòng = dùng "limit" trong data game.
CREATE TABLE IF NOT EXISTS event_use_limits (
    item_id     TEXT PRIMARY KEY,
    max_uses    INTEGER NOT NULL CHECK (max_uses >= 0),
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
