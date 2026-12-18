// @vitest-environment happy-dom
import { afterEach, describe, expect, test } from "vitest";
import type { VueWrapper } from "@vue/test-utils";
import { mountWithApp } from "@/test/mount";
import TrafficHistoryChart from "./TrafficHistoryChart.vue";

let wrapper: VueWrapper | undefined;

afterEach(() => wrapper?.unmount());

describe("traffic history chart", () => {
  test("draws download and upload segments with a title for every point", () => {
    const points = [
      { label: "2026-01-01", up: 512, down: 1024 },
      { label: "2026-01-02", up: 0, down: 2048 },
    ];
    wrapper = mountWithApp(TrafficHistoryChart, { props: { points } });
    expect(wrapper.findAll("rect")).toHaveLength(4);
    const titles = wrapper.findAll("title").map((title) => title.text());
    expect(titles[0]).toContain("2026-01-01");
    expect(titles[0]).toContain("↓ 1.0 KiB");
    expect(titles[0]).toContain("↑ 512.0 B");
    expect(wrapper.get("svg").attributes("aria-label")).toBe(
      "Download / Upload",
    );
  });

  test("formats the bars as rates when asked", () => {
    wrapper = mountWithApp(TrafficHistoryChart, {
      props: {
        points: [{ label: "15:00", up: 512, down: 1024 }],
        rate: true,
      },
    });
    const title = wrapper.get("title").text();
    expect(title).toContain("↓ 1.0 KiB/s");
    expect(title).toContain("↑ 512.0 B/s");
  });
});
