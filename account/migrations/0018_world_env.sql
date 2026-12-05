-- Trời trong game (ngày / chiều / đêm + hiệu ứng mùa / sương mù) do GM chỉnh trong bảng GM. 1 dòng duy nhất.
-- Game server (đã kiểm GM) ghi qua POST /internal/game/world-env; heartbeat trả về cho MỌI tiến trình -> mọi người chơi.
--   enabled   : false = tắt hẳn (không tối, không hạt, không sương)
--   weather   : -1 = ngẫu nhiên mỗi 4 tiếng; 0 Xuân, 1 Hạ, 2 Thu, 3 Đông, 4 Sương mù, 5 Mưa nhỏ, 6 Mưa sấm chớp = ép cố định
--   shift_sec : lệch đồng hồ ngày (0..14399 giây) — GM chọn buổi thì đồng hồ nhảy tới đầu buổi đó rồi chạy tiếp
CREATE TABLE IF NOT EXISTS world_env (
    id          SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    weather     SMALLINT NOT NULL DEFAULT -1,
    shift_sec   BIGINT NOT NULL DEFAULT 0,
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
