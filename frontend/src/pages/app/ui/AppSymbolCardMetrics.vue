<script setup lang="ts">
import { computed, inject, ref } from 'vue'
import FloatingTooltip from '@/shared/ui/tooltip/ui/FloatingTooltip.vue'
import { useFloatingTooltip } from '@/shared/ui/tooltip/model/useFloatingTooltip'
import { GlobalChartSettingsKey, type GlobalChartSettings } from '../model/useGlobalChartSettings'
import { formatCorrelation, formatNatr, formatRange5m, formatSignedPercent, formatTradesCount, formatVolumeShort } from '../model/format'
import type { AppGridItem } from '../model/types'

interface Props {
  item: AppGridItem
  getChangeClass: (value: number) => string
  onChart?: boolean
}

const props = defineProps<Props>()

const { tooltip, showTooltip, hideTooltip } = useFloatingTooltip()

const globalChartSettings = inject<GlobalChartSettings | null>(GlobalChartSettingsKey, null)

const showChange24h = computed(() => globalChartSettings?.showChange24h.value ?? true)
const showNatr = computed(() => globalChartSettings?.showNatr.value ?? true)
const showNatr1m30 = computed(() => globalChartSettings?.showNatr1m30.value ?? true)
const showNatr5m14 = computed(() => globalChartSettings?.showNatr5m14.value ?? true)
const showRange5m = computed(() => globalChartSettings?.showRange5m.value ?? true)
const showCorrelation = computed(() => globalChartSettings?.showCorrelation.value ?? true)
const showTradesCount = computed(() => globalChartSettings?.showTradesCount.value ?? true)
const showVolume24h = computed(() => globalChartSettings?.showVolume24h.value ?? true)

const rootRef = ref<HTMLElement | null>(null)

defineExpose({ rootRef })
</script>

<template>
  <div
    ref="rootRef"
    class="app-page__cell-metrics"
    :class="{ 'app-page__cell-metrics_on-chart': props.onChart }"
  >
    <span
      v-if="showChange24h"
      class="app-page__change app-page__metric_tip"
      :class="props.getChangeClass(props.item.change24hPercent)"
      @mouseenter="showTooltip($event, 'Изменение цены за 24 часа')"
      @mouseleave="hideTooltip"
    >
      {{ formatSignedPercent(props.item.change24hPercent) }}
    </span>
    <span
      v-if="showNatr"
      class="app-page__metric app-page__metric_tip app-page__metric_natr"
      @mouseenter="showTooltip($event, 'NATR(15): средний True Range за 15 последних 1-минутных свечей, в % от текущей цены')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatNatr(props.item.natr) }}</span>
    </span>
    <span
      v-if="showNatr1m30"
      class="app-page__metric app-page__metric_tip app-page__metric_natr1m30"
      @mouseenter="showTooltip($event, 'NATR 1м/30: средний True Range за 30 последних 1-минутных свечей, в % от текущей цены')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatNatr(props.item.natr1m30) }}</span>
    </span>
    <span
      v-if="showNatr5m14"
      class="app-page__metric app-page__metric_tip app-page__metric_natr5m14"
      @mouseenter="showTooltip($event, 'NATR 5м/14: средний True Range за 14 последних 5-минутных свечей, в % от текущей цены')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatNatr(props.item.natr5m14) }}</span>
    </span>
    <span
      v-if="showRange5m"
      class="app-page__metric app-page__metric_tip app-page__metric_range"
      @mouseenter="showTooltip($event, 'Range 5m — ценовой диапазон за 5 минут')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatRange5m(props.item.range5m) }}</span>
    </span>
    <span
      v-if="showCorrelation"
      class="app-page__metric app-page__metric_tip app-page__metric_correlation"
      @mouseenter="showTooltip($event, 'Корреляция с BTC')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatCorrelation(props.item.correlation) }}</span>
    </span>
    <span
      v-if="showTradesCount"
      class="app-page__metric app-page__metric_tip app-page__metric_trades"
      @mouseenter="showTooltip($event, 'Количество сделок за 24 часа')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatTradesCount(props.item.tradeCount24h) }}</span>
    </span>
    <span
      v-if="showVolume24h"
      class="app-page__metric app-page__metric_tip app-page__metric_volume"
      @mouseenter="showTooltip($event, 'Суточный объём торгов в $')"
      @mouseleave="hideTooltip"
    >
      <span class="app-page__metric-value">{{ formatVolumeShort(props.item.volumeUsd) }}$</span>
    </span>
    <FloatingTooltip
      v-if="tooltip"
      :text="tooltip.text"
      :x="tooltip.x"
      :y="tooltip.y"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__cell-metrics {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    overflow: hidden;
    font-family: var(--app-font-terminal);
    font-size: 11px;
  }

  & .app-page__metric-value {
    color: inherit;
    font-variant-numeric: tabular-nums;
  }

  & .app-page__change_positive {
    color: var(--app-success);
  }

  & .app-page__change_negative {
    color: var(--app-danger);
  }

  & .app-page__change_neutral {
    color: var(--app-muted);
  }

  & .app-page__cell-metrics .app-page__change,
  & .app-page__metric {
    --chip-color: var(--app-text);

    display: inline-flex;
    align-items: center;
    height: 22px;
    padding: 0 5px;
    border: 1px solid color-mix(in srgb, var(--chip-color), transparent 55%);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--chip-color) 10%, var(--app-bg));
    color: var(--chip-color);
    font-size: 11px;
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }

  & .app-page__cell-metrics .app-page__change_positive {
    --chip-color: var(--app-success);
  }

  & .app-page__cell-metrics .app-page__change_negative {
    --chip-color: var(--app-danger);
  }

  & .app-page__cell-metrics .app-page__change_neutral {
    --chip-color: var(--app-muted);
  }

  & .app-page__metric_tip {
    cursor: default;
  }

  & .app-page__metric_natr {
    --chip-color: var(--app-metric-natr);
  }

  & .app-page__metric_natr1m30 {
    --chip-color: var(--app-metric-natr1m30);
  }

  & .app-page__metric_natr5m14 {
    --chip-color: var(--app-metric-natr5m14);
  }

  & .app-page__metric_range {
    --chip-color: var(--app-metric-range);
  }

  & .app-page__metric_correlation {
    --chip-color: var(--app-metric-correlation);
  }

  & .app-page__metric_trades {
    --chip-color: var(--app-metric-trades);
  }

  & .app-page__metric_volume {
    --chip-color: var(--app-metric-volume);
  }

  & .app-page__cell-metrics_on-chart {
    flex-wrap: wrap;
    gap: 4px;
    overflow: visible;
    pointer-events: auto;

    & .app-page__change,
    & .app-page__metric {
      height: 19px;
      padding: 0 5px;
      font-size: 10.5px;
      background: color-mix(in srgb, color-mix(in srgb, var(--chip-color) 12%, var(--app-bg)) 55%, transparent);
    }
  }
}
</style>
