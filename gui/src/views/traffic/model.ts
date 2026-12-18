import {
  computed,
  onMounted,
  onScopeDispose,
  ref,
  shallowRef,
  watch,
} from "vue";
import {
  getObservatoryStats,
  getTouch,
  getTrafficSpeed,
  getTrafficStats,
} from "@/api";
import { errorText } from "@/api/errors";
import type {
  ObservatoryNodeStat,
  ObservatoryStats,
  Touch,
  TrafficDay,
  TrafficOutbound,
  TrafficSpeedMinute,
  TrafficSpeedStats,
  TrafficStats,
} from "@/api/types";
import { useTraffic } from "@/composables/useTraffic";
import { locate, whichKey } from "@/views/nodes/model";

export type TrafficRange = "week" | "month" | "year";
export type TrafficSpeedWindow = 60 | 360 | 1440;

export interface TrafficHistoryPoint {
  key: string;
  label: string;
  up: number;
  down: number;
}

export interface NodeTrafficRow {
  key: string;
  name: string;
  group: string;
  up: number;
  down: number;
  upTotal: number;
  downTotal: number;
}

export interface NodeProbeRow extends ObservatoryNodeStat {
  key: string;
  name: string;
}

/** buildTrafficHistory keeps the last seven or thirty days, or sums the last twelve months. */
export function buildTrafficHistory(
  days: TrafficDay[],
  range: TrafficRange,
): TrafficHistoryPoint[] {
  const points = days.map((day) => ({
    key: day.day,
    label: day.day,
    up: day.up,
    down: day.down,
  }));
  if (range === "week") return points.slice(-7);
  if (range === "month") return points.slice(-30);
  const months = new Map<string, TrafficHistoryPoint>();
  for (const point of points) {
    const key = point.key.slice(0, 7);
    const month = months.get(key);
    if (month) {
      month.up += point.up;
      month.down += point.down;
    } else {
      months.set(key, { key, label: key, up: point.up, down: point.down });
    }
  }
  return [...months.values()].slice(-12);
}

/** trafficSpeedPoints turns each minute's bytes into the average bytes per second. */
export function trafficSpeedPoints(
  minutes: TrafficSpeedMinute[],
): TrafficHistoryPoint[] {
  return minutes.map((minute) => ({
    key: minute.minute,
    label: minute.minute,
    up: minute.up / 60,
    down: minute.down / 60,
  }));
}

export function trafficNodeName(tag: string): string {
  const wrapped = /^『(.*)』$/.exec(tag);
  return wrapped ? wrapped[1] : tag;
}

/** trafficNodeRows names each outbound the core reports, newest totals first. */
export function trafficNodeRows(
  outbounds: TrafficOutbound[],
  touch: Touch | null,
): NodeTrafficRow[] {
  return outbounds
    .map((outbound) => {
      const row =
        outbound.which && touch ? locate(touch, outbound.which) : null;
      const identity = outbound.which
        ? `${whichKey(outbound.which)}|${outbound.which.outbound ?? ""}`
        : "";
      return {
        key: `${identity}|${outbound.tag}`,
        name: row?.name ?? trafficNodeName(outbound.tag),
        group: outbound.which?.outbound ?? "",
        up: outbound.up,
        down: outbound.down,
        upTotal: outbound.upTotal,
        downTotal: outbound.downTotal,
      };
    })
    .sort(
      (a, b) =>
        b.downTotal + b.upTotal - (a.downTotal + a.upTotal) ||
        (a.name < b.name ? -1 : a.name > b.name ? 1 : 0),
    );
}

export function useTrafficView() {
  const live = useTraffic();
  const stats = ref<TrafficStats | null>(null);
  const speed = ref<TrafficSpeedStats | null>(null);
  const observatory = ref<ObservatoryStats | null>(null);
  const touch = shallowRef<Touch | null>(null);
  const error = ref("");
  const loading = ref(true);
  const range = ref<TrafficRange>("month");
  const speedWindow = ref<TrafficSpeedWindow>(60);
  const probe = new AbortController();
  let timer: ReturnType<typeof setInterval> | undefined;
  let serial = 0;

  async function load() {
    const request = ++serial;
    try {
      const [nextStats, nextTouch, nextSpeed, nextObservatory] =
        await Promise.all([
          getTrafficStats(366, probe.signal),
          getTouch({ signal: probe.signal }),
          getTrafficSpeed(speedWindow.value, probe.signal),
          getObservatoryStats(60, probe.signal),
        ]);
      if (request !== serial || probe.signal.aborted) return;
      stats.value = nextStats;
      touch.value = nextTouch.touch;
      speed.value = nextSpeed;
      observatory.value = nextObservatory;
      error.value = "";
    } catch (e) {
      if (request !== serial || probe.signal.aborted) return;
      error.value = errorText(e);
    } finally {
      if (request === serial) loading.value = false;
    }
  }

  watch(speedWindow, () => void load());
  onMounted(() => {
    void load();
    timer = setInterval(() => void load(), 30_000);
  });
  onScopeDispose(() => {
    serial++;
    probe.abort();
    if (timer) clearInterval(timer);
  });

  const history = computed(() =>
    buildTrafficHistory(stats.value?.days ?? [], range.value),
  );
  const speedPoints = computed(() =>
    trafficSpeedPoints(speed.value?.minutes ?? []),
  );
  const rows = computed(() =>
    trafficNodeRows(live.outbounds.value, touch.value),
  );
  const probeRows = computed<NodeProbeRow[]>(() =>
    (observatory.value?.nodes ?? []).map((node) => ({
      ...node,
      key: `${node.outbound}|${node.tag}`,
      name: trafficNodeName(node.tag),
    })),
  );

  return {
    live,
    stats,
    speed,
    speedPoints,
    speedWindow,
    observatory,
    probeRows,
    touch,
    error,
    loading,
    range,
    history,
    rows,
    refresh: load,
  };
}
