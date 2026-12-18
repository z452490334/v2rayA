package service

import (
	"math"
	"time"

	"github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

const trafficLowSpeedRatio = 0.1

// TrafficSpeedSummary describes the throughput of the minutes that carried traffic.
type TrafficSpeedSummary struct {
	ActiveMinutes   int     `json:"activeMinutes"`
	AvgUp           float64 `json:"avgUp"`
	AvgDown         float64 `json:"avgDown"`
	PeakUp          int64   `json:"peakUp"`
	PeakDown        int64   `json:"peakDown"`
	Volatility      float64 `json:"volatility"`
	LowSpeedMinutes int     `json:"lowSpeedMinutes"`
}

type TrafficSpeedStats struct {
	WindowMinutes int                 `json:"windowMinutes"`
	Minutes       []db.TrafficMinute  `json:"minutes"`
	Summary       TrafficSpeedSummary `json:"summary"`
}

// GetTrafficSpeed returns the minute totals and their stability for the
// requested window. Averages and volatility cover only minutes with traffic;
// a low-speed minute is one below 10% of the busiest minute's total rate.
func GetTrafficSpeed(minutes int) (TrafficSpeedStats, error) {
	if minutes < 1 {
		minutes = 1
	}
	if err := flushTrafficAccounting(); err != nil {
		log.Warn("Traffic accounting: flush before reading speed: %v", err)
	}
	now := time.Now().Truncate(time.Minute)
	start := now.Add(-time.Duration(minutes-1) * time.Minute)
	rows, err := db.GetTrafficMinutes(start.Format(trafficMinuteLayout))
	if err != nil {
		return TrafficSpeedStats{}, err
	}
	byMinute := make(map[string]db.TrafficMinute, len(rows))
	for _, row := range rows {
		byMinute[row.Minute] = row
	}
	dense := make([]db.TrafficMinute, 0, minutes)
	for i := 0; i < minutes; i++ {
		key := start.Add(time.Duration(i) * time.Minute).Format(trafficMinuteLayout)
		row := byMinute[key]
		row.Minute = key
		dense = append(dense, row)
	}
	stats := TrafficSpeedStats{
		WindowMinutes: minutes,
		Minutes:       dense,
		Summary:       summarizeTrafficSpeed(dense),
	}
	return stats, nil
}

func summarizeTrafficSpeed(minutes []db.TrafficMinute) TrafficSpeedSummary {
	var summary TrafficSpeedSummary
	rates := make([]float64, 0, len(minutes))
	var totalUp, totalDown int64
	maxMinuteRate := 0.0
	for _, minute := range minutes {
		if minute.Up+minute.Down == 0 {
			continue
		}
		summary.ActiveMinutes++
		totalUp += minute.Up
		totalDown += minute.Down
		if minute.UpPeak > summary.PeakUp {
			summary.PeakUp = minute.UpPeak
		}
		if minute.DownPeak > summary.PeakDown {
			summary.PeakDown = minute.DownPeak
		}
		rate := float64(minute.Up+minute.Down) / 60
		rates = append(rates, rate)
		if rate > maxMinuteRate {
			maxMinuteRate = rate
		}
	}
	if summary.ActiveMinutes == 0 {
		return summary
	}
	seconds := float64(summary.ActiveMinutes) * 60
	summary.AvgUp = float64(totalUp) / seconds
	summary.AvgDown = float64(totalDown) / seconds
	if len(rates) > 1 {
		sum := 0.0
		for _, rate := range rates {
			sum += rate
		}
		mean := sum / float64(len(rates))
		var variance float64
		for _, rate := range rates {
			diff := rate - mean
			variance += diff * diff
		}
		variance /= float64(len(rates))
		if mean > 0 {
			summary.Volatility = math.Sqrt(variance) / mean
		}
	}
	threshold := maxMinuteRate * trafficLowSpeedRatio
	for _, rate := range rates {
		if rate < threshold {
			summary.LowSpeedMinutes++
		}
	}
	return summary
}
