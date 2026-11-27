-- Lịch sự kiện năm do GM đặt trong game (thay đợt gốc để thử theo giờ thật). Game server (đã kiểm GM) ghi qua
-- POST /internal/game/event-override; heartbeat trả về cho MỌI tiến trình (thế giới / Vượt Ải / Tống Kim / đấu trường).
CREATE TABLE IF NOT EXISTS event_overrides (
    event_id    TEXT PRIMARY KEY,
    start_unix  BIGINT NOT NULL,
    end_unix    BIGINT NOT NULL,
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
