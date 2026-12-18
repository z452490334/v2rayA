package service

import (
	"math"
	"sync"
	"time"

	"github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

const (
	trafficFlushInterval     = 15 * time.Second
	trafficMinuteLayout      = "2006-01-02 15:04"
	trafficMinuteRetention   = 7 * 24 * time.Hour
	trafficMinutePrunePeriod = time.Hour
)

type TrafficTotals struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type TrafficStats struct {
	Today TrafficTotals     `json:"today"`
	Total TrafficTotals     `json:"total"`
	Days  []db.TrafficDaily `json:"days"`
}

type trafficRecorder struct {
	box            *v2ray.Box
	done           chan struct{}
	mu             sync.Mutex
	pending        map[string]TrafficTotals
	pendingMinutes map[string]db.TrafficMinute
	lastPrune      time.Time
	session        string
	up             int64
	down           int64
}

var trafficAccounting struct {
	sync.Mutex
	rec *trafficRecorder
}

// StartTrafficAccounting records the traffic frames the core publishes into
// daily totals. The returned stop function flushes the remaining totals.
func StartTrafficAccounting() (stop func()) {
	box := v2ray.ApiFeed.SubscribeMessage("traffic")
	if box == nil {
		log.Warn("Traffic accounting: the traffic feed is not registered")
		return func() {}
	}
	rec := &trafficRecorder{
		box:            box,
		done:           make(chan struct{}),
		pending:        make(map[string]TrafficTotals),
		pendingMinutes: make(map[string]db.TrafficMinute),
	}
	trafficAccounting.Lock()
	if trafficAccounting.rec != nil {
		trafficAccounting.Unlock()
		box.Cancel()
		log.Warn("Traffic accounting is already running")
		return func() {}
	}
	trafficAccounting.rec = rec
	trafficAccounting.Unlock()
	go rec.run()
	var once sync.Once
	return func() {
		once.Do(func() {
			box.Cancel()
			<-rec.done
			if err := rec.flush(); err != nil {
				log.Warn("Traffic accounting: final flush: %v", err)
			}
			trafficAccounting.Lock()
			if trafficAccounting.rec == rec {
				trafficAccounting.rec = nil
			}
			trafficAccounting.Unlock()
		})
	}
}

func (r *trafficRecorder) run() {
	defer close(r.done)
	ticker := time.NewTicker(trafficFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case message, ok := <-r.box.Messages:
			if !ok {
				return
			}
			sample, ok := message.Body.(v2ray.TrafficSample)
			if !ok {
				continue
			}
			r.add(sample, time.Now())
		case <-ticker.C:
			if err := r.flush(); err != nil {
				log.Warn("Traffic accounting: flush: %v", err)
			}
			if time.Since(r.lastPrune) >= trafficMinutePrunePeriod {
				cutoff := time.Now().Add(-trafficMinuteRetention).Format(trafficMinuteLayout)
				if err := db.DeleteTrafficMinutesBefore(cutoff); err != nil {
					log.Warn("Traffic accounting: prune minutes: %v", err)
				} else {
					r.lastPrune = time.Now()
				}
			}
		}
	}
}

// add counts the increase over the previous frame. The first frame of a
// producer already carries everything the core counted since it started, so
// it is counted in full.
func (r *trafficRecorder) add(sample v2ray.TrafficSample, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending == nil {
		r.pending = make(map[string]TrafficTotals)
	}
	if r.pendingMinutes == nil {
		r.pendingMinutes = make(map[string]db.TrafficMinute)
	}
	var up, down int64
	if sample.Session != r.session {
		r.session = sample.Session
		up, down = sample.UpTotal, sample.DownTotal
	} else {
		if sample.UpTotal < r.up {
			up = sample.UpTotal
		} else {
			up = sample.UpTotal - r.up
		}
		if sample.DownTotal < r.down {
			down = sample.DownTotal
		} else {
			down = sample.DownTotal - r.down
		}
	}
	if up < 0 {
		up = 0
	}
	if down < 0 {
		down = 0
	}
	r.up, r.down = sample.UpTotal, sample.DownTotal
	if up == 0 && down == 0 {
		return
	}
	day := now.Format("2006-01-02")
	totals := r.pending[day]
	totals.Up += up
	totals.Down += down
	r.pending[day] = totals
	minuteKey := now.Format(trafficMinuteLayout)
	minute := r.pendingMinutes[minuteKey]
	minute.Minute = minuteKey
	minute.Up += up
	minute.Down += down
	if peak := int64(math.Round(sample.Up)); peak > minute.UpPeak {
		minute.UpPeak = peak
	}
	if peak := int64(math.Round(sample.Down)); peak > minute.DownPeak {
		minute.DownPeak = peak
	}
	r.pendingMinutes[minuteKey] = minute
}

func (r *trafficRecorder) flush() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) > 0 {
		entries := make([]db.TrafficDaily, 0, len(r.pending))
		for day, totals := range r.pending {
			entries = append(entries, db.TrafficDaily{Day: day, Up: totals.Up, Down: totals.Down})
		}
		if err := db.AddTrafficDaily(entries...); err != nil {
			return err
		}
		r.pending = make(map[string]TrafficTotals)
	}
	if len(r.pendingMinutes) > 0 {
		entries := make([]db.TrafficMinute, 0, len(r.pendingMinutes))
		for _, minute := range r.pendingMinutes {
			entries = append(entries, minute)
		}
		if err := db.AddTrafficMinute(entries...); err != nil {
			return err
		}
		r.pendingMinutes = make(map[string]db.TrafficMinute)
	}
	return nil
}

func flushTrafficAccounting() error {
	trafficAccounting.Lock()
	rec := trafficAccounting.rec
	trafficAccounting.Unlock()
	if rec == nil {
		return nil
	}
	return rec.flush()
}

// GetTrafficStats returns today's total, the all-time total, and the daily
// totals from the last days days.
func GetTrafficStats(days int) (stats TrafficStats, err error) {
	if err := flushTrafficAccounting(); err != nil {
		log.Warn("Traffic accounting: flush before reading: %v", err)
	}
	now := time.Now()
	since := now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	rows, totalUp, totalDown, err := db.GetTrafficDaily(since)
	if err != nil {
		return TrafficStats{}, err
	}
	byDay := make(map[string]db.TrafficDaily, len(rows))
	for _, row := range rows {
		byDay[row.Day] = row
	}
	daily := make([]db.TrafficDaily, 0, days)
	for i := days - 1; i >= 0; i-- {
		key := now.AddDate(0, 0, -i).Format("2006-01-02")
		row := byDay[key]
		row.Day = key
		daily = append(daily, row)
	}
	today := now.Format("2006-01-02")
	if row, ok := byDay[today]; ok {
		stats.Today = TrafficTotals{Up: row.Up, Down: row.Down}
	}
	stats.Total = TrafficTotals{Up: totalUp, Down: totalDown}
	stats.Days = daily
	return stats, nil
}
