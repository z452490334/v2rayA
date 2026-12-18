// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import type * as Api from "@/api";
import {
  getObservatoryStats,
  getTouch,
  getTrafficSpeed,
  getTrafficStats,
} from "@/api";
import { useTraffic } from "@/composables/useTraffic";
import { mountWithApp } from "@/test/mount";
import TrafficHistoryChart from "@/components/TrafficHistoryChart.vue";
import TrafficView from "./TrafficView.vue";

vi.mock("@/api", async (original) => ({
  ...(await original<typeof Api>()),
  getTouch: vi.fn(),
  getTrafficStats: vi.fn(),
  getTrafficSpeed: vi.fn(),
  getObservatoryStats: vi.fn(),
}));

let wrapper: VueWrapper | undefined;

beforeEach(() => {
  vi.clearAllMocks();
  useTraffic().reset();
  const days = Array.from({ length: 30 }, (_, i) => ({
    day: `2026-12-${String(i + 1).padStart(2, "0")}`,
    up: i === 29 ? 512 : 0,
    down: i === 29 ? 1024 : 0,
  }));
  vi.mocked(getTrafficStats).mockResolvedValue({
    today: { up: 512, down: 1024 },
    total: { up: 1024 ** 3, down: 2 * 1024 ** 3 },
    days,
  });
  vi.mocked(getTouch).mockResolvedValue({
    running: false,
    networkPaused: false,
    touch: {
      servers: [
        {
          id: 1,
          _type: "server",
          name: "Tokyo",
          address: "example.test",
          net: "tcp",
          pingLatency: "",
        },
      ],
      subscriptions: [],
      connectedServer: [],
    },
  });
  vi.mocked(getTrafficSpeed).mockResolvedValue({
    windowMinutes: 60,
    minutes: [
      {
        minute: "2026-12-18 15:00",
        up: 60 * 1024,
        down: 60 * 2048,
        upPeak: 1024,
        downPeak: 2048,
      },
      {
        minute: "2026-12-18 15:01",
        up: 30 * 1024,
        down: 60 * 1024,
        upPeak: 1024,
        downPeak: 2048,
      },
    ],
    summary: {
      activeMinutes: 2,
      avgUp: 1024,
      avgDown: 2048,
      peakUp: 2048,
      peakDown: 4096,
      volatility: 0.25,
      lowSpeedMinutes: 1,
    },
  });
  vi.mocked(getObservatoryStats).mockResolvedValue({
    windowMinutes: 60,
    nodes: [
      {
        outbound: "proxy",
        tag: "『Tokyo』",
        probes: 10,
        failures: 1,
        successRate: 0.9,
        avgDelay: 123.4,
        jitter: 10.5,
        lastError: "probe failed",
        lastErrorAt: 1,
        lastSeen: 2,
        lastTry: 3,
      },
    ],
  });
  useTraffic().feed({
    type: "traffic",
    body: {
      up: 1024,
      down: 2048,
      upTotal: 1024 ** 2,
      downTotal: 2 * 1024 ** 2,
      outbounds: [
        {
          tag: "『Tokyo』",
          which: { _type: "server", id: 1, outbound: "proxy" },
          up: 1024,
          down: 2048,
          upTotal: 1024 ** 2,
          downTotal: 2 * 1024 ** 2,
        },
      ],
    },
  });
});

afterEach(() => {
  wrapper?.unmount();
  wrapper = undefined;
  useTraffic().reset();
});

describe("traffic page", () => {
  test("shows live speed, stored totals, history, and the node table", async () => {
    wrapper = mountWithApp(TrafficView);
    await flushPromises();

    expect(wrapper.text()).toContain("↓ 2.0 KiB/s");
    expect(wrapper.text()).toContain("↑ 1.0 KiB/s");
    expect(wrapper.text()).toContain("↓ 1.0 KiB ↑ 512.0 B");
    expect(wrapper.text()).toContain("↓ 2.0 GiB ↑ 1.0 GiB");
    expect(wrapper.findComponent(TrafficHistoryChart).exists()).toBe(true);
    expect(wrapper.text()).toContain("Tokyo");
    expect(wrapper.text()).toContain("proxy");
    expect(wrapper.text()).toContain("↓ 2.0 KiB/s");
    expect(wrapper.text()).toContain("Total: 2.0 MiB");
    expect(wrapper.text()).toContain("Speed stability");
    expect(wrapper.text()).toContain("↓ 2.0 KiB/s ↑ 1.0 KiB/s");
    expect(wrapper.text()).toContain("↓ 4.0 KiB/s ↑ 2.0 KiB/s");
    expect(wrapper.text()).toContain("25.0%");
    expect(wrapper.text()).toContain("Active minutes");
    expect(wrapper.text()).toContain("Node probe stability");
    expect(wrapper.text()).toContain("90.0%");
    expect(wrapper.text()).toContain("123 ms");
    expect(wrapper.text()).toContain("10.5 ms");
    expect(wrapper.text()).toContain("probe failed");
    expect(getTrafficSpeed).toHaveBeenCalledWith(60, expect.anything());
    expect(getObservatoryStats).toHaveBeenCalledWith(60, expect.anything());
  });
});
