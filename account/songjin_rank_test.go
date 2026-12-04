package main

import (
	"testing"
	"time"
)

// Tuần đổi đúng lúc thứ Hai 00:00 giờ Việt Nam (khớp SongjinExchange.week_of trong game).
func TestSongjinWeekStartsMondayVN(t *testing.T) {
	vn := time.FixedZone("ICT", 7*3600)
	mon := time.Date(2026, 12, 7, 0, 0, 0, 0, vn) // thứ Hai
	if mon.Weekday() != time.Monday {
		t.Fatalf("ngày thử không phải thứ Hai: %v", mon.Weekday())
	}
	sunLate := mon.Add(-time.Second)
	if songjinWeek(mon) != songjinWeek(sunLate)+1 {
		t.Fatalf("thứ Hai 00:00 phải sang tuần mới: %d vs %d", songjinWeek(mon), songjinWeek(sunLate))
	}
	if songjinWeek(mon.Add(7*24*time.Hour-time.Second)) != songjinWeek(mon) {
		t.Fatal("cả tuần (tới Chủ nhật 23:59:59) phải cùng số tuần")
	}
	// Giá trị cố định để đối chiếu với game (tests/songjin_exchange_tests.gd).
	if got := songjinWeek(mon); got != 2971 {
		t.Fatalf("songjinWeek(2026-12-07 00:00 +07) = %d, game tính 2971", got)
	}
}
