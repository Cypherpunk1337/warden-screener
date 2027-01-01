<script setup lang="ts">
import { computed, inject, ref, toRef, watch, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useHotkeys } from '@/shared/composables/useHotkeys'
import { useCandleCountdown } from '@/shared/composables/useCandleCountdown'
import { ensureServerTimeOffsetMs } from '@/shared/api/server-time-offset'
import { useRealtimeFunding } from '@/shared/composables/useRealtimeFunding'
import CandlesChartViewport from '@/shared/ui/candles-chart/ui/CandlesChartViewport.vue'
import type { PaneIndicator } from '@/shared/lib/charts/candles'
import { useSecondHistoryChain } from '@/pages/app/model/useSecondHistoryChain'
import { useChartLevels } from '../model/useChartLevels'
import { useChartTrendLines } from '../model/useChartTrendLines'
import { useChartImpulses } from '../model/useChartImpulses'
import { useAppMiniChartDensities } from '../model/useAppMiniChartDensities'
import { ChartDrawingsKey } from '../model/useChartDrawings'
import { useWorkspaceChartSecondCandles } from '../model/workspace/useWorkspaceChartSecondCandles'
import type { ChartDrawing } from '@/shared/lib/charts/drawings'

type SecondTimeframe = '1s' | '5s' | '15s'

const props = withDefaults(defineProps<{
  exchange: Exchange
  symbol: string
  baseAsset?: string
  timeframe: SecondTimeframe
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

const isSupported = computed(() => (
  props.exchange === 'binance_futures'
  || props.exchange === 'bybit_futures'
  || props.exchange === 'gate_futures'
  || props.exchange === 'okx_swap'
  || props.exchange === 'okx_spot'
  || props.exchange === 'binance_spot'
))
const baseAssetRef = computed<string | null>(() => props.baseAsset || null)

const { getTickSize } = useSymbolsData()
const tickSize = computed<string | null>(() => getTickSize(props.exchange, props.symbol))
const instrumentKey = computed(() => `${props.exchange}:${props.symbol}:${props.timeframe}`)

const {
  candles,
  isLoadingHistory,
  canLoadMoreHistory,
  loadMoreHistory,
} = useWorkspaceChartSecondCandles({
  exchange: exchangeRef,
  symbol: symbolRef,
  timeframe: toRef(props, 'timeframe'),
})


const showMarketLevelsRef = toRef(props, 'showMarketLevels')
const showTrendLinesRef = toRef(props, 'showTrendLines')
const showBreakoutLevelsRef = computed(() => false)
const showDensitiesRef = toRef(props, 'showDensities')
const showImpulsesRef = toRef(props, 'showImpulses')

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

const barIntervalSeconds = computed(() => {
  if (props.timeframe === '15s') return 15
  if (props.timeframe === '5s') return 5
  return 1
})

const drawings = inject(ChartDrawingsKey, null)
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

const fundingMarker = computed(() => {
  if (!props.showFunding) return null
  const fundingTimeMs = getNextFundingTime(props.symbol)
  if (fundingTimeMs === null) return null
  const last = candles.value[candles.value.length - 1]
  if (!last) return null
  return {
    fundingTimeMs,
    lastCandleTimeMs: last.time * 1000,
    barIntervalSeconds: barIntervalSeconds.value,
  }
})

const serverOffsetMs = ref<number | null>(null)
watch(exchangeRef, (ex) => {
  ensureServerTimeOffsetMs(ex).then((offset) => {
    serverOffsetMs.value = offset
  }).catch(() => {})
}, { immediate: true })

const { text: candleCountdownText } = useCandleCountdown({
  timeframe: toRef(props, 'timeframe'),
  lastCandleTime,
  serverOffsetMs,
})

const wsChartKey = inject<Ref<string>>('wsChartKey')
const { setActiveChart } = useHotkeys()
const onPointerDown = (): void => {
  if (wsChartKey) setActiveChart(wsChartKey.value)
}

const { onLogicalRangeChange } = useSecondHistoryChain({
  canLoadMore: () => canLoadMoreHistory.value,
  isLoading: () => isLoadingHistory.value,
  loadMore: () => loadMoreHistory(),
})

const onIndicatorRemove = (indicator: PaneIndicator): void => {
  emit('indicator-remove', indicator)
}

</script>

<template>
  <div
    class="workspace-second-chart-view"
    @pointerdown="onPointerDown"
  >
    <div
      v-if="!isSupported"
      class="workspace-second-chart-view__notice"
    >
      Секундные таймфреймы недоступны для выбранного рынка.
    </div>
    <template v-else>
      <CandlesChartViewport
        class="workspace-second-chart-view__viewport"
        :candles="candles"
        :show-volume="showCandleVolume"
        :tick-size="tickSize"
        :instrument-key="instrumentKey"
        :levels="levels"
        :server-trend-lines="serverTrendLines"
        :impulse-boxes="impulseBoxes"
        :impulse-box-interval-seconds="barIntervalSeconds"
        :densities="densityItems"
        :funding-marker="fundingMarker"
        :candle-countdown-text="candleCountdownText"
        :drawings="effectiveDrawings"
        :drawing-mode="effectiveDrawingMode"
        :pending-trend-line="pendingTrendLineProp"
        :selected-drawing-id="effectiveSelectedDrawingId"
        :magnet-mode="effectiveMagnetMode"
        :seconds-visible="true"
        variant="full"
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
        v-if="candles.length === 0 && isLoadingHistory"
        class="workspace-second-chart-view__state"
      >Загрузка…</div>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.workspace-second-chart-view {
  position: relative;
  width: 100%;
  height: 100%;
  display: flex;
  align-items: stretch;
  justify-content: stretch;
}

.workspace-second-chart-view__viewport {
  width: 100%;
  height: 100%;
}

.workspace-second-chart-view__notice {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  text-align: center;
  color: var(--app-muted);
  font-size: 13px;
  line-height: 1.5;
}

.workspace-second-chart-view__state {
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
