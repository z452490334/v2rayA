package service

import (
	"math"
	"strings"
	"testing"
	"time"

	dbpkg "github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

func TestObservatoryRecorderDeduplicates(t *testing.T) {
	rec := &observatoryRecorder{}
	message := v2ray.ObservatoryMessage{
		OutboundName: "proxy",
		OutboundStatus: []v2ray.OutboundStatus{
			{OutboundTag: "『a』", LastTryTime: 100, Alive: true, Delay: 20},
			{OutboundTag: "『b』", LastTryTime: 90, Alive: false, Delay: 99999999, LastErrorReason: "timeout"},
		},
	}
	now := time.Unix(1000, 0)
	rec.add(message, now)
	rec.add(message, now)
	if len(rec.pending) != 2 {
		t.Fatalf("pending = %+v", rec.pending)
	}
	message.OutboundStatus = []v2ray.OutboundStatus{{
		OutboundTag:     "『a』",
		LastTryTime:     110,
		Alive:           false,
		Delay:           99999999,
		LastErrorReason: strings.Repeat("x", observatoryMaxErrorRunes+10),
	}}
	rec.add(message, now.Add(time.Second))
	if len(rec.pending) != 3 {
		t.Fatalf("pending after new attempt = %+v", rec.pending)
	}
	if got := len([]rune(rec.pending[2].Error)); got != observatoryMaxErrorRunes {
		t.Fatalf("error length = %d, want %d", got, observatoryMaxErrorRunes)
	}
}

func TestObservatoryRecorderSamplesMissingProbeTime(t *testing.T) {
	rec := &observatoryRecorder{}
	message := v2ray.ObservatoryMessage{
		OutboundName: "proxy",
		OutboundStatus: []v2ray.OutboundStatus{{
			OutboundTag: "『a』",
			Alive:       true,
			Delay:       20,
		}},
	}
	now := time.Unix(1000, 0)
	rec.add(message, now)
	rec.add(message, now.Add(10*time.Second))
	if len(rec.pending) != 1 {
		t.Fatalf("pending = %+v", rec.pending)
	}
	rec.add(message, now.Add(15*time.Second))
	if len(rec.pending) != 2 || rec.pending[0].TriedAt != 1000 || rec.pending[1].TriedAt != 1015 {
		t.Fatalf("pending = %+v", rec.pending)
	}
}

func TestObservatoryAccountingPersistsFeed(t *testing.T) {
	if _, err := dbpkg.GetDB().Exec(`DELETE FROM observatory_probe`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dbpkg.GetDB().Exec(`DELETE FROM observatory_probe`) })
	stop := StartObservatoryAccounting()
	defer stop()
	v2ray.ApiFeed.ProductMessage("observatory", v2ray.ObservatoryMessage{
		OutboundName: "proxy",
		OutboundStatus: []v2ray.OutboundStatus{{
			OutboundTag:     "『feed』",
			LastTryTime:     time.Now().Unix(),
			Alive:           true,
			Delay:           12,
			LastErrorReason: "earlier error",
		}},
	})
	deadline := time.Now().Add(3 * time.Second)
	for {
		observatoryAccounting.Lock()
		rec := observatoryAccounting.rec
		observatoryAccounting.Unlock()
		if rec == nil {
			t.Fatal("recorder stopped before the frame arrived")
		}
		rec.mu.Lock()
		pending := len(rec.pending)
		rec.mu.Unlock()
		if pending > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("observatory frame was not recorded")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	probes, err := dbpkg.GetObservatoryProbes(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(probes) != 1 || probes[0].Tag != "『feed』" || probes[0].Error != "earlier error" || !probes[0].Alive {
		t.Fatalf("probes = %+v", probes)
	}
}

func TestGetObservatoryStats(t *testing.T) {
	if _, err := dbpkg.GetDB().Exec(`DELETE FROM observatory_probe`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = dbpkg.GetDB().Exec(`DELETE FROM observatory_probe`) })
	now := time.Now().Unix()
	if err := dbpkg.AddObservatoryProbes(
		dbpkg.ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: now - 30, Alive: true, Delay: 100},
		dbpkg.ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: now - 20, Alive: true, Delay: 200},
		dbpkg.ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: now - 10, Alive: false, Delay: 99999999, Error: "timeout"},
		dbpkg.ObservatoryProbe{Outbound: "proxy", Tag: "『b』", TriedAt: now - 40, Alive: true, Delay: 50},
	); err != nil {
		t.Fatal(err)
	}
	stats, err := GetObservatoryStats(60)
	if err != nil {
		t.Fatal(err)
	}
	if stats.WindowMinutes != 60 || len(stats.Nodes) != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	a := stats.Nodes[0]
	if a.Tag != "『a』" || a.Probes != 3 || a.Failures != 1 || a.LastError != "timeout" {
		t.Fatalf("node a = %+v", a)
	}
	if math.Abs(a.SuccessRate-2.0/3.0) > 1e-9 || a.AvgDelay != 150 || a.Jitter != 50 {
		t.Fatalf("node a rates = %+v", a)
	}
	if a.LastSeen != now-20 || a.LastTry != now-10 {
		t.Fatalf("node a times = %+v", a)
	}
	b := stats.Nodes[1]
	if b.Tag != "『b』" || b.Probes != 1 || b.AvgDelay != 50 || b.Jitter != 0 {
		t.Fatalf("node b = %+v", b)
	}
}
