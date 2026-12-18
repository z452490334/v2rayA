package db

import (
	"database/sql"
	"fmt"
)

// TrafficDaily is the proxy traffic recorded for one local calendar day.
type TrafficDaily struct {
	Day  string `json:"day"`
	Up   int64  `json:"up"`
	Down int64  `json:"down"`
}

// AddTrafficDaily adds bytes to a day's totals. All entries commit together;
// a failed flush is retried as a whole so no day is counted twice.
func AddTrafficDaily(entries ...TrafficDaily) error {
	return addTrafficDaily(GetDB(), entries...)
}

func addTrafficDaily(database *sql.DB, entries ...TrafficDaily) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin traffic transaction: %w", err)
	}
	defer tx.Rollback()
	for _, entry := range entries {
		if entry.Up < 0 || entry.Down < 0 {
			return fmt.Errorf("traffic for %s is negative", entry.Day)
		}
		if entry.Up == 0 && entry.Down == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO traffic_daily (day, up, down) VALUES (?, ?, ?)
			ON CONFLICT(day) DO UPDATE SET up = up + excluded.up, down = down + excluded.down`,
			entry.Day, entry.Up, entry.Down); err != nil {
			return fmt.Errorf("add traffic for %s: %w", entry.Day, err)
		}
	}
	return tx.Commit()
}

// TrafficMinute is the traffic of one local minute and its peak per-second rates.
type TrafficMinute struct {
	Minute   string `json:"minute"`
	Up       int64  `json:"up"`
	Down     int64  `json:"down"`
	UpPeak   int64  `json:"upPeak"`
	DownPeak int64  `json:"downPeak"`
}

// AddTrafficMinute adds minute totals and keeps the highest peak seen.
func AddTrafficMinute(entries ...TrafficMinute) error {
	return addTrafficMinute(GetDB(), entries...)
}

func addTrafficMinute(database *sql.DB, entries ...TrafficMinute) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin traffic minute transaction: %w", err)
	}
	defer tx.Rollback()
	for _, entry := range entries {
		if entry.Up < 0 || entry.Down < 0 || entry.UpPeak < 0 || entry.DownPeak < 0 {
			return fmt.Errorf("traffic minute %s is negative", entry.Minute)
		}
		if entry.Up == 0 && entry.Down == 0 && entry.UpPeak == 0 && entry.DownPeak == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO traffic_minute (minute, up, down, up_peak, down_peak) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(minute) DO UPDATE SET
				up = up + excluded.up,
				down = down + excluded.down,
				up_peak = MAX(up_peak, excluded.up_peak),
				down_peak = MAX(down_peak, excluded.down_peak)`,
			entry.Minute, entry.Up, entry.Down, entry.UpPeak, entry.DownPeak); err != nil {
			return fmt.Errorf("add traffic minute %s: %w", entry.Minute, err)
		}
	}
	return tx.Commit()
}

// GetTrafficMinutes returns the minute rows from sinceMinute onward.
func GetTrafficMinutes(sinceMinute string) (minutes []TrafficMinute, err error) {
	return getTrafficMinutes(GetDB(), sinceMinute)
}

func getTrafficMinutes(database *sql.DB, sinceMinute string) (minutes []TrafficMinute, err error) {
	rows, err := database.Query(`SELECT minute, up, down, up_peak, down_peak FROM traffic_minute WHERE minute >= ? ORDER BY minute`, sinceMinute)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var minute TrafficMinute
		if err := rows.Scan(&minute.Minute, &minute.Up, &minute.Down, &minute.UpPeak, &minute.DownPeak); err != nil {
			return nil, err
		}
		minutes = append(minutes, minute)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return minutes, nil
}

// DeleteTrafficMinutesBefore drops minute rows older than cutoff.
func DeleteTrafficMinutesBefore(cutoff string) error {
	_, err := GetDB().Exec(`DELETE FROM traffic_minute WHERE minute < ?`, cutoff)
	return err
}

// GetTrafficDaily returns the rows from sinceDay onward and the all-time sums.
func GetTrafficDaily(sinceDay string) (days []TrafficDaily, totalUp, totalDown int64, err error) {
	return getTrafficDaily(GetDB(), sinceDay)
}

func getTrafficDaily(database *sql.DB, sinceDay string) (days []TrafficDaily, totalUp, totalDown int64, err error) {
	rows, err := database.Query(`SELECT day, up, down FROM traffic_daily WHERE day >= ? ORDER BY day`, sinceDay)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var day TrafficDaily
		if err := rows.Scan(&day.Day, &day.Up, &day.Down); err != nil {
			return nil, 0, 0, err
		}
		days = append(days, day)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, 0, err
	}
	if err := database.QueryRow(`SELECT COALESCE(SUM(up), 0), COALESCE(SUM(down), 0) FROM traffic_daily`).Scan(&totalUp, &totalDown); err != nil {
		return nil, 0, 0, err
	}
	return days, totalUp, totalDown, nil
}
