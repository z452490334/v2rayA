<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { mdiChartLine, mdiRefresh, mdiServerNetworkOutline } from "@mdi/js";
import TrafficChart from "@/components/TrafficChart.vue";
import TrafficHistoryChart from "@/components/TrafficHistoryChart.vue";
import { formatBytes, formatRate } from "@/lib/format";
import { useTrafficView } from "./traffic/model";

defineOptions({ name: "TrafficView" });
const { t } = useI18n();
const {
  live,
  stats,
  speed,
  speedPoints,
  speedWindow,
  probeRows,
  error,
  loading,
  range,
  history,
  rows,
  refresh,
} = useTrafficView();
const hasHistory = computed(() =>
  history.value.some((point) => point.up + point.down > 0),
);
const speedSummary = computed(() => speed.value?.summary ?? null);
const ranges = computed(() => [
  { value: "week", title: t("traffic.week") },
  { value: "month", title: t("traffic.month") },
  { value: "year", title: t("traffic.year") },
]);
const speedWindows = computed(() => [
  { value: 60, title: t("traffic.lastHour") },
  { value: 360, title: t("traffic.last6Hours") },
  { value: 1440, title: t("traffic.last24Hours") },
]);
function percent(value: number): string {
  return `${(value * 100).toFixed(1)}%`;
}
defineExpose({ sync: refresh });
</script>

<template>
  <div class="traffic-page">
    <v-alert v-if="error" type="error" variant="tonal" class="mb-0">{{
      error
    }}</v-alert>
    <div class="traffic-page__top">
      <v-card color="surface-container-low" rounded="xl" class="pa-4">
        <div class="d-flex align-center flex-wrap ga-2 mb-3">
          <v-icon :icon="mdiChartLine" size="20" color="on-surface-variant" />
          <h2 class="md3-title-small flex-grow-1">
            {{ t("dashboard.networkSpeed") }}
          </h2>
          <div class="d-flex flex-wrap ga-4 md3-label-large" dir="ltr">
            <span
              :aria-label="`${t('traffic.download')}: ${formatRate(live.down.value)}`"
              >↓ {{ formatRate(live.down.value) }}</span
            >
            <span
              :aria-label="`${t('traffic.upload')}: ${formatRate(live.up.value)}`"
              >↑ {{ formatRate(live.up.value) }}</span
            >
          </div>
        </div>
        <div class="traffic-page__live-chart">
          <TrafficChart
            :down="live.downSeries.value"
            :up="live.upSeries.value"
          />
        </div>
      </v-card>

      <v-card color="surface-container-low" rounded="xl" class="pa-4">
        <div class="d-flex align-center ga-2 mb-3">
          <v-icon :icon="mdiChartLine" size="20" color="on-surface-variant" />
          <h2 class="md3-title-small">{{ t("dashboard.trafficUsage") }}</h2>
        </div>
        <div class="traffic-page__totals">
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.today") }}
            </p>
            <p
              class="md3-title-large traffic-page__total ma-0"
              dir="ltr"
              :aria-label="`${t('traffic.download')}: ${stats ? formatBytes(stats.today.down) : '—'}, ${t('traffic.upload')}: ${stats ? formatBytes(stats.today.up) : '—'}`"
            >
              ↓
              {{ stats ? formatBytes(stats.today.down) : "—" }} ↑
              {{ stats ? formatBytes(stats.today.up) : "—" }}
            </p>
          </div>
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.lifetime") }}
            </p>
            <p
              class="md3-title-large traffic-page__total ma-0"
              dir="ltr"
              :aria-label="`${t('traffic.download')}: ${stats ? formatBytes(stats.total.down) : '—'}, ${t('traffic.upload')}: ${stats ? formatBytes(stats.total.up) : '—'}`"
            >
              ↓
              {{ stats ? formatBytes(stats.total.down) : "—" }} ↑
              {{ stats ? formatBytes(stats.total.up) : "—" }}
            </p>
          </div>
        </div>
      </v-card>
    </div>

    <v-card color="surface-container-low" rounded="xl" class="pa-4">
      <div class="d-flex flex-wrap align-center ga-2 mb-3">
        <h2 class="md3-title-small flex-grow-1">
          {{ t("traffic.history") }}
        </h2>
        <v-btn
          variant="text"
          :icon="mdiRefresh"
          :loading="loading"
          :aria-label="t('traffic.refresh')"
          @click="refresh"
        />
        <v-btn-toggle
          v-model="range"
          mandatory
          divided
          density="compact"
          variant="outlined"
          rounded="xl"
          selected-class="bg-secondary-container text-on-secondary-container"
          :aria-label="t('traffic.history')"
        >
          <v-btn
            v-for="option in ranges"
            :key="option.value"
            :value="option.value"
            size="small"
          >
            {{ option.title }}
          </v-btn>
        </v-btn-toggle>
      </div>
      <div
        v-if="loading && !stats"
        class="traffic-page__empty md3-body-medium text-on-surface-variant"
      >
        {{ t("traffic.loading") }}
      </div>
      <template v-else>
        <template v-if="hasHistory">
          <div class="traffic-page__history-chart">
            <TrafficHistoryChart :points="history" />
          </div>
          <div
            class="d-flex justify-space-between md3-label-small text-on-surface-variant"
            dir="ltr"
          >
            <span>{{ history[0].label }}</span>
            <span>{{ history[history.length - 1].label }}</span>
          </div>
        </template>
        <div
          v-else
          class="traffic-page__empty md3-body-medium text-on-surface-variant"
        >
          {{ t("traffic.noData") }}
        </div>
      </template>
    </v-card>

    <v-card color="surface-container-low" rounded="xl" class="pa-4">
      <div class="d-flex flex-wrap align-center ga-2 mb-3">
        <v-icon :icon="mdiChartLine" size="20" color="on-surface-variant" />
        <h2 class="md3-title-small flex-grow-1">
          {{ t("traffic.speedStability") }}
        </h2>
        <v-btn-toggle
          v-model="speedWindow"
          mandatory
          divided
          density="compact"
          variant="outlined"
          rounded="xl"
          selected-class="bg-secondary-container text-on-secondary-container"
          :aria-label="t('traffic.speedStability')"
        >
          <v-btn
            v-for="option in speedWindows"
            :key="option.value"
            :value="option.value"
            size="small"
          >
            {{ option.title }}
          </v-btn>
        </v-btn-toggle>
      </div>
      <div
        v-if="loading && !speed"
        class="traffic-page__empty md3-body-medium text-on-surface-variant"
      >
        {{ t("traffic.loading") }}
      </div>
      <template v-else-if="speedSummary && speedSummary.activeMinutes > 0">
        <div class="traffic-page__speed-chart">
          <TrafficHistoryChart :points="speedPoints" rate />
        </div>
        <div
          class="d-flex justify-space-between md3-label-small text-on-surface-variant"
          dir="ltr"
        >
          <span>{{ speedPoints[0]?.label }}</span>
          <span>{{ speedPoints[speedPoints.length - 1]?.label }}</span>
        </div>
        <div class="traffic-page__stats">
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.average") }}
            </p>
            <p class="md3-body-medium ma-0" dir="ltr">
              ↓ {{ formatRate(speedSummary.avgDown) }} ↑
              {{ formatRate(speedSummary.avgUp) }}
            </p>
          </div>
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.peak") }}
            </p>
            <p class="md3-body-medium ma-0" dir="ltr">
              ↓ {{ formatRate(speedSummary.peakDown) }} ↑
              {{ formatRate(speedSummary.peakUp) }}
            </p>
          </div>
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.volatility") }}
            </p>
            <p class="md3-body-medium ma-0">
              {{ percent(speedSummary.volatility) }}
            </p>
          </div>
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.activeMinutes") }}
            </p>
            <p class="md3-body-medium ma-0">{{ speedSummary.activeMinutes }}</p>
          </div>
          <div>
            <p class="md3-label-medium text-on-surface-variant ma-0">
              {{ t("traffic.lowSpeedMinutes") }}
            </p>
            <p class="md3-body-medium ma-0">
              {{ speedSummary.lowSpeedMinutes }}
            </p>
          </div>
        </div>
        <p class="md3-body-small text-on-surface-variant mt-3 mb-0">
          {{ t("traffic.speedNote") }}
        </p>
      </template>
      <div
        v-else
        class="traffic-page__empty md3-body-medium text-on-surface-variant"
      >
        {{ t("traffic.noData") }}
      </div>
    </v-card>

    <v-card color="surface-container-low" rounded="xl" class="pa-4">
      <div class="d-flex align-center ga-2 mb-1">
        <v-icon
          :icon="mdiServerNetworkOutline"
          size="20"
          color="on-surface-variant"
        />
        <h2 class="md3-title-small">{{ t("traffic.byNode") }}</h2>
      </div>
      <p class="md3-body-small text-on-surface-variant mt-1 mb-3">
        {{ t("traffic.sessionNote") }}
      </p>
      <div class="traffic-page__table">
        <v-table v-if="rows.length" density="compact">
          <thead>
            <tr>
              <th>{{ t("traffic.node") }}</th>
              <th>{{ t("traffic.group") }}</th>
              <th>{{ t("traffic.download") }}</th>
              <th>{{ t("traffic.upload") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.key">
              <td>{{ row.name }}</td>
              <td>{{ row.group || "—" }}</td>
              <td dir="ltr">
                <div class="md3-body-medium">{{ formatRate(row.down) }}</div>
                <div class="md3-label-small text-on-surface-variant">
                  {{
                    t("traffic.total", { value: formatBytes(row.downTotal) })
                  }}
                </div>
              </td>
              <td dir="ltr">
                <div class="md3-body-medium">{{ formatRate(row.up) }}</div>
                <div class="md3-label-small text-on-surface-variant">
                  {{ t("traffic.total", { value: formatBytes(row.upTotal) }) }}
                </div>
              </td>
            </tr>
          </tbody>
        </v-table>
        <div
          v-else
          class="traffic-page__empty md3-body-medium text-on-surface-variant"
        >
          {{ t("traffic.noData") }}
        </div>
      </div>
    </v-card>

    <v-card color="surface-container-low" rounded="xl" class="pa-4">
      <div class="d-flex align-center ga-2 mb-1">
        <v-icon
          :icon="mdiServerNetworkOutline"
          size="20"
          color="on-surface-variant"
        />
        <h2 class="md3-title-small">{{ t("traffic.probeStability") }}</h2>
      </div>
      <p class="md3-body-small text-on-surface-variant mt-1 mb-3">
        {{ t("traffic.probeNote") }}
      </p>
      <div class="traffic-page__table">
        <v-table v-if="probeRows.length" density="compact">
          <thead>
            <tr>
              <th>{{ t("traffic.node") }}</th>
              <th>{{ t("traffic.group") }}</th>
              <th>{{ t("traffic.probeSuccess") }}</th>
              <th>{{ t("traffic.probeDelay") }}</th>
              <th>{{ t("traffic.probeJitter") }}</th>
              <th>{{ t("traffic.probeError") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in probeRows" :key="row.key">
              <td>{{ row.name }}</td>
              <td>{{ row.outbound || "—" }}</td>
              <td dir="ltr">
                <div>{{ percent(row.successRate) }}</div>
                <div class="md3-label-small text-on-surface-variant">
                  {{ row.failures }} / {{ row.probes }}
                </div>
              </td>
              <td dir="ltr">
                {{
                  row.failures < row.probes
                    ? `${Math.round(row.avgDelay)} ms`
                    : "—"
                }}
              </td>
              <td dir="ltr">
                {{
                  row.failures < row.probes
                    ? `${row.jitter.toFixed(1)} ms`
                    : "—"
                }}
              </td>
              <td>
                <span
                  class="traffic-page__error"
                  :title="row.lastError || undefined"
                  >{{ row.lastError || "—" }}</span
                >
              </td>
            </tr>
          </tbody>
        </v-table>
        <div
          v-else
          class="traffic-page__empty md3-body-medium text-on-surface-variant"
        >
          {{ t("traffic.noData") }}
        </div>
      </div>
    </v-card>
  </div>
</template>

<style scoped>
.traffic-page {
  display: grid;
  gap: 16px;
}
.traffic-page__top {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr);
}
.traffic-page__live-chart {
  height: 96px;
}
.traffic-page__history-chart {
  height: 180px;
}
.traffic-page__speed-chart {
  height: 140px;
}
.traffic-page__stats {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  margin-top: 16px;
}
.traffic-page__totals {
  display: grid;
  gap: 16px;
}
.traffic-page__total {
  overflow-wrap: anywhere;
}
.traffic-page__table {
  overflow-x: auto;
}
.traffic-page__error {
  display: block;
  max-width: 360px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.traffic-page__empty {
  padding: 32px 0;
  text-align: center;
}
@media (max-width: 900px) {
  .traffic-page__top {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
