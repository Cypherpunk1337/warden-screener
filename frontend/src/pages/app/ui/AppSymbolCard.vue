<script setup lang="ts">
import type { SeriesMarker, Time } from 'lightweight-charts'
import { chartImpulseMarkerKey, readChartImpulseMarkers } from '../model/chartImpulseMarkers'
import { chartAlgoSeriesKey, readChartAlgoSeries } from '../model/chartAlgoSeries'
import { readChartDensityFilter } from '../model/chartDensityFilters'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import { computed, inject, onBeforeUnmount, onMounted, provide, ref, watch } from 'vue'
import type { Exchange } from '@/shared/api'
import VatagaButton from '@/shared/ui/vataga-button/ui/VatagaButton.vue'
import TigerTradeButton from '@/shared/ui/tigertrade-button/ui/TigerTradeButton.vue'
import { openInVatagaOrNotify } from '@/shared/lib/vataga'
import { openInTigerTradeOrNotify } from '@/shared/lib/tigertrade'
import { EXCHANGE_FILTER_MAP, supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'
import { useHotkeys } from '@/shared/composables/useHotkeys'
import { useRealtimeFunding } from '@/shared/composables/useRealtimeFunding'
import { useTabVisibility } from '@/shared/composables/useTabVisibility'
import { useIsMobile } from '@/shared/composables/useIsMobile'
import { useSymbolBlacklist } from '@/shared/composables/useSymbolBlacklist'
import { useChartAppearance } from '@/shared/lib/charts/appearance'
import type { TwapMarkerEntry } from '@/shared/ui/candles-chart/model/twapSliceMarker'
import AppMiniChart from './AppMiniChart.vue'
import AppSymbolCardHeader from './AppSymbolCardHeader.vue'
import AppChartDrawingOverlays from './AppChartDrawingOverlays.vue'
import AppTwapPanel from './AppTwapPanel.vue'
import AppTradeTapePanel from './AppTradeTapePanel.vue'
import AppChartSidePanel, { type SidePanelTab, type SidePanelTabId } from './AppChartSidePanel.vue'
import { useChartDrawings, ChartDrawingsKey, DRAWING_COLORS } from '../model/useChartDrawings'
import { ChartFeedbackKey, type ChartFeedback, type ChartOverlayRect } from '../model/useChartFeedback'
import { useChartImpulses } from '../model/useChartImpulses'
import { useChartLevels } from '../model/useChartLevels'
import { useChartTrendLines } from '../model/useChartTrendLines'
import { useAppMiniChartDensities } from '../model/useAppMiniChartDensities'
import { useBinanceAggTrade1s } from '../model/useBinanceAggTrade1s'
import AppSymbolCardTopStats from './AppSymbolCardTopStats.vue'
import AppSymbolCardMetrics from './AppSymbolCardMetrics.vue'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import { SECOND_TIMEFRAMES, fullscreenTimeframeOptionsWithSeconds, timeframeOptions, type Timeframe } from '../model/state'
import type { AppGridItem } from '../model/types'

interface Props {
  item: AppGridItem
  exchange: Exchange
  isExpanded: boolean
  watchGroup: WatchlistGroup | null
  timeframe: Timeframe
  fullscreenTimeframe: Timeframe
  chartShowBreakoutLevels: boolean
  chartShowMarketLevels: boolean
  chartShowTrendLines: boolean
  showImpulses: boolean
  showDensities: boolean
  showTwaps: boolean
  showTape: boolean
  minImpulseVolumeUsd: number
  showVatagaButton: boolean
  showTigerTradeButton: boolean
  tigerTradeLinkGroup: string
  densitiesBaseAsset?: string | null
  hideExpandToggle?: boolean
  showTimeframeSelector?: boolean
  timeframeOptions?: Timeframe[]
  exchangeOptions?: Exchange[]
  showChartActions?: boolean
  deferChart?: boolean
  getExchangeLabel: (value: Exchange) => string
  getExchangeLogo: (value: Exchange) => string
  getChangeClass: (value: number) => string
  getTimeframeLabel?: (value: Timeframe) => string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  toggleExpand: [item: AppGridItem, timeframe: Timeframe]
  setWatchGroup: [group: WatchlistGroup | null]
  toggleImpulses: []
  toggleTwaps: []
  toggleTape: []
  exchangeChange: [value: Exchange]
  timeframeChange: [value: Timeframe]
  openIndicators: []
  openChartSettings: []
  'update:minImpulseVolumeUsd': [value: number]
}>()

const { appearance } = useChartAppearance()
const isMobile = useIsMobile()

const twapEntries = ref<TwapMarkerEntry[]>([])

const onTwapEntriesChange = (entries: TwapMarkerEntry[]): void => {
  twapEntries.value = entries
}


const cardTimeframe = ref<Timeframe | null>(null)

const supportsGridSeconds = computed(() => supportsSeconds(props.exchange))

const cardTimeframeOptions = computed<Timeframe[]>(() => {
  const options = supportsGridSeconds.value ? fullscreenTimeframeOptionsWithSeconds : timeframeOptions
  return supportsTwoHours(props.exchange) ? options : options.filter((tf) => tf !== '2h')
})

watch(() => props.timeframe, () => {
  cardTimeframe.value = null
})

const gridTimeframe = computed<Timeframe>(() => cardTimeframe.value ?? props.timeframe)

const headerTimeframe = computed<Timeframe>(() => props.isExpanded ? props.fullscreenTimeframe : gridTimeframe.value)

const onHeaderTimeframeChange = (value: Timeframe): void => {
  if (props.isExpanded) {
    emit('timeframeChange', value)
    return
  }
  cardTimeframe.value = value
}

const miniChartTimeframe = computed<Timeframe>(() => {
  const candidate = props.isExpanded ? props.fullscreenTimeframe : gridTimeframe.value
  if (candidate === '2h' && !supportsTwoHours(props.exchange)) return '1h'
  if (!SECOND_TIMEFRAMES.has(candidate)) return candidate
  if (props.isExpanded ? supportsSeconds(props.exchange) : supportsGridSeconds.value) return candidate
  return SECOND_TIMEFRAMES.has(gridTimeframe.value) ? '5m' : gridTimeframe.value
})

const drawingClearNonce = inject<import('vue').Ref<number>>('drawingClearNonce', ref(0))
const chartShowFunding = inject<import('vue').Ref<boolean>>('chartShowFunding', ref(false))

const { activeChartKey, setActiveChart } = useHotkeys()
const chartKey = computed(() => `${props.exchange}:${props.item.symbol}`)

const drawingStorageKey = computed(() => `${props.exchange}:${props.item.symbol}`)
const chartExchange = computed(() => props.exchange)
const chartSymbol = computed(() => props.item.symbol)
const chartTickSize = computed(() => props.item.tickSize)

const drawings = useChartDrawings(drawingStorageKey, {
  exchange: chartExchange,
  symbol: chartSymbol,
  tickSize: chartTickSize,
})
provide(ChartDrawingsKey, drawings)

const feedbackLastClose = ref<number | null>(null)
const feedbackLastCandleTimeMs = ref<number | null>(null)
const feedbackLastVolumeBase = ref<number | null>(null)
const feedbackBarIntervalSeconds = ref(60)
const feedbackHoveredVolumeUsd = ref<number | null>(null)
const feedbackPriceScaleWidth = ref(0)
const feedbackLeftOverlayRects = ref<ChartOverlayRect[]>([])
const chartAreaRef = ref<HTMLElement | null>(null)
const chartToolbarRef = ref<HTMLElement | null>(null)
const chartTerminalsRef = ref<HTMLElement | null>(null)
const metricsRef = ref<InstanceType<typeof AppSymbolCardMetrics> | null>(null)
const metricsEl = computed(() => metricsRef.value?.rootRef ?? null)
let leftOverlayObserver: ResizeObserver | null = null

const syncLeftOverlayRects = (): void => {
  feedbackLeftOverlayRects.value = [chartTerminalsRef.value, chartToolbarRef.value]
    .filter((el): el is HTMLElement => el !== null)
    .map((el) => {
      const rect = el.getBoundingClientRect()
      return {
        left: rect.left,
        top: rect.top,
        right: rect.right,
        bottom: rect.bottom,
      }
    })
    .filter((rect) => rect.right > rect.left && rect.bottom > rect.top)
}

watch(
  [chartToolbarRef, chartTerminalsRef, chartAreaRef, metricsEl],
  ([toolbarEl, terminalsEl, areaEl, metricsNode]) => {
    leftOverlayObserver?.disconnect()
    leftOverlayObserver = null
    if (!toolbarEl && !terminalsEl) {
      feedbackLeftOverlayRects.value = []
      return
    }
    leftOverlayObserver = new ResizeObserver(syncLeftOverlayRects)
    if (toolbarEl) leftOverlayObserver.observe(toolbarEl)
    if (terminalsEl) leftOverlayObserver.observe(terminalsEl)
    if (areaEl) leftOverlayObserver.observe(areaEl)
    if (metricsNode) leftOverlayObserver.observe(metricsNode)
    syncLeftOverlayRects()
  },
)

onBeforeUnmount(() => {
  clearActivationTimer()
  leftOverlayObserver?.disconnect()
  leftOverlayObserver = null
})

const { getNextFundingTime } = useRealtimeFunding(chartExchange)

const fundingMarker = computed(() => {
  if (!chartShowFunding.value) return null
  const fundingTimeMs = getNextFundingTime(props.item.symbol)
  if (fundingTimeMs === null) return null
  if (feedbackLastCandleTimeMs.value === null) return null
  return {
    fundingTimeMs,
    lastCandleTimeMs: feedbackLastCandleTimeMs.value,
    barIntervalSeconds: feedbackBarIntervalSeconds.value,
  }
})

const twapSliceReference = computed(() => {
  if (feedbackLastCandleTimeMs.value === null) return null
  return {
    lastCandleTimeMs: feedbackLastCandleTimeMs.value,
    barIntervalSeconds: feedbackBarIntervalSeconds.value,
  }
})

const showImpulseBoxesEffective = computed(() => props.showImpulses && props.isExpanded)

const densityFilterOverride = computed(() => (
  props.isExpanded ? readChartDensityFilter(chartAlgoSeriesKey(props.exchange, props.item.symbol)) : null
))

const showDensitiesEffective = computed(() => (props.showDensities || densityFilterOverride.value !== null) && props.isExpanded)
const showMarketLevelsEffective = computed(() => props.chartShowMarketLevels)
const showTrendLinesEffective = computed(() => props.chartShowTrendLines)
const showBreakoutLevelsRef = computed(() => props.chartShowBreakoutLevels)
const densitiesBaseAssetRef = computed(() => props.densitiesBaseAsset ?? null)

const { impulseBoxes } = useChartImpulses({
  exchange: chartExchange,
  symbol: chartSymbol,
  showImpulseBoxes: showImpulseBoxesEffective,
})

const { densityItems } = useAppMiniChartDensities({
  showDensities: showDensitiesEffective,
  symbol: chartSymbol,
  baseAsset: densitiesBaseAssetRef,
  filter: densityFilterOverride,
})

const { levels: chartLevels } = useChartLevels({
  exchange: chartExchange,
  symbol: chartSymbol,
  showMarketLevels: showMarketLevelsEffective,
  showBreakoutLevels: showBreakoutLevelsRef,
})

const { trendLines: chartTrendLines } = useChartTrendLines({
  exchange: chartExchange,
  symbol: chartSymbol,
  show: showTrendLinesEffective,
  currentPrice: feedbackLastClose,
})

const isTapeActiveForCard = computed(() => (
  props.isExpanded && props.showTape && props.exchange === 'binance_futures'
))
const tapeWsSymbol = computed(() => (
  props.exchange === 'binance_futures' && isTapeActiveForCard.value ? props.item.symbol : ''
))
const tapeHistoryEnabled = computed(() => isTapeActiveForCard.value)
const keepRawTradesRef = computed(() => isTapeActiveForCard.value)

const {
  rawTrades: tapeRawTrades,
  isLoadingHistory: tapeIsLoadingHistory,
  canLoadMoreHistory: tapeCanLoadMoreHistory,
  loadMoreHistory: tapeLoadMoreHistory,
  forceReconnect: tapeForceReconnect,
  resetState: tapeResetState,
} = useBinanceAggTrade1s({
  symbol: tapeWsSymbol,
  historyEnabled: tapeHistoryEnabled,
  keepRawTrades: keepRawTradesRef,
})

watch(
  () => props.isExpanded,
  (next, prev) => {
    if (prev && !next) tapeResetState()
  },
)

useTabVisibility({
  onResume: () => {
    tapeForceReconnect()
  },
})

const feedbackMarkers = computed<SeriesMarker<Time>[]>(() => (
  props.isExpanded
    ? readChartImpulseMarkers(chartImpulseMarkerKey(props.exchange, props.item.symbol))
    : []
))

const algoEntries = computed<AlgoSeriesEntry[]>(() => (
  props.isExpanded
    ? readChartAlgoSeries(chartAlgoSeriesKey(props.exchange, props.item.symbol))
    : []
))

const feedback: ChartFeedback = {
  markers: feedbackMarkers,
  lastClose: feedbackLastClose,
  lastCandleTimeMs: feedbackLastCandleTimeMs,
  lastVolumeBase: feedbackLastVolumeBase,
  barIntervalSeconds: feedbackBarIntervalSeconds,
  hoveredVolumeUsd: feedbackHoveredVolumeUsd,
  priceScaleWidth: feedbackPriceScaleWidth,
  leftOverlayRects: feedbackLeftOverlayRects,
  fundingMarker,
  twapSliceReference,
  impulseBoxes,
  densityItems,
  levels: chartLevels,
  trendLines: chartTrendLines,
  rawTrades: tapeRawTrades,
  rawTradesLoadMore: tapeLoadMoreHistory,
  rawTradesCanLoadMore: tapeCanLoadMoreHistory,
  rawTradesIsLoadingHistory: tapeIsLoadingHistory,
}
provide(ChartFeedbackKey, feedback)

const isColorPickerOpen = ref(false)
const toggleColorPicker = (): void => {
  isColorPickerOpen.value = !isColorPickerOpen.value
}
const selectColor = (color: string): void => {
  drawings.setActiveColor(color)
  isColorPickerOpen.value = false
}

const isChartActive = computed(() => activeChartKey.value === chartKey.value)

const { addToBlacklist } = useSymbolBlacklist()

const onIgnoreSymbol = (): void => {
  addToBlacklist(props.item.symbol)
}

const isActiveChart = (): boolean => isChartActive.value

const onKeyDown = (e: KeyboardEvent): void => {
  if (!isActiveChart()) return
  if (e.key === 'Escape') {
    if (drawings.drawingMode.value) drawings.cancelDrawing()
    if (drawings.selectedDrawingId.value) drawings.selectDrawing(null)
  }
  if ((e.key === 'Delete' || e.key === 'Backspace') && drawings.selectedDrawingId.value) {
    const tag = (e.target as HTMLElement | null)?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA') return
    e.preventDefault()
    drawings.handleDrawingRightClick(drawings.selectedDrawingId.value)
  }
  if (e.key === 'Meta' || e.key === 'Control') {
    drawings.setMagnetOverride(true)
  }
}

const onKeyUp = (e: KeyboardEvent): void => {
  if ((e.key === 'Meta' || e.key === 'Control') && isActiveChart()) {
    drawings.setMagnetOverride(false)
  }
}

const onHotkeyAction = (e: Event): void => {
  if (activeChartKey.value !== chartKey.value) return
  const action = (e as CustomEvent).detail
  if (action === 'horizontal_level') drawings.setDrawingMode('horizontal_level')
  else if (action === 'trend_line') drawings.setDrawingMode('trend_line')
  else if (action === 'alert') drawings.setDrawingMode('alert')
  else if (action === 'open_vataga') {
    const f = EXCHANGE_FILTER_MAP[props.exchange]
    void openInVatagaOrNotify(f.exchange, f.market_type, props.item.symbol)
  } else if (action === 'open_tigertrade') {
    const f = EXCHANGE_FILTER_MAP[props.exchange]
    void openInTigerTradeOrNotify(f.exchange, f.market_type, props.item.symbol, props.tigerTradeLinkGroup)
  }
}

const CHART_ACTIVATION_DELAY_MS = 120

let activationTimer: ReturnType<typeof setTimeout> | null = null

const clearActivationTimer = (): void => {
  if (activationTimer !== null) {
    clearTimeout(activationTimer)
    activationTimer = null
  }
}

const onChartPointerEnter = (): void => {
  clearActivationTimer()
  if (isActiveChart()) {
    return
  }
  activationTimer = setTimeout(() => {
    activationTimer = null
    setActiveChart(chartKey.value)
  }, CHART_ACTIVATION_DELAY_MS)
}

const onChartPointerLeave = (event: PointerEvent): void => {
  clearActivationTimer()
  if (event.buttons !== 0) {
    return
  }
  if (drawings.trendContextMenu.value !== null || drawings.trendAlertModal.value !== null || isColorPickerOpen.value) {
    return
  }
  if (isActiveChart()) {
    setActiveChart(null)
  }
}

onMounted(() => {
  document.addEventListener('keydown', onKeyDown)
  document.addEventListener('keyup', onKeyUp)
  window.addEventListener('warden-hotkey', onHotkeyAction)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeyDown)
  document.removeEventListener('keyup', onKeyUp)
  window.removeEventListener('warden-hotkey', onHotkeyAction)
})

watch(drawingClearNonce, () => {
  drawings.reloadDrawings()
})

watch(
  () => props.showTwaps,
  (v) => {
    if (!v) twapEntries.value = []
  },
)

const TAB_ORDER_STORAGE_KEY = 'chart-side-panel-tab-order:symbol-card'
const DEFAULT_TAB_ORDER: SidePanelTabId[] = ['twap', 'tape']

const loadStoredTabOrder = (): SidePanelTabId[] => {
  if (typeof window === 'undefined') return DEFAULT_TAB_ORDER.slice()
  try {
    const raw = window.localStorage.getItem(TAB_ORDER_STORAGE_KEY)
    if (!raw) return DEFAULT_TAB_ORDER.slice()
    const parsed = JSON.parse(raw) as unknown
    if (!Array.isArray(parsed)) return DEFAULT_TAB_ORDER.slice()
    const valid: SidePanelTabId[] = []
    for (const id of parsed) {
      if (id === 'twap' || id === 'tape') {
        if (!valid.includes(id)) valid.push(id)
      }
    }
    for (const id of DEFAULT_TAB_ORDER) {
      if (!valid.includes(id)) valid.push(id)
    }
    return valid
  } catch {
    return DEFAULT_TAB_ORDER.slice()
  }
}

const tabOrder = ref<SidePanelTabId[]>(loadStoredTabOrder())

const persistTabOrder = (): void => {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(TAB_ORDER_STORAGE_KEY, JSON.stringify(tabOrder.value))
  } catch {
    // ignore quota or privacy errors
  }
}

const onTabReorder = (order: SidePanelTabId[]): void => {
  const merged: SidePanelTabId[] = []
  for (const id of order) {
    if ((id === 'twap' || id === 'tape') && !merged.includes(id)) merged.push(id)
  }
  for (const id of tabOrder.value) {
    if (!merged.includes(id)) merged.push(id)
  }
  tabOrder.value = merged
  persistTabOrder()
}

const moveTabToEnd = (id: SidePanelTabId): void => {
  const next = tabOrder.value.filter((t) => t !== id)
  next.push(id)
  tabOrder.value = next
  persistTabOrder()
}

const ACTIVE_TAB_STORAGE_KEY = 'chart-side-panel-active-tab:symbol-card'

const loadStoredActiveTab = (): SidePanelTabId | null => {
  if (typeof window === 'undefined') return null
  try {
    const raw = window.localStorage.getItem(ACTIVE_TAB_STORAGE_KEY)
    if (raw === 'twap' || raw === 'tape') return raw
    return null
  } catch {
    return null
  }
}

const resolveInitialActiveTab = (): SidePanelTabId => {
  const stored = loadStoredActiveTab()
  if (stored === 'tape' && props.showTape) return 'tape'
  if (stored === 'twap' && props.showTwaps) return 'twap'
  if (props.showTape && !props.showTwaps) return 'tape'
  return 'twap'
}

const activeRightTab = ref<SidePanelTabId>(resolveInitialActiveTab())

watch(activeRightTab, (value) => {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(ACTIVE_TAB_STORAGE_KEY, value)
  } catch {
    // ignore quota or privacy errors
  }
})
const twapFiltersOpen = ref(false)
const twapFiltersActive = ref(false)
const tapeSettingsOpen = ref(false)
const tapeSettingsActive = ref(false)

const onTabAction = (tabId: SidePanelTabId, action: 'toggle-filters' | 'toggle-settings'): void => {
  if (tabId === 'twap' && action === 'toggle-filters') {
    twapFiltersOpen.value = !twapFiltersOpen.value
  } else if (tabId === 'tape' && action === 'toggle-settings') {
    tapeSettingsOpen.value = !tapeSettingsOpen.value
  }
}

watch(
  () => props.showTwaps,
  (next) => {
    if (next) {
      moveTabToEnd('twap')
      activeRightTab.value = 'twap'
    } else if (props.showTape) {
      activeRightTab.value = 'tape'
    }
  },
)

watch(
  () => props.showTape,
  (next) => {
    if (next) {
      moveTabToEnd('tape')
      activeRightTab.value = 'tape'
    } else if (props.showTwaps) {
      activeRightTab.value = 'twap'
    }
  },
)

const isTapeAvailable = computed(() => props.exchange === 'binance_futures')

const isRightPanelVisible = computed(() => (
  props.isExpanded && (props.showTwaps || (props.showTape && isTapeAvailable.value))
))

const buildTabForId = (id: SidePanelTabId): SidePanelTab => {
  if (id === 'twap') return { id: 'twap', label: `TWAP · ${props.item.baseAsset}` }
  return { id: 'tape', label: `Лента · ${props.item.baseAsset}` }
}

const isTabActive = (id: SidePanelTabId): boolean => {
  if (id === 'twap') return props.showTwaps
  return props.showTape && isTapeAvailable.value
}

const rightPanelTabs = computed<SidePanelTab[]>(() =>
  tabOrder.value.filter((id) => isTabActive(id)).map(buildTabForId),
)

const onRightPanelTabClose = (id: SidePanelTabId): void => {
  if (id === 'twap' && props.showTwaps) emit('toggleTwaps')
  else if (id === 'tape' && props.showTape) emit('toggleTape')
}

const onRightPanelTabChange = (id: SidePanelTabId): void => {
  activeRightTab.value = id
}
</script>

<template>
  <div
    class="app-page__cell"
    :class="{ 'app-page__cell_expanded': props.isExpanded }"
  >
    <AppSymbolCardHeader
      :item="props.item"
      :exchange="props.exchange"
      :is-expanded="props.isExpanded"
      :watch-group="props.watchGroup"
      :is-impulses-active="props.showImpulses"
      :is-twaps-active="props.showTwaps"
      :is-tape-active="props.showTape"
      :get-exchange-label="props.getExchangeLabel"
      :get-exchange-logo="props.getExchangeLogo"
      :min-impulse-volume-usd="props.minImpulseVolumeUsd"
      :hide-expand-toggle="props.hideExpandToggle"
      :show-timeframe-selector="props.showTimeframeSelector"
      :timeframe-options="props.isExpanded ? props.timeframeOptions : cardTimeframeOptions"
      :active-timeframe="headerTimeframe"
      :get-timeframe-label="props.getTimeframeLabel"
      :exchange-options="props.exchangeOptions"
      :show-chart-actions="props.showChartActions"
      @toggle-expand="emit('toggleExpand', props.item, gridTimeframe)"
      @set-watch-group="emit('setWatchGroup', $event)"
      @toggle-impulses="emit('toggleImpulses')"
      @toggle-twaps="emit('toggleTwaps')"
      @toggle-tape="emit('toggleTape')"
      @exchange-change="emit('exchangeChange', $event)"
      @timeframe-change="onHeaderTimeframeChange"
      @open-indicators="emit('openIndicators')"
      @open-chart-settings="emit('openChartSettings')"
      @update:min-impulse-volume-usd="emit('update:minImpulseVolumeUsd', $event)"
    />
    <div
      ref="chartAreaRef"
      class="app-page__cell-chart"
      :style="{ backgroundColor: appearance.backgroundColor }"
    >
      <div
        class="app-page__cell-chart-inner"
        @pointerenter="onChartPointerEnter"
        @pointerleave="onChartPointerLeave"
      >
        <AppMiniChart
          v-if="!props.deferChart"
          :exchange="props.exchange"
          :symbol="props.item.symbol"
          :timeframe="miniChartTimeframe"
          :tick-size="props.item.tickSize"
          :show-market-levels="false"
          :show-densities="false"
          :show-breakout-levels="props.chartShowBreakoutLevels"
          :show-impulse-boxes="false"
          :min-impulse-volume-usd="props.minImpulseVolumeUsd"
          :densities-base-asset="props.densitiesBaseAsset"
          :twap-entries="twapEntries"
          :algo-entries="algoEntries"
          :is-expanded="props.isExpanded"
        />
      <div
        v-if="props.deferChart"
        class="app-page__cell-chart-placeholder"
      >
        Загрузка...
      </div>
      <div
        class="app-page__cell-chart-top"
        :style="{ right: `${feedbackPriceScaleWidth + 6}px` }"
      >
      <div class="app-page__cell-chart-tools">
        <AppSymbolCardMetrics
          ref="metricsRef"
          :item="props.item"
          :get-change-class="props.getChangeClass"
          on-chart
        />
        <Transition name="chart-tools">
          <div
            v-if="isChartActive && !isMobile && (props.showVatagaButton || props.showTigerTradeButton)"
            ref="chartTerminalsRef"
            class="app-page__cell-chart-overlay"
          >
            <VatagaButton
              v-if="props.showVatagaButton"
              :exchange="props.exchange"
              :symbol="props.item.symbol"
            />
            <TigerTradeButton
              v-if="props.showTigerTradeButton"
              :exchange="props.exchange"
              :symbol="props.item.symbol"
              :link-group="props.tigerTradeLinkGroup"
            />
          </div>
        </Transition>
        <Transition name="chart-tools">
          <div
            v-if="isChartActive || isMobile"
            ref="chartToolbarRef"
            class="app-page__cell-chart-toolbar"
          >
            <button
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-tip"
              :class="{ 'app-page__cell-chart-btn_active': drawings.drawingMode.value === 'horizontal_level' }"
              data-tooltip="Горизонтальный уровень (или ПКМ на графике)"
              @click="drawings.setDrawingMode('horizontal_level')"
            >
              <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
                <line x1="2" y1="10" x2="18" y2="10" stroke="currentColor" stroke-width="1.5" />
              </svg>
            </button>
            <button
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-tip"
              :class="{ 'app-page__cell-chart-btn_active': drawings.drawingMode.value === 'trend_line' }"
              data-tooltip="Трендовая линия"
              @click="drawings.setDrawingMode('trend_line')"
            >
              <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
                <line x1="3" y1="17" x2="17" y2="3" stroke="currentColor" stroke-width="1.5" />
              </svg>
            </button>
            <button
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-tip"
              :class="{ 'app-page__cell-chart-btn_active': drawings.drawingMode.value === 'alert' }"
              data-tooltip="Ценовой алерт"
              @click="drawings.setDrawingMode('alert')"
            >
              <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
                <path
                  d="M10 3a3.5 3.5 0 0 0-3.5 3.5v2.1c0 .8-.25 1.6-.72 2.24L4.5 13h11l-1.28-2.16A3.7 3.7 0 0 1 13.5 8.6V6.5A3.5 3.5 0 0 0 10 3Z"
                  stroke="currentColor"
                  stroke-width="1.3"
                  stroke-linejoin="round"
                />
                <path
                  d="M8.5 15a1.5 1.5 0 0 0 3 0"
                  stroke="currentColor"
                  stroke-width="1.3"
                  stroke-linecap="round"
                />
              </svg>
            </button>
            <button
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-tip"
              :class="{ 'app-page__cell-chart-btn_active': drawings.drawingMode.value === 'ruler' }"
              data-tooltip="Линейка (Shift+ЛКМ / СКМ)"
              @click="drawings.setDrawingMode('ruler')"
            >
              <svg viewBox="0 0 512 512" fill="currentColor" aria-hidden="true">
                <path d="M418.364,0L0,418.364L93.636,512L512,93.636L418.364,0z M22.153,418.364l16.443-16.443l54.875,54.875l11.076-11.076l-54.875-54.875l10.939-10.939l16.477,16.477l11.076-11.077l-16.477-16.477l10.939-10.939l27.485,27.485l11.077-11.076l-27.485-27.485l10.939-10.939l16.477,16.477l11.076-11.077l-16.477-16.477l10.939-10.939l54.874,54.875l11.076-11.077l-54.875-54.875l10.939-10.939l16.477,16.477l11.076-11.076l-16.476-16.474l10.939-10.939l27.485,27.485l11.076-11.076l-27.485-27.485l10.939-10.939l16.477,16.477l11.076-11.076l-16.477-16.477l10.939-10.939l54.874,54.875l11.077-11.076l-54.874-54.875l10.939-10.939l16.477,16.477l11.076-11.076l-16.477-16.477l10.939-10.939l27.485,27.485l11.076-11.076L269.83,170.69l10.939-10.939l16.477,16.477l11.077-11.076l-16.477-16.477l10.939-10.939l54.875,54.875l11.077-11.076l-54.875-54.874l10.939-10.939l16.477,16.477l11.077-11.076l-16.477-16.477l10.939-10.939l27.485,27.485l11.076-11.076l-27.489-27.487l10.939-10.939l16.477,16.477l11.077-11.076l-16.478-16.477l10.939-10.939l54.875,54.875l11.076-11.076l-54.875-54.875l16.443-16.443l71.482,71.482L93.636,489.847L22.153,418.364z" />
              </svg>
            </button>
            <div class="app-page__cell-chart-color-wrap">
              <button
                type="button"
                class="app-page__cell-chart-btn app-page__cell-chart-tip"
                data-tooltip="Цвет линии"
                @click="toggleColorPicker"
              >
                <span
                  class="app-page__cell-chart-color-dot"
                  :style="{ background: drawings.activeColor.value }"
                />
              </button>
              <div
                v-if="isColorPickerOpen"
                class="app-page__cell-chart-color-picker"
              >
                <button
                  v-for="color in DRAWING_COLORS"
                  :key="color"
                  type="button"
                  class="app-page__cell-chart-color-swatch"
                  :class="{ 'app-page__cell-chart-color-swatch_active': color === drawings.activeColor.value }"
                  :style="{ background: color }"
                  :aria-label="`Цвет ${color}`"
                  @click="selectColor(color)"
                />
              </div>
            </div>
            <button
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-tip"
              :class="{ 'app-page__cell-chart-btn_active': drawings.effectiveMagnetMode.value === 'weak' }"
              :data-tooltip="drawings.effectiveMagnetMode.value === 'weak' ? 'Магнит: вкл' : 'Магнит: выкл'"
              @click="drawings.toggleMagnetMode"
            >
              <svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true">
                <path d="M200,44H160a12,12,0,0,0-12,12v88a20,20,0,0,1-40,0V56A12,12,0,0,0,96,44H56A12,12,0,0,0,44,56v88a84,84,0,0,0,84,84c.21,0,.43,0,.64,0C174.6,227.66,212,189.53,212,143V56A12,12,0,0,0,200,44Zm-40,8h40a4,4,0,0,1,4,4V92H156V56A4,4,0,0,1,160,52ZM56,52H96a4,4,0,0,1,4,4V92H52V56A4,4,0,0,1,56,52Zm72.58,168A76,76,0,0,1,52,144V100h48v44a28,28,0,0,0,56,0V100h48v43C204,185.15,170.17,219.69,128.58,220Z" />
              </svg>
            </button>
            <button
              v-if="drawings.drawings.value.length > 0"
              type="button"
              class="app-page__cell-chart-btn app-page__cell-chart-clear-btn app-page__cell-chart-tip"
              data-tooltip="Очистить"
              @click="drawings.clearDrawings"
            >
              <svg viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
                <path fill-rule="evenodd" d="M8.75 1A2.75 2.75 0 0 0 6 3.75v.443c-.795.077-1.584.176-2.365.298a.75.75 0 1 0 .23 1.482l.149-.022.841 10.518A2.75 2.75 0 0 0 7.596 19h4.807a2.75 2.75 0 0 0 2.742-2.53l.841-10.519.149.023a.75.75 0 0 0 .23-1.482A41.03 41.03 0 0 0 14 4.193V3.75A2.75 2.75 0 0 0 11.25 1h-2.5ZM10 4c.84 0 1.673.025 2.5.075V3.75c0-.69-.56-1.25-1.25-1.25h-2.5c-.69 0-1.25.56-1.25 1.25v.325C8.327 4.025 9.16 4 10 4ZM8.58 7.72a.75.75 0 0 0-1.5.06l.3 7.5a.75.75 0 1 0 1.5-.06l-.3-7.5Zm4.34.06a.75.75 0 1 0-1.5-.06l-.3 7.5a.75.75 0 1 0 1.5.06l.3-7.5Z" clip-rule="evenodd" />
              </svg>
            </button>
          </div>
        </Transition>
      </div>
      <AppSymbolCardTopStats
        :exchange="props.exchange"
        :symbol="props.item.symbol"
        :show-big-trade-controls="showImpulseBoxesEffective"
      />
      </div>
      <div
        v-if="drawings.pendingTrendLineStart.value"
        class="app-page__cell-chart-drawing-hint"
      >
        Кликните вторую точку трендовой · ПКМ — отменить
      </div>
      <Transition name="chart-tools">
        <button
          v-if="isChartActive && !props.isExpanded && !isMobile"
          type="button"
          class="app-page__cell-chart-btn app-page__cell-chart-tip app-page__cell-chart-ignore"
          data-tooltip="Добавить в чёрный список"
          @click="onIgnoreSymbol"
        >
          <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
            <circle cx="10" cy="10" r="7" stroke="currentColor" stroke-width="1.5" />
            <line x1="5.05" y1="5.05" x2="14.95" y2="14.95" stroke="currentColor" stroke-width="1.5" />
          </svg>
        </button>
      </Transition>
      </div>
      <AppChartSidePanel
        v-if="isRightPanelVisible"
        :tabs="rightPanelTabs"
        :active-tab="activeRightTab"
        storage-key="symbol-card"
        :initial-width="460"
        :min-width="320"
        :twap-filters-open="twapFiltersOpen"
        :twap-filters-active="twapFiltersActive"
        :tape-settings-open="tapeSettingsOpen"
        :tape-settings-active="tapeSettingsActive"
        @update:active-tab="onRightPanelTabChange"
        @close-tab="onRightPanelTabClose"
        @reorder-tabs="onTabReorder"
        @tab-action="onTabAction"
      >
        <template #twap>
          <AppTwapPanel
            v-if="props.showTwaps"
            v-model:filter-open="twapFiltersOpen"
            :coin="props.item.baseAsset"
            :current-price="feedbackLastClose"
            @entries-change="onTwapEntriesChange"
            @update:filter-active="twapFiltersActive = $event"
          />
        </template>
        <template #tape>
          <AppTradeTapePanel
            v-if="props.showTape"
            v-model:settings-open="tapeSettingsOpen"
            :coin="props.item.baseAsset"
            :tick-size="props.item.tickSize"
            @update:settings-active="tapeSettingsActive = $event"
          />
        </template>
      </AppChartSidePanel>
    </div>
    <AppChartDrawingOverlays
      :drawings-api="drawings"
      :symbol="props.item.symbol"
      :exchange="props.exchange"
      :exchange-label="props.getExchangeLabel(props.exchange)"
      :server-trend-lines="chartTrendLines"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  & .app-page__cell {
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
    background: var(--app-surface-solid);
    border: 1px solid var(--app-border);
    border-radius: 3px;
    container-type: size;
    container-name: chart-cell;
  }

  & .app-page__cell_expanded {
    border: 0;
    background: transparent;
  }

  & .app-page__cell-chart {
    position: relative;
    flex: 1 1 0;
    min-height: 0;
    display: flex;
    min-width: 0;
  }

  & .app-page__cell-chart-placeholder {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--app-muted);
    font-size: 12px;
    pointer-events: none;
  }

  & .app-page__cell-chart-inner {
    position: relative;
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
  }

  & .chart-tools-enter-active,
  & .chart-tools-leave-active {
    transition: opacity 0.12s ease, transform 0.12s ease;
  }

  & .chart-tools-enter-from,
  & .chart-tools-leave-to {
    opacity: 0;
    transform: translateX(-6px);
  }

  & .app-page__cell-chart-top {
    position: absolute;
    top: 6px;
    left: 6px;
    z-index: 10;
    display: flex;
    align-items: flex-start;
    gap: 6px;
    pointer-events: none;
  }

  & .app-page__cell-chart-tools {
    flex: 1 1 auto;
    min-width: 0;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;

  }

  & .app-page__cell-chart-overlay {
    display: flex;
    flex-direction: column;
    gap: 4px;

    & > * {
      pointer-events: auto;
    }
  }

  & .app-page__cell-chart-toolbar {
    display: flex;
    flex-direction: column;
    gap: 2px;
    pointer-events: auto;
  }

  & .app-page__cell-chart-btn {
    width: 24px;
    height: 24px;
    padding: 0;
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    background: color-mix(in srgb, var(--app-surface), black 20%);
    color: var(--app-text);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: border-color 0.15s;

    svg {
      width: 14px;
      height: 14px;
      display: block;
      opacity: 0.55;
      transition: opacity 0.15s;
    }

    &:hover {
      border-color: var(--app-text);

      svg {
        opacity: 1;
      }
    }
  }

  & .app-page__cell-chart-btn_active {
    background: color-mix(in srgb, var(--app-accent), transparent 40%);
    border-color: var(--app-accent);
    color: #fff;

    svg {
      opacity: 1;
    }
  }

  & .app-page__cell-chart-color-wrap {
    position: relative;
  }

  & .app-page__cell-chart-color-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    display: block;
    border: 1px solid rgb(var(--app-overlay-rgb) / 0.3);
  }

  & .app-page__cell-chart-color-picker {
    position: absolute;
    left: calc(100% + 4px);
    top: 50%;
    transform: translateY(-50%);
    display: flex;
    gap: 3px;
    padding: 4px 5px;
    background: var(--app-surface);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.4);
    z-index: 20;
  }

  & .app-page__cell-chart-color-swatch {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 1px solid transparent;
    cursor: pointer;
    padding: 0;

    &:hover {
      border-color: rgb(var(--app-overlay-rgb) / 0.6);
    }
  }

  & .app-page__cell-chart-color-swatch_active {
    border-color: var(--app-text-strong);
    box-shadow: 0 0 0 1px rgb(var(--app-overlay-rgb) / 0.4);
  }

  & .app-page__cell-chart-tip {
    position: relative;

    &::after {
      content: attr(data-tooltip);
      position: absolute;
      left: calc(100% + 6px);
      top: 50%;
      transform: translateY(-50%);
      padding: 3px 6px;
      border-radius: var(--app-radius-sm);
      background: var(--app-surface-strong);
      border: 1px solid var(--app-border);
      color: var(--app-text);
      font-size: 11px;
      white-space: nowrap;
      pointer-events: none;
      opacity: 0;
      z-index: 30;
      transition: opacity 0.1s ease;
    }

    &:hover:not(:focus)::after {
      opacity: 1;
    }
  }

  & .app-page__cell-chart-clear-btn {
    margin-top: 4px;
    color: var(--app-danger, #ef4444);

    &:hover {
      color: var(--app-danger, #ef4444);
      border-color: var(--app-danger, #ef4444);
    }
  }

  & .app-page__cell-chart-ignore {
    position: absolute;
    right: 6px;
    bottom: 6px;
    z-index: 10;

    &::after {
      left: auto;
      right: calc(100% + 6px);
    }
  }

  & .app-page__cell-chart-drawing-hint {
    position: absolute;
    bottom: 8px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 10;
    padding: 3px 8px;
    background: color-mix(in srgb, var(--app-surface), black 20%);
    border: 1px solid var(--app-border);
    border-radius: var(--app-radius-sm);
    color: var(--app-muted);
    font-size: 11px;
    white-space: nowrap;
    pointer-events: none;
  }

  @container chart-cell (height < 300px) {
    & .app-page__cell-chart-tools {
      flex-direction: row;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;

      & > .app-page__cell-metrics {
        flex-basis: 100%;
      }
    }

    & .app-page__cell-chart-overlay {
      flex-direction: row;
    }

    & .app-page__cell-chart-toolbar {
      flex-direction: row;
      align-items: center;
      gap: 3px;
    }

    & .app-page__cell-chart-tip::after {
      left: 0;
      top: calc(100% + 6px);
      transform: none;
    }

    & .app-page__cell-chart-color-picker {
      left: 0;
      top: calc(100% + 4px);
      transform: none;
    }

    & .app-page__cell-chart-clear-btn {
      margin-top: 0;
      margin-left: 4px;
    }
  }
}

.app-page.app-page_mobile {
  & .app-page__cell-chart {
    flex-direction: column;
  }

  & .app-page__cell-chart-top {
    flex-direction: column;
  }

  & .app-page__cell-chart-toolbar {
    flex-direction: row;
    align-items: center;
    gap: 4px;
  }

  & .app-page__cell-chart-btn {
    width: 30px;
    height: 30px;

    svg {
      width: 16px;
      height: 16px;
    }
  }

  & .app-page__cell-chart-btn:hover:not(.app-page__cell-chart-btn_active) {
    border-color: var(--app-border);

    svg {
      opacity: 0.55;
    }
  }

  & .app-page__cell-chart-tip::after {
    display: none;
  }

  & .app-page__cell-chart-color-picker {
    left: 0;
    top: calc(100% + 4px);
    gap: 6px;
    padding: 6px;
    transform: none;
  }

  & .app-page__cell-chart-color-swatch {
    width: 22px;
    height: 22px;
  }

  & .app-page__cell-chart-clear-btn {
    margin-top: 0;
    margin-left: 4px;
  }

  & .app-page__cell-chart-drawing-hint {
    display: none;
  }
}
</style>
