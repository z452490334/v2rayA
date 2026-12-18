<script setup lang="ts">
// Daily, monthly, or per-minute traffic totals as stacked bars: download
// below, upload above, on one scale that uses the full plot. Each bar carries
// its figures as a title for pointer and assistive access.
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { formatBytes, formatRate } from "@/lib/format";

const props = defineProps<{
  points: { label: string; up: number; down: number }[];
  rate?: boolean;
}>();
const { t } = useI18n();
const width = 100;
const height = 40;

const bars = computed(() => {
  const max = Math.max(1, ...props.points.map((p) => p.up + p.down));
  const step = width / Math.max(1, props.points.length);
  const barWidth = step * 0.72;
  const format = props.rate ? formatRate : formatBytes;
  return props.points.map((point, index) => {
    const total = point.up + point.down;
    const barHeight = (total / max) * height;
    const downHeight = total > 0 ? (point.down / total) * barHeight : 0;
    return {
      key: point.label,
      x: index * step + (step - barWidth) / 2,
      width: barWidth,
      downY: height - downHeight,
      downHeight,
      upY: height - barHeight,
      upHeight: barHeight - downHeight,
      title: `${point.label}: ↓ ${format(point.down)} ↑ ${format(point.up)}`,
    };
  });
});
</script>

<template>
  <div class="traffic-history-chart">
    <svg
      :viewBox="`0 0 ${width} ${height}`"
      preserveAspectRatio="none"
      class="traffic-history-chart__plot"
      role="img"
      :aria-label="`${t('traffic.download')} / ${t('traffic.upload')}`"
    >
      <g v-for="bar in bars" :key="bar.key">
        <title>{{ bar.title }}</title>
        <rect
          :x="bar.x"
          :y="bar.downY"
          :width="bar.width"
          :height="bar.downHeight"
          class="traffic-history-chart__down"
        />
        <rect
          :x="bar.x"
          :y="bar.upY"
          :width="bar.width"
          :height="bar.upHeight"
          class="traffic-history-chart__up"
        />
      </g>
    </svg>
    <div class="traffic-history-chart__legend md3-label-small">
      <span
        ><i
          class="traffic-history-chart__dot traffic-history-chart__dot--down"
        />
        {{ t("traffic.download") }}</span
      >
      <span
        ><i class="traffic-history-chart__dot traffic-history-chart__dot--up" />
        {{ t("traffic.upload") }}</span
      >
    </div>
  </div>
</template>

<style scoped>
.traffic-history-chart {
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
}
.traffic-history-chart__plot {
  display: block;
  width: 100%;
  flex: 1;
  min-height: 0;
  overflow: visible;
}
.traffic-history-chart__down {
  fill: rgb(var(--v-theme-primary));
}
.traffic-history-chart__up {
  fill: rgb(var(--v-theme-tertiary));
}
.traffic-history-chart__legend {
  display: flex;
  gap: 16px;
  color: rgb(var(--v-theme-on-surface-variant));
}
.traffic-history-chart__dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-inline-end: 4px;
}
.traffic-history-chart__dot--down {
  background: rgb(var(--v-theme-primary));
}
.traffic-history-chart__dot--up {
  background: rgb(var(--v-theme-tertiary));
}
</style>
