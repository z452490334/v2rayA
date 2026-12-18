// @vitest-environment happy-dom
import { describe, expect, test } from "vitest";
import type { Touch, TrafficDay } from "@/api/types";
import {
  buildTrafficHistory,
  trafficNodeRows,
  trafficSpeedPoints,
} from "./model";

function sequentialDays(count: number): TrafficDay[] {
  return Array.from({ length: count }, (_, i) => ({
    day: String(i + 1).padStart(2, "0"),
    up: i + 1,
    down: (i + 1) * 2,
  }));
}

describe("traffic history", () => {
  test("keeps the last seven days or thirty days", () => {
    const days = sequentialDays(31);
    expect(buildTrafficHistory(days, "week").map((d) => d.key)).toEqual([
      "25",
      "26",
      "27",
      "28",
      "29",
      "30",
      "31",
    ]);
    const month = buildTrafficHistory(days, "month");
    expect(month).toHaveLength(30);
    expect(month[0].key).toBe("02");
    expect(month[month.length - 1].key).toBe("31");
  });

  test("sums the last twelve months and drops the partial month before them", () => {
    const days: TrafficDay[] = [
      { day: "2025-12-31", up: 100, down: 200 },
      { day: "2026-01-10", up: 1, down: 2 },
      { day: "2026-01-20", up: 3, down: 4 },
      ...Array.from({ length: 11 }, (_, i) => ({
        day: `2026-${String(i + 2).padStart(2, "0")}-10`,
        up: i + 5,
        down: (i + 5) * 2,
      })),
    ];
    const year = buildTrafficHistory(days, "year");
    expect(year).toHaveLength(12);
    expect(year[0]).toEqual({
      key: "2026-01",
      label: "2026-01",
      up: 4,
      down: 6,
    });
    expect(year[year.length - 1].key).toBe("2026-12");
  });
});

describe("traffic speed", () => {
  test("turns minute bytes into average bytes per second", () => {
    expect(
      trafficSpeedPoints([
        {
          minute: "2026-12-18 15:00",
          up: 600,
          down: 1200,
          upPeak: 20,
          downPeak: 40,
        },
      ]),
    ).toEqual([
      {
        key: "2026-12-18 15:00",
        label: "2026-12-18 15:00",
        up: 10,
        down: 20,
      },
    ]);
  });
});

describe("traffic by node", () => {
  const touch: Touch = {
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
  };

  test("names a known node and keeps the group", () => {
    const [row] = trafficNodeRows(
      [
        {
          tag: "『Tokyo』",
          which: { _type: "server", id: 1, outbound: "proxy" },
          up: 1,
          down: 2,
          upTotal: 10,
          downTotal: 20,
        },
      ],
      touch,
    );
    expect(row.name).toBe("Tokyo");
    expect(row.group).toBe("proxy");
    expect(row.downTotal).toBe(20);
  });

  test("falls back to the tag, drops the group wrapper, and sorts by total", () => {
    const rows = trafficNodeRows(
      [
        {
          tag: "『unknown』",
          up: 1,
          down: 2,
          upTotal: 10,
          downTotal: 20,
        },
        {
          tag: "Tokyo",
          which: { _type: "server", id: 1, outbound: "proxy" },
          up: 1,
          down: 2,
          upTotal: 100,
          downTotal: 200,
        },
      ],
      touch,
    );
    expect(rows.map((r) => r.name)).toEqual(["Tokyo", "unknown"]);
    expect(rows[1].group).toBe("");
  });
});
