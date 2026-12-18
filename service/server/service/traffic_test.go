package service

import (
	"math"
	"testing"
	"time"

	dbpkg "github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

func TestTrafficRecorderCountsDeltasAndSessions(t *testing.T) {
	rec := &trafficRecorder{pending: make(map[string]TrafficTotals)}
	day := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	rec.add(v2ray.TrafficSample{Session: "one", UpTotal: 100, DownTotal: 200}, day)
	if got := rec.pending["2026-12-17"]; got != (TrafficTotals{Up: 100, Down: 200}) {
		t.Fatalf("first frame = %+v, want 100/200", got)
	}
	rec.add(v2ray.TrafficSample{Session: "one", UpTotal: 150, DownTotal: 260}, day.Add(time.Second))
	if got := rec.pending["2026-12-17"]; got != (TrafficTotals{Up: 150, Down: 260}) {
		t.Fatalf("same session = %+v, want 150/260", got)
	}
	rec.add(v2ray.TrafficSample{Session: "two", UpTotal: 7, DownTotal: 8}, day.Add(2*time.Second))
	if got := rec.pending["2026-12-17"]; got != (TrafficTotals{Up: 157, Down: 268}) {
		t.Fatalf("new session = %+v, want 157/268", got)
	}
	rec.add(v2ray.TrafficSample{Session: "two", UpTotal: 11, DownTotal: 19}, day.AddDate(0, 0, 1))
	if got := rec.pending["2026-12-18"]; got != (TrafficTotals{Up: 4, Down: 11}) {
		t.Fatalf("next day = %+v, want 4/11", got)
	}
}

func TestTrafficRecorderCountsAResetWithinASession(t *testing.T) {
	rec := &trafficRecorder{pending: make(map[string]TrafficTotals)}
	day := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	rec.add(v2ray.TrafficSample{Session: "one", UpTotal: 1000, DownTotal: 2000}, day)
	rec.add(v2ray.TrafficSample{Session: "one", UpTotal: 10, DownTotal: 20}, day.Add(time.Second))
	if got := rec.pending["2026-12-17"]; got != (TrafficTotals{Up: 1010, Down: 2020}) {
		t.Fatalf("reset = %+v, want 1010/2020", got)
	}
}

func waitForTrafficPending(t *testing.T, day string, want TrafficTotals) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		trafficAccounting.Lock()
		rec := trafficAccounting.rec
		trafficAccounting.Unlock()
		if rec != nil {
			rec.mu.Lock()
			got := rec.pending[day]
			rec.mu.Unlock()
			if got == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("traffic frame for %s was not recorded", day)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTrafficAccountingPersistsFeed(t *testing.T) {
	if _, err := dbpkg.GetDB().Exec(`DELETE FROM traffic_daily`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dbpkg.GetDB().Exec(`DELETE FROM traffic_daily`) })
	stop := StartTrafficAccounting()
	t.Cleanup(stop)
	day := time.Now().Format("2006-01-02")
	v2ray.ApiFeed.ProductMessage("traffic", v2ray.TrafficSample{
		Session: "test-session", UpTotal: 100, DownTotal: 200,
	})
	waitForTrafficPending(t, day, TrafficTotals{Up: 100, Down: 200})
	v2ray.ApiFeed.ProductMessage("traffic", v2ray.TrafficSample{
		Session: "test-session", UpTotal: 150, DownTotal: 260,
	})
	waitForTrafficPending(t, day, TrafficTotals{Up: 150, Down: 260})
	stop()
	stats, err := GetTrafficStats(1)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Today != (TrafficTotals{Up: 150, Down: 260}) || stats.Total != (TrafficTotals{Up: 150, Down: 260}) {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestTrafficRecorderMinutePeaks(t *testing.T) {
	rec := &trafficRecorder{}
	now := time.Date(2026, 12, 18, 15, 0, 5, 0, time.Local)
	rec.add(v2ray.TrafficSample{
		Session: "one", UpTotal: 100, DownTotal: 200, Up: 10, Down: 20,
	}, now)
	minute := rec.pendingMinutes["2026-12-18 15:00"]
	if minute != (dbpkg.TrafficMinute{Minute: "2026-12-18 15:00", Up: 100, Down: 200, UpPeak: 10, DownPeak: 20}) {
		t.Fatalf("minute = %+v", minute)
	}
	rec.add(v2ray.TrafficSample{
		Session: "one", UpTotal: 160, DownTotal: 260, Up: 60, Down: 60,
	}, now.Add(time.Second))
	minute = rec.pendingMinutes["2026-12-18 15:00"]
	if minute.Up != 160 || minute.Down != 260 || minute.UpPeak != 60 || minute.DownPeak != 60 {
		t.Fatalf("minute after second frame = %+v", minute)
	}
	rec.add(v2ray.TrafficSample{
		Session: "one", UpTotal: 170, DownTotal: 270, Up: 5, Down: 80,
	}, now.Add(time.Minute))
	if minute := rec.pendingMinutes["2026-12-18 15:01"]; minute.Up != 10 || minute.Down != 10 || minute.UpPeak != 5 || minute.DownPeak != 80 {
		t.Fatalf("next minute = %+v", minute)
	}
}

func TestSummarizeTrafficSpeed(t *testing.T) {
	summary := summarizeTrafficSpeed([]dbpkg.TrafficMinute{
		{Minute: "15:00", Up: 600, Down: 600, UpPeak: 20, DownPeak: 30},
		{Minute: "15:01", Up: 300, Down: 300, UpPeak: 10, DownPeak: 15},
		{Minute: "15:02"},
		{Minute: "15:03", Up: 60, Down: 0, UpPeak: 1},
	})
	if summary.ActiveMinutes != 3 || summary.PeakUp != 20 || summary.PeakDown != 30 || summary.LowSpeedMinutes != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if math.Abs(summary.AvgUp-960.0/180) > 1e-9 || math.Abs(summary.AvgDown-900.0/180) > 1e-9 {
		t.Fatalf("averages = %+v", summary)
	}
	rates := []float64{20, 10, 1}
	mean := (rates[0] + rates[1] + rates[2]) / 3
	var variance float64
	for _, rate := range rates {
		difference := rate - mean
		variance += difference * difference
	}
	variance /= 3
	want := math.Sqrt(variance) / mean
	if math.Abs(summary.Volatility-want) > 1e-9 {
		t.Fatalf("volatility = %v, want %v", summary.Volatility, want)
	}
}

func TestGetTrafficSpeed(t *testing.T) {
	if _, err := dbpkg.GetDB().Exec(`DELETE FROM traffic_minute`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dbpkg.GetDB().Exec(`DELETE FROM traffic_minute`) })
	now := time.Now().Truncate(time.Minute)
	current := now.Format(trafficMinuteLayout)
	previous := now.Add(-time.Minute).Format(trafficMinuteLayout)
	if err := dbpkg.AddTrafficMinute(
		dbpkg.TrafficMinute{Minute: previous, Up: 600, Down: 600, UpPeak: 20, DownPeak: 30},
		dbpkg.TrafficMinute{Minute: current, Up: 300, Down: 300, UpPeak: 10, DownPeak: 15},
	); err != nil {
		t.Fatal(err)
	}
	stats, err := GetTrafficSpeed(2)
	if err != nil {
		t.Fatal(err)
	}
	if stats.WindowMinutes != 2 || len(stats.Minutes) != 2 || stats.Summary.ActiveMinutes != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.Minutes[0].Minute != previous || stats.Minutes[1].Minute != current {
		t.Fatalf("minute density = %+v", stats.Minutes)
	}
}

func TestGetTrafficStats(t *testing.T) {
	if _, err := dbpkg.GetDB().Exec(`DELETE FROM traffic_daily`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dbpkg.GetDB().Exec(`DELETE FROM traffic_daily`) })
	now := time.Now()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	before := now.AddDate(0, 0, -2).Format("2006-01-02")
	if err := dbpkg.AddTrafficDaily(
		dbpkg.TrafficDaily{Day: yesterday, Up: 1, Down: 2},
		dbpkg.TrafficDaily{Day: today, Up: 3, Down: 4},
	); err != nil {
		t.Fatal(err)
	}
	stats, err := GetTrafficStats(3)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Today != (TrafficTotals{Up: 3, Down: 4}) {
		t.Fatalf("today = %+v", stats.Today)
	}
	if stats.Total != (TrafficTotals{Up: 4, Down: 6}) {
		t.Fatalf("total = %+v", stats.Total)
	}
	if len(stats.Days) != 3 ||
		stats.Days[0] != (dbpkg.TrafficDaily{Day: before}) ||
		stats.Days[1].Day != yesterday ||
		stats.Days[2].Day != today {
		t.Fatalf("days = %+v", stats.Days)
	}
}
