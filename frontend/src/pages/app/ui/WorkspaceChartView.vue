<script setup lang="ts">
import { computed, inject, ref, toRef, watch, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useHotkeys } from '@/shared/composables/useHotkeys'
import { useCandleCountdown } from '@/shared/composables/useCandleCountdown'
import { ensureServerTimeOffsetMs } from '@/shared/api/server-time-offset'
import CandlesChartViewport from '@/shared/ui/candles-chart/ui/CandlesChartViewport.vue'
import type { PaneIndicator } from '@/shared/lib/charts/candles'
import { useChartLevels } from '../model/useChartLevels'
import { useChartTrendLines } from '../model/useChartTrendLines'
import { useChartImpulses } from '../model/useChartImpulses'
import { useAppMiniChartDensities } from '../model/useAppMiniChartDensities'
import { ChartDrawingsKey } from '../model/useChartDrawings'
import { useRealtimeFunding } from '@/shared/composables/useRealtimeFunding'
import { useWorkspaceChartCandles } from '../model/workspace/useWorkspaceChartCandles'
import type { ChartDrawing } from '@/shared/lib/charts/drawings'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'

const TIMEFRAME_SECONDS: Record<Timeframe, number> = {
  '1s': 1,
  '5s': 5,
  '15s': 15,
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '1h': 3600,
  '2h': 7200,
  '4h': 14400,
  '1d': 86400,
}

const props = withDefaults(defineProps<{
  exchange: Exchange
  symbol: string
  baseAsset?: string
  timeframe: Timeframe
  showMarketLevels?: boolean
  showTrendLines?: boolean
  showFunding?: boolean
  showDensities?: boolean
  showImpulses?: boolean
  showCandleVolume?: boolean
  showDrawings?: boolean
  minImpulseVolumeUsd?: number
}>(), {
  baseAsset: '',
  showMarketLevels: false,
  showTrendLines: false,
  showFunding: false,
  showDensities: false,
  showImpulses: false,
  showCandleVolume: false,
  showDrawings: false,
  minImpulseVolumeUsd: 0,
})

const emit = defineEmits<{
  'update:lastPrice': [value: number | null]
  'update:displayVolumeUsd': [value: number | null]
  'update:priceScaleWidth': [value: number]
  'update:serverTrendLines': [lines: ChartDrawing[]]
  'indicator-remove': [indicator: PaneIndicator]
}>()

const exchangeRef = toRef(props, 'exchange')
const symbolRef = toRef(props, 'symbol')
const baseAssetRef = computed<string | null>(() => props.baseAsset || null)
const timeframeRef = toRef(props, 'timeframe')

const showMarketLevelsRef = toRef(props, 'showMarketLevels')
const showTrendLinesRef = toRef(props, 'showTrendLines')
const showBreakoutLevelsRef = computed(() => false)
const showDensitiesRef = toRef(props, 'showDensities')
const showImpulsesRef = toRef(props, 'showImpulses')

const { getTickSize } = useSymbolsData()
const tickSize = computed<string | null>(() => getTickSize(props.exchange, props.symbol))
const instrumentKey = computed(() => `${props.exchange}:${props.symbol}:${props.timeframe}`)

const drawings = inject(ChartDrawingsKey, null)
const wsChartKey = inject<Ref<string>>('wsChartKey')
const { setActiveChart } = useHotkeys()

const onPointerDown = (): void => {
  if (wsChartKey) setActiveChart(wsChartKey.value)
}
const showDrawingsRef = toRef(props, 'showDrawings')

const effectiveDrawings = computed(() =>
  showDrawingsRef.value && drawings ? drawings.drawings.value : [],
)
const effectiveDrawingMode = computed(() =>
  showDrawingsRef.value && drawings ? drawings.drawingMode.value : null,
)
const effectiveSelectedDrawingId = computed(() =>
  showDrawingsRef.value && drawings ? drawings.selectedDrawingId.value : null,
)
const effectiveMagnetMode = computed(() =>
  showDrawingsRef.value && drawings ? drawings.effectiveMagnetMode.value : 'off',
)

const pendingTrendLineProp = computed(() => {
  if (!showDrawingsRef.value || !drawings) return null
  const start = drawings.pendingTrendLineStart.value
  if (!start) return null
  return { startTime: start.time, startPrice: start.price, color: drawings.activeColor.value, extendLeft: drawings.activeExtendLeft.value, extendRight: drawings.activeExtendRight.value }
})

const { levels } = useChartLevels({
  exchange: exchangeRef,
  symbol: symbolRef,
  showMarketLevels: showMarketLevelsRef,
  showBreakoutLevels: showBreakoutLevelsRef,
})

const { impulseBoxes } = useChartImpulses({
  exchange: exchangeRef,
  symbol: symbolRef,
  showImpulseBoxes: showImpulsesRef,
})

const { densityItems } = useAppMiniChartDensities({
  showDensities: showDensitiesRef,
  symbol: symbolRef,
  baseAsset: baseAssetRef,
})

const { getNextFundingTime } = useRealtimeFunding(exchangeRef)

const impulseBoxIntervalSeconds = computed(() => TIMEFRAME_SECONDS[props.timeframe] ?? 60)

const {
  candles,
  isLoading,
  hasError,
  onLogicalRangeChange,
} = useWorkspaceChartCandles({
  exchange: exchangeRef,
  symbol: symbolRef,
  timeframe: timeframeRef,
})


const onIndicatorRemove = (indicator: PaneIndicator): void => {
  emit('indicator-remove', indicator)
}

const lastPrice = computed<number | null>(() => {
  const last = candles.value[candles.value.length - 1]
  return last ? last.close : null
})
watch(lastPrice, (v) => emit('update:lastPrice', v), { immediate: true })

const { trendLines: serverTrendLines } = useChartTrendLines({
  exchange: exchangeRef,
  symbol: symbolRef,
  show: showTrendLinesRef,
  currentPrice: lastPrice,
})
watch(serverTrendLines, (v) => emit('update:serverTrendLines', v), { immediate: true })

const hoveredVolumeUsd = ref<number | null>(null)
const lastCandleVolumeUsd = computed<number | null>(() => {
  const last = candles.value[candles.value.length - 1]
  if (!last) return null
  const v = last.volume
  return typeof v === 'number' && Number.isFinite(v) ? v : null
})
const displayVolumeUsd = computed<number | null>(() =>
  hoveredVolumeUsd.value !== null ? hoveredVolumeUsd.value : lastCandleVolumeUsd.value,
)
watch(displayVolumeUsd, (v) => emit('update:displayVolumeUsd', v), { immediate: true })

const lastCandleTime = computed<number | null>(() => {
  const last = candles.value[candles.value.length - 1]
  return last ? last.time : null
})

const serverOffsetMs = ref<number | null>(null)
watch(exchangeRef, (ex) => {
  ensureServerTimeOffsetMs(ex).then((offset) => {
    serverOffsetMs.value = offset
  }).catch(() => {})
}, { immediate: true })

const { text: candleCountdownText } = useCandleCountdown({
  timeframe: timeframeRef,
  lastCandleTime,
  serverOffsetMs,
})

const fundingMarker = computed(() => {
  if (!props.showFunding) return null
  const fundingTimeMs = getNextFundingTime(props.symbol)
  if (fundingTimeMs === null) return null
  const last = candles.value[candles.value.length - 1]
  if (!last) return null
  return {
    fundingTimeMs,
    lastCandleTimeMs: last.time * 1000,
    barIntervalSeconds: impulseBoxIntervalSeconds.value,
  }
})
</script>

<template>
  <div
    class="workspace-chart-view"
    @pointerdown="onPointerDown"
  >
    <CandlesChartViewport
      class="workspace-chart-view__viewport"
      :candles="candles"
      :show-volume="showCandleVolume"
      :tick-size="tickSize"
      :instrument-key="instrumentKey"
      :levels="levels"
      :server-trend-lines="serverTrendLines"
      :impulse-boxes="impulseBoxes"
      :impulse-box-interval-seconds="impulseBoxIntervalSeconds"
      :densities="densityItems"
      :funding-marker="fundingMarker"
      :candle-countdown-text="candleCountdownText"
      :drawings="effectiveDrawings"
      :drawing-mode="effectiveDrawingMode"
      :pending-trend-line="pendingTrendLineProp"
      :selected-drawing-id="effectiveSelectedDrawingId"
      :magnet-mode="effectiveMagnetMode"
      @logical-range-change="onLogicalRangeChange"
      @indicator-remove="onIndicatorRemove"
      @chart-click="showDrawings && drawings?.handleChartClick($event.time, $event.price)"
      @chart-right-click="showDrawings && drawings?.handleChartRightClick($event.time, $event.price)"
      @drawing-right-click="drawings?.handleDrawingRightClick($event)"
      @cancel-pending-drawing="drawings?.cancelDrawing()"
      @drawing-select="drawings?.selectDrawing($event)"
      @drawing-click-action="drawings?.handleDrawingClickAction($event)"
      @anchor-drag-move="drawings?.handleAnchorDragMove($event.drawingId, $event.anchor, $event.time, $event.price)"
      @anchor-drag-end="drawings?.handleAnchorDragEnd($event.drawingId)"
      @ruler-done="drawings?.drawingMode.value === 'ruler' ? drawings.cancelDrawing() : undefined"
      @hovered-volume-usd="hoveredVolumeUsd = $event"
      @price-scale-width="emit('update:priceScaleWidth', $event)"
    />
    <div
      v-if="isLoading"
      class="workspace-chart-view__state"
    >Загрузка…</div>
    <div
      v-else-if="hasError"
      class="workspace-chart-view__state"
    >Ошибка загрузки</div>
  </div>
</template>

<style lang="scss" scoped>
.workspace-chart-view {
  position: relative;
  width: 100%;
  height: 100%;
}

.workspace-chart-view__viewport {
  width: 100%;
  height: 100%;
}

.workspace-chart-view__state {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--app-muted);
  font-size: 12px;
  pointer-events: none;
}

</style>
