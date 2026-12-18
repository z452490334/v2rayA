package db

import (
	"database/sql"
	"testing"
)

func TestTrafficDailyAddsAndSums(t *testing.T) {
	database, err := sql.Open(sqliteDriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	database.SetMaxOpenConns(1)
	if err := InitSchema(database); err != nil {
		t.Fatal(err)
	}
	if err := addTrafficDaily(database,
		TrafficDaily{Day: "2026-12-17", Up: 100, Down: 200},
		TrafficDaily{Day: "2026-12-18", Up: 300, Down: 400},
	); err != nil {
		t.Fatal(err)
	}
	if err := addTrafficDaily(database, TrafficDaily{Day: "2026-12-17", Up: 50, Down: 75}); err != nil {
		t.Fatal(err)
	}
	days, totalUp, totalDown, err := getTrafficDaily(database, "2026-12-18")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0] != (TrafficDaily{Day: "2026-12-18", Up: 300, Down: 400}) {
		t.Fatalf("days since 2026-12-18 = %+v", days)
	}
	if totalUp != 450 || totalDown != 675 {
		t.Fatalf("totals = %d/%d, want 450/675", totalUp, totalDown)
	}
	days, _, _, err = getTrafficDaily(database, "2026-12-17")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0] != (TrafficDaily{Day: "2026-12-17", Up: 150, Down: 275}) {
		t.Fatalf("days since 2026-12-17 = %+v", days)
	}
	if err := addTrafficDaily(database, TrafficDaily{Day: "2026-12-19", Up: -1}); err == nil {
		t.Fatal("negative traffic was accepted")
	}
	_, totalUp, totalDown, err = getTrafficDaily(database, "2026-12-17")
	if err != nil {
		t.Fatal(err)
	}
	if totalUp != 450 || totalDown != 675 {
		t.Fatalf("failed add changed totals to %d/%d", totalUp, totalDown)
	}
}

func TestTrafficMinuteAddsAndKeepsPeaks(t *testing.T) {
	database, err := sql.Open(sqliteDriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	database.SetMaxOpenConns(1)
	if err := InitSchema(database); err != nil {
		t.Fatal(err)
	}
	if err := addTrafficMinute(database,
		TrafficMinute{Minute: "2026-12-18 15:00", Up: 100, Down: 200, UpPeak: 10, DownPeak: 20},
		TrafficMinute{Minute: "2026-12-18 15:01", Up: 300, Down: 400, UpPeak: 30, DownPeak: 40},
	); err != nil {
		t.Fatal(err)
	}
	if err := addTrafficMinute(database, TrafficMinute{Minute: "2026-12-18 15:00", Up: 50, Down: 75, UpPeak: 5, DownPeak: 30}); err != nil {
		t.Fatal(err)
	}
	minutes, err := getTrafficMinutes(database, "2026-12-18 15:00")
	if err != nil {
		t.Fatal(err)
	}
	if len(minutes) != 2 || minutes[0] != (TrafficMinute{Minute: "2026-12-18 15:00", Up: 150, Down: 275, UpPeak: 10, DownPeak: 30}) {
		t.Fatalf("minutes = %+v", minutes)
	}
	minutes, err = getTrafficMinutes(database, "2026-12-18 15:01")
	if err != nil {
		t.Fatal(err)
	}
	if len(minutes) != 1 || minutes[0].Minute != "2026-12-18 15:01" {
		t.Fatalf("filtered minutes = %+v", minutes)
	}
}
