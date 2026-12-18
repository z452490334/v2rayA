package service

import (
	"math"
	"sort"
	"sync"
	"time"

	"github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

const (
	observatoryFlushInterval = 15 * time.Second
	observatoryRetention     = 7 * 24 * time.Hour
	observatoryPrunePeriod   = time.Hour
	observatoryMaxErrorRunes = 512
	// v2raya_core's v2ray-compatible observatory service currently reports
	// alive/delay without LastTryTime, so keep a bounded-cadence sample of the
	// status until a probe timestamp is available.
	observatorySampleInterval = 15 * time.Second
)

type ObservatoryNodeStat struct {
	Outbound    string  `json:"outbound"`
	Tag         string  `json:"tag"`
	Probes      int     `json:"probes"`
	Failures    int     `json:"failures"`
	SuccessRate float64 `json:"successRate"`
	AvgDelay    float64 `json:"avgDelay"`
	Jitter      float64 `json:"jitter"`
	LastError   string  `json:"lastError"`
	LastErrorAt int64   `json:"lastErrorAt"`
	LastSeen    int64   `json:"lastSeen"`
	LastTry     int64   `json:"lastTry"`
}

type ObservatoryStats struct {
	WindowMinutes int                   `json:"windowMinutes"`
	Nodes         []ObservatoryNodeStat `json:"nodes"`
}

type observatoryRecorder struct {
	box        *v2ray.Box
	done       chan struct{}
	mu         sync.Mutex
	pending    []db.ObservatoryProbe
	lastTry    map[string]int64
	lastSample map[string]time.Time
	lastPrune  time.Time
}

var observatoryAccounting struct {
	sync.Mutex
	rec *observatoryRecorder
}

// StartObservatoryAccounting records the core's group health check results.
// The returned stop function flushes the remaining probes.
func StartObservatoryAccounting() (stop func()) {
	box := v2ray.ApiFeed.SubscribeMessage("observatory")
	if box == nil {
		log.Warn("Observatory accounting: the observatory feed is not registered")
		return func() {}
	}
	rec := &observatoryRecorder{
		box:        box,
		done:       make(chan struct{}),
		lastTry:    make(map[string]int64),
		lastSample: make(map[string]time.Time),
	}
	observatoryAccounting.Lock()
	if observatoryAccounting.rec != nil {
		observatoryAccounting.Unlock()
		box.Cancel()
		log.Warn("Observatory accounting is already running")
		return func() {}
	}
	observatoryAccounting.rec = rec
	observatoryAccounting.Unlock()
	go rec.run()
	var once sync.Once
	return func() {
		once.Do(func() {
			box.Cancel()
			<-rec.done
			if err := rec.flush(); err != nil {
				log.Warn("Observatory accounting: final flush: %v", err)
			}
			observatoryAccounting.Lock()
			if observatoryAccounting.rec == rec {
				observatoryAccounting.rec = nil
			}
			observatoryAccounting.Unlock()
		})
	}
}

func (r *observatoryRecorder) run() {
	defer close(r.done)
	ticker := time.NewTicker(observatoryFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case message, ok := <-r.box.Messages:
			if !ok {
				return
			}
			sample, ok := message.Body.(v2ray.ObservatoryMessage)
			if !ok {
				continue
			}
			r.add(sample, time.Now())
		case <-ticker.C:
			if err := r.flush(); err != nil {
				log.Warn("Observatory accounting: flush: %v", err)
			}
			if time.Since(r.lastPrune) >= observatoryPrunePeriod {
				cutoff := time.Now().Add(-observatoryRetention).Unix()
				if err := db.DeleteObservatoryProbesBefore(cutoff); err != nil {
					log.Warn("Observatory accounting: prune probes: %v", err)
				} else {
					r.lastPrune = time.Now()
				}
			}
		}
	}
}

// add stores one result per probe attempt. When the core reports a probe time
// it identifies a new observation. This core version currently leaves that
// time at zero, so the status is sampled at a fixed cadence instead; otherwise
// the same standing result would be repeated every second.
func (r *observatoryRecorder) add(message v2ray.ObservatoryMessage, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lastTry == nil {
		r.lastTry = make(map[string]int64)
	}
	if r.lastSample == nil {
		r.lastSample = make(map[string]time.Time)
	}
	for _, status := range message.OutboundStatus {
		if status.OutboundTag == "" {
			continue
		}
		key := message.OutboundName + "\x00" + status.OutboundTag
		triedAt := status.LastTryTime
		if triedAt > 0 {
			if r.lastTry[key] == triedAt {
				continue
			}
			r.lastTry[key] = triedAt
			r.lastSample[key] = now
		} else {
			last := r.lastSample[key]
			if !last.IsZero() && now.Sub(last) < observatorySampleInterval {
				continue
			}
			r.lastSample[key] = now
			triedAt = now.Unix()
		}
		r.pending = append(r.pending, db.ObservatoryProbe{
			Outbound: message.OutboundName,
			Tag:      status.OutboundTag,
			TriedAt:  triedAt,
			Alive:    status.Alive,
			Delay:    status.Delay,
			Error:    truncateRunes(status.LastErrorReason, observatoryMaxErrorRunes),
		})
	}
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func (r *observatoryRecorder) flush() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.pending) == 0 {
		return nil
	}
	if err := db.AddObservatoryProbes(r.pending...); err != nil {
		return err
	}
	r.pending = nil
	return nil
}

func flushObservatoryAccounting() error {
	observatoryAccounting.Lock()
	rec := observatoryAccounting.rec
	observatoryAccounting.Unlock()
	if rec == nil {
		return nil
	}
	return rec.flush()
}

type observatoryAggregate struct {
	outbound, tag string
	probes, alive int
	delaySum      float64
	delaySq       float64
	lastError     string
	lastErrorAt   int64
	lastSeen      int64
	lastTry       int64
}

// GetObservatoryStats aggregates the stored probe results over the requested window.
func GetObservatoryStats(minutes int) (ObservatoryStats, error) {
	if minutes < 1 {
		minutes = 1
	}
	if err := flushObservatoryAccounting(); err != nil {
		log.Warn("Observatory accounting: flush before reading: %v", err)
	}
	since := time.Now().Add(-time.Duration(minutes) * time.Minute).Unix()
	probes, err := db.GetObservatoryProbes(since)
	if err != nil {
		return ObservatoryStats{}, err
	}
	aggregates := make(map[string]*observatoryAggregate)
	for _, probe := range probes {
		key := probe.Outbound + "\x00" + probe.Tag
		aggregate := aggregates[key]
		if aggregate == nil {
			aggregate = &observatoryAggregate{outbound: probe.Outbound, tag: probe.Tag}
			aggregates[key] = aggregate
		}
		aggregate.probes++
		if probe.Alive {
			aggregate.alive++
			delay := float64(probe.Delay)
			aggregate.delaySum += delay
			aggregate.delaySq += delay * delay
			if probe.TriedAt > aggregate.lastSeen {
				aggregate.lastSeen = probe.TriedAt
			}
		}
		if probe.TriedAt > aggregate.lastTry {
			aggregate.lastTry = probe.TriedAt
		}
		if probe.Error != "" && probe.TriedAt >= aggregate.lastErrorAt {
			aggregate.lastError = probe.Error
			aggregate.lastErrorAt = probe.TriedAt
		}
	}
	nodes := make([]ObservatoryNodeStat, 0, len(aggregates))
	for _, aggregate := range aggregates {
		node := ObservatoryNodeStat{
			Outbound:    aggregate.outbound,
			Tag:         aggregate.tag,
			Probes:      aggregate.probes,
			Failures:    aggregate.probes - aggregate.alive,
			LastError:   aggregate.lastError,
			LastErrorAt: aggregate.lastErrorAt,
			LastSeen:    aggregate.lastSeen,
			LastTry:     aggregate.lastTry,
		}
		if aggregate.probes > 0 {
			node.SuccessRate = float64(aggregate.alive) / float64(aggregate.probes)
		}
		if aggregate.alive > 0 {
			mean := aggregate.delaySum / float64(aggregate.alive)
			node.AvgDelay = mean
			variance := aggregate.delaySq/float64(aggregate.alive) - mean*mean
			if variance > 0 {
				node.Jitter = math.Sqrt(variance)
			}
		}
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Outbound != nodes[j].Outbound {
			return nodes[i].Outbound < nodes[j].Outbound
		}
		return nodes[i].Tag < nodes[j].Tag
	})
	return ObservatoryStats{WindowMinutes: minutes, Nodes: nodes}, nil
}
