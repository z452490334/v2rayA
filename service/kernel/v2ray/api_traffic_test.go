package v2ray

import (
	"encoding/json"
	"fmt"
	"net"
	"reflect"
	"testing"
	"time"

	statscommand "github.com/v2fly/v2ray-core/v5/app/stats/command"
	"github.com/v2rayA/v2rayA/db/configure"
	"google.golang.org/grpc"
)

func TestAPITemplateEnablesOutboundStats(t *testing.T) {
	tmpl := baseTemplate(t, configure.NewSetting())
	if _, err := tmpl.SetAPI(nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tmpl.Close() })
	var config struct {
		Stats  json.RawMessage `json:"stats"`
		Policy struct {
			System struct {
				Uplink   bool `json:"statsOutboundUplink"`
				Downlink bool `json:"statsOutboundDownlink"`
			} `json:"system"`
		} `json:"policy"`
		API struct {
			Services []string `json:"services"`
		} `json:"api"`
	}
	if err := json.Unmarshal(tmpl.ToConfigBytes(), &config); err != nil {
		t.Fatal(err)
	}
	if string(config.Stats) != "{}" {
		t.Errorf("stats = %s, want {}", config.Stats)
	}
	if !config.Policy.System.Uplink || !config.Policy.System.Downlink {
		t.Errorf("outbound stats policy = %+v, want both directions enabled", config.Policy.System)
	}
	if !contains(config.API.Services, "StatsService") {
		t.Errorf("API services = %v, missing StatsService", config.API.Services)
	}
}

func TestTrafficCounterRates(t *testing.T) {
	var counter trafficCounter
	now := time.Unix(100, 0)
	stats := []*statscommand.Stat{
		{Name: "outbound>>>proxy-a>>>traffic>>>uplink", Value: 400},
		{Name: "outbound>>>proxy-b>>>traffic>>>uplink", Value: 600},
		{Name: "outbound>>>proxy-a>>>traffic>>>downlink", Value: 800},
		{Name: "outbound>>>proxy-b>>>traffic>>>downlink", Value: 1200},
		{Name: "inbound>>>proxy-a>>>traffic>>>uplink", Value: 9000},
	}
	for _, tag := range []string{"direct", "block", "dns-out", "api-out"} {
		stats = append(stats,
			&statscommand.Stat{Name: "outbound>>>" + tag + ">>>traffic>>>uplink", Value: 9000},
			&statscommand.Stat{Name: "outbound>>>" + tag + ">>>traffic>>>downlink", Value: 9000},
		)
	}
	if got := counter.sample(stats, now); !reflect.DeepEqual(got, TrafficSample{
		UpTotal: 1000, DownTotal: 2000,
		Outbounds: []TrafficOutbound{
			{Tag: "proxy-a", UpTotal: 400, DownTotal: 800},
			{Tag: "proxy-b", UpTotal: 600, DownTotal: 1200},
		},
	}) {
		t.Fatalf("first sample = %+v, want zero rates and totals 1000/2000", got)
	}
	stats[0].Value += 100
	stats[1].Value += 200
	stats[2].Value += 200
	stats[3].Value += 400
	if got := counter.sample(stats, now.Add(2500*time.Millisecond)); !reflect.DeepEqual(got, TrafficSample{
		Up: 120, Down: 240, UpTotal: 1300, DownTotal: 2600,
		Outbounds: []TrafficOutbound{
			{Tag: "proxy-a", Up: 40, Down: 80, UpTotal: 500, DownTotal: 1000},
			{Tag: "proxy-b", Up: 80, Down: 160, UpTotal: 800, DownTotal: 1600},
		},
	}) {
		t.Fatalf("second sample = %+v, want rates 120/240 and totals 1300/2600", got)
	}
}

func TestTrafficCounterReset(t *testing.T) {
	var counter trafficCounter
	now := time.Unix(100, 0)
	stats := []*statscommand.Stat{
		{Name: "outbound>>>proxy>>>traffic>>>uplink", Value: 1000},
		{Name: "outbound>>>proxy>>>traffic>>>downlink", Value: 2000},
	}
	counter.sample(stats, now)
	stats[0].Value, stats[1].Value = 10, 20
	if got := counter.sample(stats, now.Add(time.Second)); !reflect.DeepEqual(got, TrafficSample{
		UpTotal: 10, DownTotal: 20,
		Outbounds: []TrafficOutbound{{Tag: "proxy", UpTotal: 10, DownTotal: 20}},
	}) {
		t.Fatalf("reset sample = %+v, want zero rates and totals 10/20", got)
	}
	stats[0].Value, stats[1].Value = 30, 60
	if got := counter.sample(stats, now.Add(2*time.Second)); !reflect.DeepEqual(got, TrafficSample{
		Up: 20, Down: 40, UpTotal: 30, DownTotal: 60,
		Outbounds: []TrafficOutbound{{Tag: "proxy", Up: 20, Down: 40, UpTotal: 30, DownTotal: 60}},
	}) {
		t.Fatalf("sample after reset = %+v, want rates 20/40 and totals 30/60", got)
	}
}

func TestTrafficProducerPublishesStats(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.UnknownServiceHandler(func(_ interface{}, stream grpc.ServerStream) error {
		method, _ := grpc.MethodFromServerStream(stream)
		if method != "/xray.app.stats.command.StatsService/QueryStats" {
			return fmt.Errorf("unexpected method %q", method)
		}
		var request statscommand.QueryStatsRequest
		if err := stream.RecvMsg(&request); err != nil {
			return err
		}
		if request.Pattern != "outbound>>>" || request.Reset_ {
			return fmt.Errorf("unexpected query: %v", &request)
		}
		return stream.SendMsg(&statscommand.QueryStatsResponse{Stat: []*statscommand.Stat{
			{Name: "outbound>>>proxy>>>traffic>>>uplink", Value: 123},
			{Name: "outbound>>>proxy>>>traffic>>>downlink", Value: 456},
		}})
	}))
	t.Cleanup(server.Stop)
	go server.Serve(listener)
	box := ApiFeed.SubscribeMessage("traffic")
	if box == nil {
		t.Fatal("traffic product is not registered")
	}
	t.Cleanup(box.Cancel)
	t.Cleanup(TrafficProducer(listener.Addr().(*net.TCPAddr).Port))
	select {
	case message := <-box.Messages:
		if message.Product != "traffic" {
			t.Fatalf("product = %q, want traffic", message.Product)
		}
		body, err := json.Marshal(message.Body)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Up        float64           `json:"up"`
			Down      float64           `json:"down"`
			UpTotal   int64             `json:"upTotal"`
			DownTotal int64             `json:"downTotal"`
			Outbounds []TrafficOutbound `json:"outbounds"`
			Session   *string           `json:"session"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got.Up != 0 || got.Down != 0 || got.UpTotal != 123 || got.DownTotal != 456 {
			t.Fatalf("traffic body = %s", body)
		}
		if got.Session != nil {
			t.Fatalf("traffic body leaked the producer session: %s", body)
		}
		if len(got.Outbounds) != 1 {
			t.Fatalf("traffic outbounds = %+v, want the proxy outbound", got.Outbounds)
		}
		if outbound := got.Outbounds[0]; outbound.Tag != "proxy" || outbound.UpTotal != 123 || outbound.DownTotal != 456 || outbound.Which != nil {
			t.Fatalf("traffic outbound = %+v", outbound)
		}
	case <-time.After(5 * ApiFeedInterval):
		t.Fatal("no traffic frame received")
	}
}

func TestAttachTrafficWhich(t *testing.T) {
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = configure.ClearConnects("proxy") })
	ProcessManager.mu.Lock()
	previous := ProcessManager.p
	ProcessManager.p = &Process{tag2WhichIndex: map[string]int{"proxy": 0}}
	ProcessManager.mu.Unlock()
	t.Cleanup(func() {
		ProcessManager.mu.Lock()
		ProcessManager.p = previous
		ProcessManager.mu.Unlock()
	})
	sample := TrafficSample{Outbounds: []TrafficOutbound{{Tag: "proxy"}, {Tag: "unknown"}}}
	attachTrafficWhich(&sample)
	if sample.Outbounds[0].Which == nil {
		t.Fatal("known outbound has no node")
	}
	if sample.Outbounds[1].Which != nil {
		t.Fatalf("unknown outbound got node %+v", sample.Outbounds[1].Which)
	}
}
