<script setup lang="ts">
import { computed, inject, nextTick, onMounted, ref, watch } from 'vue'
import type { Exchange } from '@/shared/api'
import CandlesChartViewport from '@/shared/ui/candles-chart/ui/CandlesChartViewport.vue'
import type { TwapMarkerEntry } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import { useAppMiniChartController } from '@/pages/app/model/useAppMiniChartController'
import { ChartDrawingsKey } from '@/pages/app/model/useChartDrawings'
import { ChartFeedbackKey } from '@/pages/app/model/useChartFeedback'

import { UiTermSpinner } from '@/shared/ui/terminal'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'


interface Props {
  exchange: Exchange
  symbol: string
  timeframe: Timeframe
  tickSize: string | null
  showMarketLevels: boolean
  showDensities: boolean
  showBreakoutLevels: boolean
  showImpulseBoxes: boolean
  minImpulseVolumeUsd: number
  densitiesBaseAsset?: string | null
  twapEntries?: TwapMarkerEntry[]
  algoEntries?: AlgoSeriesEntry[]
  isExpanded?: boolean
}

const props = defineProps<Props>()

const chartShowVolume = inject<import('vue').Ref<boolean>>('chartShowVolume', ref(false))

const drawings = inject(ChartDrawingsKey, null)
const feedback = inject(ChartFeedbackKey, null)

const {
  chartVariant,
  isSeconds,
  candles,
  levels,
  densityItems,
  impulseBoxes,
  impulseBoxIntervalSeconds,
  onChartLogicalRangeChange,
  isLoading,
  hasError,
  candleCountdownText,
} = useAppMiniChartController(props)

const hideChartIndicator = inject<() => void>('hideChartIndicator', () => {})

const onIndicatorRemove = (): void => {
  hideChartIndicator()
}

const pendingTrendLineProp = computed(() => {
  if (!drawings) return null
  const start = drawings.pendingTrendLineStart.value
  if (!start) return null
  return { startTime: start.time, startPrice: start.price, color: drawings.activeColor.value, extendLeft: drawings.activeExtendLeft.value, extendRight: drawings.activeExtendRight.value }
})

watch(
  candles,
  (next) => {
    if (!feedback) return
    const last = next[next.length - 1]
    if (!last) {
      feedback.lastClose.value = null
      feedback.lastCandleTimeMs.value = null
      feedback.lastVolumeBase.value = null
      return
    }
    feedback.lastClose.value = Number.isFinite(last.close) ? last.close : null
    feedback.lastCandleTimeMs.value = last.time * 1000
    feedback.lastVolumeBase.value = typeof last.volume === 'number' && Number.isFinite(last.volume) ? last.volume : null
  },
  { immediate: true, deep: false },
)

watch(
  impulseBoxIntervalSeconds,
  (v) => {
    if (feedback) feedback.barIntervalSeconds.value = v
  },
  { immediate: true },
)

const onHoveredVolumeUsd = (value: number | null): void => {
  if (feedback) feedback.hoveredVolumeUsd.value = value
}

const onPriceScaleWidth = (value: number): void => {
  if (feedback) feedback.priceScaleWidth.value = value
}
</script>

<template>
  <div class="app-mini-chart">
    <CandlesChartViewport
      class="app-mini-chart__viewport"
      :candles="candles"
      :show-pane-controls="props.isExpanded === true"
      :show-volume="chartShowVolume"
      :levels="feedback?.levels.value ?? levels"
      :densities="feedback?.densityItems.value ?? densityItems"
      :impulse-boxes="feedback?.impulseBoxes.value ?? impulseBoxes"
      :markers="feedback?.markers.value ?? []"
      :impulse-box-interval-seconds="impulseBoxIntervalSeconds"
      :seconds-visible="isSeconds"
      :tick-size="props.tickSize"
      :variant="chartVariant"
      :drawings="drawings?.drawings.value ?? []"
      :server-trend-lines="feedback?.trendLines.value ?? []"
      :drawing-mode="drawings?.drawingMode.value ?? null"
      :pending-trend-line="pendingTrendLineProp"
      :selected-drawing-id="drawings?.selectedDrawingId.value ?? null"
      :magnet-mode="drawings?.effectiveMagnetMode.value ?? 'off'"
      :candle-countdown-text="candleCountdownText"
      :funding-marker="feedback?.fundingMarker.value ?? null"
      :twap-entries="props.twapEntries ?? []"
      :algo-entries="props.algoEntries ?? []"
      :twap-slice-reference="feedback?.twapSliceReference.value ?? null"
      :left-overlay-rects="feedback?.leftOverlayRects.value ?? []"
      @logical-range-change="onChartLogicalRangeChange"
      @indicator-remove="onIndicatorRemove"
      @chart-click="drawings?.handleChartClick($event.time, $event.price)"
      @chart-right-click="drawings?.handleChartRightClick($event.time, $event.price)"
      @drawing-right-click="drawings?.handleDrawingRightClick($event)"
      @cancel-pending-drawing="drawings?.cancelDrawing()"
      @drawing-select="drawings?.selectDrawing($event)"
      @drawing-click-action="drawings?.handleDrawingClickAction($event)"
      @anchor-drag-move="drawings?.handleAnchorDragMove($event.drawingId, $event.anchor, $event.time, $event.price)"
      @anchor-drag-end="drawings?.handleAnchorDragEnd($event.drawingId)"
      @ruler-done="drawings?.drawingMode.value === 'ruler' ? drawings?.cancelDrawing() : undefined"
      @hovered-volume-usd="onHoveredVolumeUsd"
      @price-scale-width="onPriceScaleWidth"
    />
    <div
      v-if="isLoading"
      class="app-mini-chart__state"
      data-testid="mini-chart-loading"
    >
      <UiTermSpinner :size="22" />
    </div>
    <div
      v-else-if="hasError"
      class="app-mini-chart__state"
    >
      Не удалось загрузить график
    </div>
  </div>
</template>

<style lang="scss" scoped>
.app-mini-chart {
  position: relative;
  width: 100%;
  height: 100%;

  &__viewport {
    width: 100%;
    height: 100%;
  }

  &__state {
    position: absolute;
    inset: 0;
    z-index: 3;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--app-muted);
    font-size: 12px;
  }
}
</style>
