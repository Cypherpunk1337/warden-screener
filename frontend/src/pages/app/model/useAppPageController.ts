import { supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'
import { EXCHANGE_LABELS as marketLabels } from '@/shared/lib/exchange'
import { EXCHANGE_LOGOS as marketLogos } from '@/shared/lib/exchange'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch, type ComponentPublicInstance, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useRealtimeMetrics, useSymbolsData, useWatchlist, useHotkeys, useSymbolBlacklist } from '@/shared/composables'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import type { MetricsStreamItem } from '@/shared/ws'
import { fromMarketKey, toMarketKey } from '@/shared/lib/exchange'
import { reuseUnchangedItems } from '@/shared/lib/reuseUnchangedItems'
import { LEVEL_TIMEFRAMES, normalizeLevelTimeframes, type LevelTimeframe } from '@/shared/lib/levelTimeframes'
import { formatTime } from './format'
import { useSetupSummary } from './useSetupSummary'
import {
  DEFAULT_GRID,
  DEFAULT_SORT_REFRESH_MODE,
  DEFAULT_TIMEFRAME,
  MOBILE_GRID,
  exchangeOptions,
  type GridSize,
  type AppState,
  type SortRefreshMode,
  type Timeframe,
  buildInitialState,
  buildState,
  getGridPageSize,
  getSortRefreshLabel,
  getTimeframeLabel,
  normalizeGrid,
  normalizeSortRefreshMode,
  sortRefreshOptions,
  timeframeOptions,
  fullscreenTimeframeOptionsWithSeconds,
  writeStoredState,
} from './state'
import type { AppGridItem, AppSettingsSection, ChartMetricKey } from './types'
import { loadSettingsRecord, onAppSettingsApplied, persistSettingsRecord } from './appSettingsStorage'

export const useAppPageController = (options: {
  isSearchLocked?: () => boolean
  isGridViewActive?: () => boolean
  isMobile?: Readonly<Ref<boolean>>
} = {}) => {
const isSearchLocked = options.isSearchLocked ?? (() => false)
const isGridViewActive = options.isGridViewActive ?? (() => true)
const isMobile = options.isMobile ?? ref(false)

const exchange = ref<Exchange>('binance_futures')
const gridSize = ref<GridSize>(DEFAULT_GRID)
const timeframe = ref<Timeframe>(DEFAULT_TIMEFRAME)
const currentPage = ref(0)
const fullscreenExchange = ref<Exchange>('binance_futures')
const fullscreenTimeframe = ref<Timeframe>(DEFAULT_TIMEFRAME)
const isExchangeMenuOpen = ref(false)
const sortRefreshMode = ref<SortRefreshMode>(DEFAULT_SORT_REFRESH_MODE)
const isSortRefreshMenuOpen = ref(false)
const expandedSymbol = ref<string | null>(null)
const expandedSymbolExchange = ref<Exchange | null>(null)
const densityFullscreenOpen = ref(false)
const toolbarRef = ref<HTMLElement | null>(null)
const toolbarHeight = ref(0)
const isSearchModalOpen = ref(false)
const isSettingsModalOpen = ref(false)
const isCustomAlertsModalOpen = ref(false)
const activeSettingsSection = ref<AppSettingsSection>('chart')
const minImpulseVolumeUsd = ref(50_000)
const minImpulseVolumeInputUsd = ref(minImpulseVolumeUsd.value)
const showImpulses = ref(true)
const showDensities = ref(true)
const showTwaps = ref(false)
const showTape = ref(false)
const chartShowBreakoutLevels = ref(false)
const gridSizeDraft = ref<GridSize>(gridSize.value)
const showImpulsesDraft = ref(showImpulses.value)
const showDensitiesDraft = ref(showDensities.value)
const showTwapsDraft = ref(showTwaps.value)
const showVatagaButton = ref(true)
const showTigerTradeButton = ref(true)
const tigerTradeLinkGroup = ref('0')
const showVatagaButtonDraft = ref(showVatagaButton.value)
const showTigerTradeButtonDraft = ref(showTigerTradeButton.value)
const tigerTradeLinkGroupDraft = ref(tigerTradeLinkGroup.value)
const chartShowFunding = ref(false)
const chartShowVolume = ref(false)
const chartShowMarketLevels = ref(true)
const chartShowTrendLines = ref(true)
const chartShowFundingDraft = ref(chartShowFunding.value)
const chartShowVolumeDraft = ref(chartShowVolume.value)
const chartShowTradingSessions = ref(false)
const chartShowTradingSessionsDraft = ref(chartShowTradingSessions.value)
const chartMarketLevelTimeframes = ref<LevelTimeframe[]>([...LEVEL_TIMEFRAMES])
const chartShowTrendLinesDraft = ref(chartShowTrendLines.value)
const chartMarketLevelTimeframesDraft = ref<LevelTimeframe[]>([...chartMarketLevelTimeframes.value])
const chartBreakoutLevelTimeframes = ref<LevelTimeframe[]>([...LEVEL_TIMEFRAMES])
const chartBreakoutLevelTimeframesDraft = ref<LevelTimeframe[]>([...chartBreakoutLevelTimeframes.value])
const chartShowChange24h = ref(true)
const chartShowNatr = ref(true)
const chartShowNatr1m30 = ref(true)
const chartShowNatr5m14 = ref(true)
const chartShowRange5m = ref(true)
const chartShowCorrelation = ref(true)
const chartShowTradesCount = ref(true)
const chartShowVolume24h = ref(true)
const chartShowChange24hDraft = ref(chartShowChange24h.value)
const chartShowNatrDraft = ref(chartShowNatr.value)
const chartShowNatr1m30Draft = ref(chartShowNatr1m30.value)
const chartShowNatr5m14Draft = ref(chartShowNatr5m14.value)
const chartShowRange5mDraft = ref(chartShowRange5m.value)
const chartShowCorrelationDraft = ref(chartShowCorrelation.value)
const chartShowTradesCountDraft = ref(chartShowTradesCount.value)
const chartShowVolume24hDraft = ref(chartShowVolume24h.value)

const metricDrafts: Record<ChartMetricKey, Ref<boolean>> = {
  change24h: chartShowChange24hDraft,
  natr: chartShowNatrDraft,
  natr1m30: chartShowNatr1m30Draft,
  natr5m14: chartShowNatr5m14Draft,
  range5m: chartShowRange5mDraft,
  correlation: chartShowCorrelationDraft,
  tradesCount: chartShowTradesCountDraft,
  volume24h: chartShowVolume24hDraft,
}

const setToolbarRef = (value: Element | ComponentPublicInstance | null): void => {
  toolbarRef.value = value instanceof HTMLElement ? value : null
}

const isSearchTriggerChar = (key: string): boolean => {
  if (key.length !== 1) {
    return false
  }
  if (key >= '0' && key <= '9') {
    return true
  }
  return key.toLowerCase() !== key.toUpperCase()
}

const isEditableFocus = (): boolean => {
  const el = document.activeElement
  if (!el) return false
  if (el instanceof HTMLInputElement) return true
  if (el instanceof HTMLTextAreaElement) return true
  if (el instanceof HTMLElement && el.isContentEditable) return true
  return false
}

const { watchlist, watchGroup, setWatchGroup } = useWatchlist()
const { blacklist, blacklistSet, setBlacklist } = useSymbolBlacklist()
const blacklistDraft = ref<string[]>([...blacklist.value])
const { matchEvent: matchHotkey, activeChartKey } = useHotkeys()
const watchlistOnly = ref(false)
const watchlistGroupOnly = ref<WatchlistGroup | null>(null)

const watchlistMarkets = computed<Array<{ exchange: Exchange; symbol: string; group: WatchlistGroup }>>(() => {
  const result: Array<{ exchange: Exchange; symbol: string; group: WatchlistGroup }> = []
  for (const [key, group] of Object.entries(watchlist.value)) {
    const market = fromMarketKey(key)
    if (market) result.push({ exchange: market.exchange, symbol: market.symbol, group })
  }
  return result
})

const watchlistKeySet = computed<ReadonlySet<string> | null>(() => {
  if (!watchlistOnly.value) return null
  const group = watchlistGroupOnly.value
  return new Set(watchlistMarkets.value
    .filter((market) => group === null || market.group === group)
    .map((market) => toMarketKey(market.exchange, market.symbol)))
})

const getItemWatchGroup = (item: AppGridItem): WatchlistGroup | null =>
  watchGroup(toMarketKey(item.exchange, item.symbol))

const {
  isLoading: isSymbolsDataLoading,
  error: symbolsDataError,
  getTickSize,
  getBaseAsset,
  getSymbolsForExchange,
  findSymbolByBaseAsset,
  searchIndex,
} = useSymbolsData()

const {
  metricsByKey,
  onFlush: onMetricsFlush,
  isLoading: isMetricsLoading,
  initialLoadError: metricsError,
} = useRealtimeMetrics(exchange, {
  autoConnect: true,
})

const expandedExchange = computed<Exchange>(() => expandedSymbolExchange.value ?? exchange.value)

const isExpandedMetricsEnabled = computed(() =>
  expandedSymbol.value !== null && expandedExchange.value !== exchange.value)

const expandedMetricsBaseAssets = computed<string[]>(() => {
  const symbol = expandedSymbol.value
  if (symbol === null) return []
  return [getBaseAsset(expandedExchange.value, symbol)]
})

const { metricsByKey: expandedMetricsByKey } = useRealtimeMetrics(expandedExchange, {
  autoConnect: false,
  enabled: isExpandedMetricsEnabled,
  baseAssets: expandedMetricsBaseAssets,
})

const watchlistTotalCount = computed(() => {
  const listed = new Map<Exchange, Set<string>>()
  let count = 0
  for (const market of watchlistMarkets.value) {
    let symbols = listed.get(market.exchange)
    if (!symbols) {
      symbols = new Set(getSymbolsForExchange(market.exchange).map((symbol) => symbol.toUpperCase()))
      listed.set(market.exchange, symbols)
    }
    if (symbols.has(market.symbol.toUpperCase())) count += 1
  }
  return count
})

const watchlistMetricsByExchange = new Map(exchangeOptions.map((option) => {
  const baseAssets = computed<string[]>(() => [...new Set(watchlistMarkets.value
    .filter((market) => market.exchange === option)
    .map((market) => getBaseAsset(option, market.symbol)))])
  const enabled = computed(() => watchlistOnly.value && option !== exchange.value && baseAssets.value.length > 0)
  const { metricsByKey: optionMetricsByKey, onFlush } = useRealtimeMetrics(ref<Exchange>(option), {
    autoConnect: false,
    enabled,
    baseAssets,
  })
  return [option, { metricsByKey: optionMetricsByKey, onFlush }] as const
}))

const getMarketMetrics = (targetExchange: Exchange, symbol: string): MetricsStreamItem | undefined => {
  const key = toMarketKey(targetExchange, symbol)
  if (targetExchange === exchange.value) return metricsByKey.value[key]
  return watchlistMetricsByExchange.get(targetExchange)?.metricsByKey.value[key]
}

const onAnyMetricsFlush = (handler: () => void): (() => void) => {
  const offs = [onMetricsFlush(handler), ...[...watchlistMetricsByExchange.values()].map((source) => source.onFlush(handler))]
  return () => {
    for (const off of offs) off()
  }
}

const { summaryBySymbol: setupBySymbol } = useSetupSummary(exchange)

const isSymbolsLoading = computed(() => isMetricsLoading.value || isSymbolsDataLoading.value)
const symbolsError = computed(() => metricsError.value ?? symbolsDataError.value)

const marketOrder = ref<string[]>([])
const totalFiltered = ref(0)

let gridSource: Ref<readonly string[]> | null = null

const rebuildSymbolOrder = (): void => {
  const list = gridSource?.value ?? []
  totalFiltered.value = list.length
  marketOrder.value = [...list]
}

const bindGridSource = (source: Ref<readonly string[]>): (() => void) => {
  gridSource = source
  rebuildSymbolOrder()
  return watch(source, () => {
    if (isFullscreen.value) return
    if (sortRefreshMode.value === 'auto' || marketOrder.value.length === 0) syncAndLoad()
  })
}

const onGridSourceSettingsChange = (): void => {
  currentPage.value = 0
  syncAndLoad()
}

const paginatedMarkets = computed<string[]>(() => {
  const offset = currentPage.value * gridPageSize.value
  return marketOrder.value.slice(offset, offset + gridPageSize.value)
})

const getCurrentState = (): AppState =>
  buildState({
    exchange: exchange.value,
    grid: gridSize.value,
    timeframe: timeframe.value,
    page: currentPage.value,
  })

const applyState = (next: AppState): boolean => {
  let changed = false

  if (exchange.value !== next.exchange) {
    exchange.value = next.exchange
    changed = true
  }
  if (gridSize.value !== next.grid) {
    gridSize.value = next.grid
    changed = true
  }
  if (timeframe.value !== next.timeframe) {
    timeframe.value = next.timeframe
    changed = true
  }
  if (currentPage.value !== next.page) {
    currentPage.value = next.page
    changed = true
  }

  return changed
}

const persistState = (): void => {
  writeStoredState(getCurrentState())
}

const isFullscreen = computed(() => expandedSymbol.value !== null)
const activeToolbarExchange = computed<Exchange>(() => exchange.value)
const effectiveGridSize = computed<GridSize>(() => (isMobile.value ? MOBILE_GRID : gridSize.value))
const gridPageSize = computed(() => getGridPageSize(effectiveGridSize.value))
const totalPages = computed(() => {
  if (totalFiltered.value <= 0) {
    return 1
  }
  return Math.max(1, Math.ceil(totalFiltered.value / gridPageSize.value))
})

const pageLabel = computed(() => `${Math.min(currentPage.value + 1, totalPages.value)}/${totalPages.value}`)
const activeToolbarTimeframe = computed<Timeframe>(() => (
  densityFullscreenOpen.value ? fullscreenTimeframe.value : timeframe.value
))
const fullscreenTimeframeOptions = computed<Timeframe[]>(() => {
  const options = supportsSeconds(fullscreenExchange.value)
    ? fullscreenTimeframeOptionsWithSeconds
    : timeframeOptions
  return supportsTwoHours(fullscreenExchange.value) ? options : options.filter((tf) => tf !== '2h')
})
const gridTimeframeOptions = computed<Timeframe[]>(() => (
  supportsTwoHours(exchange.value) ? timeframeOptions : timeframeOptions.filter((tf) => tf !== '2h')
))
const activeToolbarTimeframeOptions = computed<Timeframe[]>(() => (
  densityFullscreenOpen.value ? fullscreenTimeframeOptions.value : gridTimeframeOptions.value
))
const getChangeClass = (value: number): string => {
  if (value > 0) {
    return 'app-page__change_positive'
  }
  if (value < 0) {
    return 'app-page__change_negative'
  }
  return 'app-page__change_neutral'
}

const gridItems = shallowRef<AppGridItem[]>([])

const buildGridItems = (): AppGridItem[] =>
  paginatedMarkets.value.flatMap((key) => {
    const market = fromMarketKey(key)
    if (!market) return []
    const { exchange: itemExchange, symbol } = market
    const metrics = getMarketMetrics(itemExchange, symbol)
    return [{
      exchange: itemExchange,
      symbol,
      baseAsset: getBaseAsset(itemExchange, symbol),
      volumeUsd: metrics?.volume_usd ?? 0,
      change24hPercent: metrics?.change_24h_percent ?? 0,
      natr: metrics?.natr ?? null,
      natr1m30: metrics?.natr_1m_30 ?? null,
      natr5m14: metrics?.natr_5m_14 ?? null,
      range5m: metrics?.range_5m ?? null,
      correlation: metrics?.correlation ?? null,
      tradeCount24h: (itemExchange === 'binance_futures' || itemExchange === 'binance_spot') ? (metrics?.trade_count_24h ?? null) : null,
      tickSize: getTickSize(itemExchange, symbol),
      updatedAtLabel: metrics ? formatTime(metrics.updated_at) : '—',
    }]
  })

const isSameGridItem = (left: AppGridItem, right: AppGridItem): boolean =>
  left.exchange === right.exchange
  && left.symbol === right.symbol
  && left.baseAsset === right.baseAsset
  && left.volumeUsd === right.volumeUsd
  && left.change24hPercent === right.change24hPercent
  && left.natr === right.natr
  && left.natr1m30 === right.natr1m30
  && left.natr5m14 === right.natr5m14
  && left.range5m === right.range5m
  && left.correlation === right.correlation
  && left.tradeCount24h === right.tradeCount24h
  && left.tickSize === right.tickSize

const reuseGridItems = (next: AppGridItem[]): AppGridItem[] =>
  reuseUnchangedItems(gridItems.value, next, isSameGridItem, (existing, candidate) => {
    existing.updatedAtLabel = candidate.updatedAtLabel
  })

watch(paginatedMarkets, () => {
  gridItems.value = reuseGridItems(buildGridItems())
}, { immediate: true })

let gridThrottle: ReturnType<typeof setTimeout> | null = null
const offGridFlush = onAnyMetricsFlush(() => {
  if (!isGridViewActive()) return
  if (gridThrottle) return
  gridThrottle = setTimeout(() => {
    gridThrottle = null
    gridItems.value = reuseGridItems(buildGridItems())
  }, 150)
})

const displayGridItems = computed<AppGridItem[]>(() => gridItems.value)

const expandedItem = computed<AppGridItem | null>(() => {
  const symbol = expandedSymbol.value
  if (!symbol) {
    return null
  }
  const targetExchange = expandedExchange.value
  const key = toMarketKey(targetExchange, symbol)
  const metrics = targetExchange === exchange.value
    ? metricsByKey.value[key]
    : expandedMetricsByKey.value[key] ?? getMarketMetrics(targetExchange, symbol)
  return {
    exchange: targetExchange,
    symbol,
    baseAsset: getBaseAsset(targetExchange, symbol),
    volumeUsd: metrics?.volume_usd ?? 0,
    change24hPercent: metrics?.change_24h_percent ?? 0,
    natr: metrics?.natr ?? null,
    natr1m30: metrics?.natr_1m_30 ?? null,
    natr5m14: metrics?.natr_5m_14 ?? null,
    range5m: metrics?.range_5m ?? null,
    correlation: metrics?.correlation ?? null,
    tradeCount24h: (targetExchange === 'binance_futures' || targetExchange === 'binance_spot') ? (metrics?.trade_count_24h ?? null) : null,
    tickSize: getTickSize(targetExchange, symbol),
    updatedAtLabel: metrics ? formatTime(metrics.updated_at) : '—',
  }
})

const expandedExchangeOptions = computed<Exchange[]>(() => {
  const item = expandedItem.value
  if (!item) {
    return []
  }
  return exchangeOptions.filter((option) =>
    option === expandedExchange.value || findSymbolByBaseAsset(option, item.baseAsset) !== null)
})

const isEmpty = computed(() => !isSymbolsLoading.value && !symbolsError.value && gridItems.value.length === 0)
const canGoPrev = computed(() => currentPage.value > 0 && !isSymbolsLoading.value)
const canGoNext = computed(() => currentPage.value < totalPages.value - 1 && !isSymbolsLoading.value)

const syncAndLoad = (): void => {
  rebuildSymbolOrder()
  persistState()
  persistToolbarSettings()
  const maxPage = Math.max(0, Math.ceil(totalFiltered.value / gridPageSize.value) - 1)
  if (currentPage.value > maxPage) {
    currentPage.value = maxPage
    persistState()
  }
}

const openExpandedChart = (item: AppGridItem, cardTimeframe?: Timeframe): void => {
  if (expandedSymbol.value === item.symbol && expandedExchange.value === item.exchange) {
    closeExpandedChart()
    return
  }
  if (!expandedSymbol.value) {
    fullscreenTimeframe.value = cardTimeframe ?? timeframe.value
  }
  fullscreenExchange.value = item.exchange
  expandedSymbol.value = item.symbol
  expandedSymbolExchange.value = item.exchange === exchange.value ? null : item.exchange
}

const openExpandedChartWithExchange = (symbol: string, targetExchange: Exchange): void => {
  if (expandedSymbol.value === symbol) {
    fullscreenExchange.value = targetExchange
    expandedSymbolExchange.value = targetExchange
    return
  }

  fullscreenExchange.value = targetExchange
  if (!expandedSymbol.value) {
    fullscreenTimeframe.value = timeframe.value
  }
  expandedSymbol.value = symbol
  expandedSymbolExchange.value = targetExchange
}

const closeExpandedChart = (): void => {
  if (!expandedSymbol.value) {
    return
  }
  expandedSymbol.value = null
  expandedSymbolExchange.value = null
}

watch(isGridViewActive, (gridActive, prevGridActive) => {
  if (prevGridActive && !gridActive) {
    closeExpandedChart()
  }
  if (gridActive && !prevGridActive) {
    gridItems.value = reuseGridItems(buildGridItems())
  }
})

const navigateExpandedToAdjacentPage = (direction: 'prev' | 'next'): boolean => {
  if (!expandedSymbol.value) return false
  if (isSymbolsLoading.value) return false

  const targetPage = direction === 'prev' ? currentPage.value - 1 : currentPage.value + 1
  if (targetPage < 0) return false

  const offset = targetPage * gridPageSize.value
  const newPageMarkets = marketOrder.value.slice(offset, offset + gridPageSize.value)
  const targetKey = direction === 'prev'
    ? newPageMarkets[newPageMarkets.length - 1]
    : newPageMarkets[0]
  const target = targetKey ? fromMarketKey(targetKey) : null
  if (!target) return false

  currentPage.value = targetPage
  fullscreenExchange.value = target.exchange
  expandedSymbol.value = target.symbol
  expandedSymbolExchange.value = target.exchange === exchange.value ? null : target.exchange
  syncAndLoad()
  return true
}

const onExchangeChange = (nextExchange: Exchange): void => {
  if (exchange.value === nextExchange) {
    return
  }
  if (!supportsTwoHours(nextExchange) && timeframe.value === '2h') timeframe.value = '1h'
  exchange.value = nextExchange
  currentPage.value = 0
  syncAndLoad()
}

const onGridChange = (rawGrid: GridSize): void => {
  const nextGrid = normalizeGrid(rawGrid)
  if (nextGrid === gridSize.value) {
    return
  }

  const previousOffset = currentPage.value * gridPageSize.value
  gridSize.value = nextGrid
  currentPage.value = Math.floor(previousOffset / gridPageSize.value)
  syncAndLoad()
}

watch(isMobile, () => syncAndLoad())

const onTimeframeChange = (nextTimeframe: Timeframe): void => {
  if (densityFullscreenOpen.value) {
    if (fullscreenTimeframe.value === nextTimeframe) {
      return
    }
    fullscreenTimeframe.value = nextTimeframe
    return
  }

  if (timeframe.value === nextTimeframe) {
    return
  }

  timeframe.value = nextTimeframe
  persistState()
}

const onExpandedTimeframeChange = (nextTimeframe: Timeframe): void => {
  if (fullscreenTimeframe.value === nextTimeframe) {
    return
  }
  fullscreenTimeframe.value = nextTimeframe
}

const onExpandedExchangeChange = (nextExchange: Exchange): void => {
  const currentSymbol = expandedSymbol.value
  if (!currentSymbol || expandedExchange.value === nextExchange) {
    return
  }
  const baseAsset = getBaseAsset(expandedExchange.value, currentSymbol)
  const nextSymbol = findSymbolByBaseAsset(nextExchange, baseAsset)
  if (nextSymbol === null) {
    return
  }
  if (!supportsSeconds(nextExchange) && (fullscreenTimeframe.value === '1s' || fullscreenTimeframe.value === '5s' || fullscreenTimeframe.value === '15s')) fullscreenTimeframe.value = '1m'
  if (!supportsTwoHours(nextExchange) && fullscreenTimeframe.value === '2h') fullscreenTimeframe.value = '1h'
  fullscreenExchange.value = nextExchange
  expandedSymbolExchange.value = nextExchange
  expandedSymbol.value = nextSymbol
}

const setDensityFullscreenOpen = (open: boolean): void => {
  if (open) {
    if (densityFullscreenOpen.value) return
    if (!expandedSymbol.value) {
      fullscreenTimeframe.value = timeframe.value
    }
    densityFullscreenOpen.value = true
    return
  }
  if (!densityFullscreenOpen.value) return
  densityFullscreenOpen.value = false
}

let sortRefreshIntervalId: number | null = null

const teardownSortRefresh = (): void => {
  if (sortRefreshIntervalId !== null) {
    window.clearInterval(sortRefreshIntervalId)
    sortRefreshIntervalId = null
  }
}

const applySortRefreshMode = (mode: SortRefreshMode): void => {
  teardownSortRefresh()
  if (mode === '5s' || mode === '15s') {
    const intervalMs = mode === '5s' ? 5_000 : 15_000
    sortRefreshIntervalId = window.setInterval(() => {
      if (isFullscreen.value) return
      rebuildSymbolOrder()
    }, intervalMs)
  }
}

watch(sortRefreshMode, (mode) => {
  applySortRefreshMode(mode)
})

watch(blacklistSet, () => {
  rebuildSymbolOrder()
})

const onSortRefreshDropdownToggle = (): void => {
  isSortRefreshMenuOpen.value = !isSortRefreshMenuOpen.value
}

const onSortRefreshOptionSelect = (option: SortRefreshMode): void => {
  isSortRefreshMenuOpen.value = false
  if (sortRefreshMode.value === option) {
    return
  }
  sortRefreshMode.value = option
  persistPartialSettings({ home_sort_refresh_mode: option })
}

const onManualSortRefresh = (): void => {
  rebuildSymbolOrder()
}

const exchangeLabels: Record<Exchange, string> = marketLabels
const exchangeLogos: Record<Exchange, string> = marketLogos
const getExchangeLabel = (value: Exchange): string => exchangeLabels[value]
const getExchangeLogo = (value: Exchange): string => exchangeLogos[value]
const onPrevPage = (): void => {
  if (!canGoPrev.value) {
    return
  }
  currentPage.value -= 1
  syncAndLoad()
}

const onNextPage = (): void => {
  if (!canGoNext.value) {
    return
  }
  currentPage.value += 1
  syncAndLoad()
}

const onWatchlistFilterSelect = (scope: WatchlistGroup | 'all' | null): void => {
  if (scope === null) {
    watchlistOnly.value = false
    watchlistGroupOnly.value = null
  } else {
    watchlistOnly.value = true
    watchlistGroupOnly.value = scope === 'all' ? null : scope
  }
  currentPage.value = 0
  syncAndLoad()
}

const onSetItemWatchGroup = (item: AppGridItem, group: WatchlistGroup | null): void => {
  setWatchGroup(toMarketKey(item.exchange, item.symbol), group)
  if (watchlistOnly.value) syncAndLoad()
}

const onSidebarSetWatchGroup = (marketKey: string, group: WatchlistGroup | null): void => {
  setWatchGroup(marketKey, group)
  if (watchlistOnly.value) syncAndLoad()
}

const onWindowKeydown = (event: KeyboardEvent): void => {
  if (event.key === 'Escape' && isSettingsModalOpen.value) {
    isSettingsModalOpen.value = false
    return
  }
  if (event.key === 'Escape' && isCustomAlertsModalOpen.value) {
    isCustomAlertsModalOpen.value = false
    return
  }
  if (event.key === 'Escape' && isExchangeMenuOpen.value) {
    isExchangeMenuOpen.value = false
    return
  }
  if (event.key === 'Escape' && isSortRefreshMenuOpen.value) {
    isSortRefreshMenuOpen.value = false
    return
  }
  if (event.key === 'Escape') {
    if (isSearchModalOpen.value) {
      isSearchModalOpen.value = false
      return
    }
    closeExpandedChart()
    return
  }
  
  if (isSearchModalOpen.value || isSettingsModalOpen.value || isCustomAlertsModalOpen.value) {
    return
  }

  if (isEditableFocus()) {
    return
  }

  const hotkeyAction = matchHotkey(event)
  if (hotkeyAction === 'refresh_grid') {
    event.preventDefault()
    onManualSortRefresh()
    return
  }
  if (hotkeyAction && activeChartKey.value) {
    event.preventDefault()
    window.dispatchEvent(new CustomEvent('warden-hotkey', { detail: hotkeyAction }))
    return
  }

  if (isSearchLocked()) {
    return
  }

  if (isSearchTriggerChar(event.key) && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey) {
    isSearchModalOpen.value = true
  }
}

const onWindowPointerDown = (event: PointerEvent): void => {
  if (
    !isExchangeMenuOpen.value
    && !isSortRefreshMenuOpen.value
  ) {
    return
  }
  const target = event.target
  if (target instanceof Element && target.closest('.ui-term-popover')) {
    return
  }
  isExchangeMenuOpen.value = false
  isSortRefreshMenuOpen.value = false
}

const updateToolbarHeight = (): void => {
  toolbarHeight.value = toolbarRef.value?.offsetHeight ?? 0
}

const onExchangeDropdownToggle = (): void => {
  isExchangeMenuOpen.value = !isExchangeMenuOpen.value
}

const onExchangeOptionSelect = (nextExchange: Exchange): void => {
  isExchangeMenuOpen.value = false
  onExchangeChange(nextExchange)
}

const handleSymbolSelect = (payload: { symbol: string; exchange: Exchange }): void => {
  const upperSymbol = payload.symbol.toUpperCase()
  const targetSymbol = getSymbolsForExchange(payload.exchange).find((item) => item.toUpperCase() === upperSymbol) ?? upperSymbol
  openExpandedChartWithExchange(targetSymbol, payload.exchange)
}

const onSettingsOpen = (section: AppSettingsSection = 'chart'): void => {
  activeSettingsSection.value = section
  minImpulseVolumeInputUsd.value = minImpulseVolumeUsd.value
  gridSizeDraft.value = gridSize.value
  showImpulsesDraft.value = showImpulses.value
  showDensitiesDraft.value = showDensities.value
  showTwapsDraft.value = showTwaps.value
  showVatagaButtonDraft.value = showVatagaButton.value
  showTigerTradeButtonDraft.value = showTigerTradeButton.value
  tigerTradeLinkGroupDraft.value = tigerTradeLinkGroup.value
  chartShowFundingDraft.value = chartShowFunding.value
  chartShowVolumeDraft.value = chartShowVolume.value
  chartShowTradingSessionsDraft.value = chartShowTradingSessions.value
  chartShowTrendLinesDraft.value = chartShowTrendLines.value
  chartMarketLevelTimeframesDraft.value = [...chartMarketLevelTimeframes.value]
  chartBreakoutLevelTimeframesDraft.value = [...chartBreakoutLevelTimeframes.value]
  chartShowChange24hDraft.value = chartShowChange24h.value
  chartShowNatrDraft.value = chartShowNatr.value
  chartShowNatr1m30Draft.value = chartShowNatr1m30.value
  chartShowNatr5m14Draft.value = chartShowNatr5m14.value
  chartShowRange5mDraft.value = chartShowRange5m.value
  chartShowCorrelationDraft.value = chartShowCorrelation.value
  chartShowTradesCountDraft.value = chartShowTradesCount.value
  chartShowVolume24hDraft.value = chartShowVolume24h.value
  blacklistDraft.value = [...blacklist.value]
  isSettingsModalOpen.value = true
}

const onSettingsClose = (): void => {
  isSettingsModalOpen.value = false
}

const digitsOnly = (value: string): string => value.replace(/\D+/g, '')

const toNonNegativeIntFromDigits = (value: string, fallback: number): number => {
  const sanitized = digitsOnly(value)
  if (!sanitized) {
    return fallback
  }
  const parsed = Number(sanitized)
  if (!Number.isFinite(parsed)) {
    return fallback
  }
  return Math.max(0, Math.floor(parsed))
}

const onMinImpulseVolumeInput = (event: Event): void => {
  const target = event.target as HTMLInputElement
  const nextValue = toNonNegativeIntFromDigits(target.value, minImpulseVolumeInputUsd.value)
  target.value = String(nextValue)
  minImpulseVolumeInputUsd.value = nextValue
}

const onMinImpulseVolumeCommit = (event: Event): void => {
  const target = event.target as HTMLInputElement
  const nextValue = toNonNegativeIntFromDigits(target.value, 0)
  target.value = String(nextValue)
  minImpulseVolumeInputUsd.value = nextValue
}

const onShowImpulsesChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  showImpulsesDraft.value = target.checked
}

const onShowDensitiesChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  showDensitiesDraft.value = target.checked
}

const onShowTwapsChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  showTwapsDraft.value = target.checked
}

const toggleShowImpulses = (): void => {
  showImpulses.value = !showImpulses.value
  persistPartialSettings({ setup_show_impulses: showImpulses.value })
}

const hideChartIndicator = (): void => {
  chartShowVolume.value = false
  chartShowVolumeDraft.value = false
  persistPartialSettings({ chart_show_volume: false })
}

const toggleShowDensities = (): void => {
  showDensities.value = !showDensities.value
  persistPartialSettings({ show_densities: showDensities.value })
}

const toggleShowTwaps = (): void => {
  showTwaps.value = !showTwaps.value
  persistPartialSettings({ setup_show_twaps: showTwaps.value })
}

const toggleShowTape = (): void => {
  showTape.value = !showTape.value
}

const setMinImpulseVolumeUsd = (value: number): void => {
  minImpulseVolumeUsd.value = value
  minImpulseVolumeInputUsd.value = value
  persistPartialSettings({ setup_min_impulse_volume_usd: value })
}

const onShowVatagaButtonChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  showVatagaButtonDraft.value = target.checked
}

const onShowTigerTradeButtonChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  showTigerTradeButtonDraft.value = target.checked
}

const onTigerTradeLinkGroupChange = (value: string): void => {
  tigerTradeLinkGroupDraft.value = value
}

const onChartShowFundingChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  chartShowFundingDraft.value = target.checked
}

const onChartShowVolumeChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  chartShowVolumeDraft.value = target.checked
}

const onChartShowTradingSessionsChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  chartShowTradingSessionsDraft.value = target.checked
}


const onChartShowTrendLinesChange = (event: Event): void => {
  const target = event.target as HTMLInputElement
  chartShowTrendLinesDraft.value = target.checked
}

const onChartMetricChange = (metric: ChartMetricKey, event: Event): void => {
  const target = event.target as HTMLInputElement
  metricDrafts[metric].value = target.checked
}

const onChartMarketLevelTimeframesChange = (timeframes: LevelTimeframe[]): void => {
  chartMarketLevelTimeframesDraft.value = timeframes
}

const onChartBreakoutLevelTimeframesChange = (timeframes: LevelTimeframe[]): void => {
  chartBreakoutLevelTimeframesDraft.value = timeframes
}

const isSettingsSaving = ref(false)
const DEFAULT_MIN_IMPULSE_VOLUME_USD = 50_000
const DEFAULT_SHOW_IMPULSES = true
const DEFAULT_SHOW_DENSITIES = true
const DEFAULT_SHOW_TWAPS = false
const DEFAULT_CHART_SHOW_BREAKOUT_LEVELS = false
const DEFAULT_CHART_SHOW_FUNDING = false
const DEFAULT_CHART_SHOW_VOLUME = false
const DEFAULT_CHART_SHOW_MARKET_LEVELS = true
const DEFAULT_CHART_SHOW_TREND_LINES = true

const loadSettingsStorage = (): Record<string, unknown> => loadSettingsRecord()

const persistSettingsStorage = (settings: Record<string, unknown>): void => {
  persistSettingsRecord(settings)
}

const persistPartialSettings = (patch: Record<string, unknown>): void => {
  const base = loadSettingsStorage()
  persistSettingsStorage({ ...base, ...patch })
}

const persistToolbarSettings = (): void => {
  persistPartialSettings({
    home_exchange: exchange.value,
    grid: gridSize.value,
  })
}

const buildSettingsRecord = (): Record<string, unknown> => {
  const base = loadSettingsStorage()
  return {
    ...base,
    setup_min_impulse_volume_usd: minImpulseVolumeInputUsd.value,
    setup_show_impulses: showImpulsesDraft.value,
    show_densities: showDensitiesDraft.value,
    setup_show_twaps: showTwapsDraft.value,
    chart_show_breakout_levels: chartBreakoutLevelTimeframesDraft.value.length > 0,
    show_vataga_button: showVatagaButtonDraft.value,
    show_tigertrade_button: showTigerTradeButtonDraft.value,
    tigertrade_link_group: tigerTradeLinkGroupDraft.value,
    chart_show_funding: chartShowFundingDraft.value,
    chart_show_volume: chartShowVolumeDraft.value,
    chart_show_trading_sessions: chartShowTradingSessionsDraft.value,
    chart_show_market_levels: chartMarketLevelTimeframesDraft.value.length > 0,
    chart_market_level_timeframes: [...chartMarketLevelTimeframesDraft.value],
    chart_breakout_level_timeframes: [...chartBreakoutLevelTimeframesDraft.value],
    chart_show_trend_lines: chartShowTrendLinesDraft.value,
    chart_show_change_24h: chartShowChange24hDraft.value,
    chart_show_natr: chartShowNatrDraft.value,
    chart_show_natr_1m_30: chartShowNatr1m30Draft.value,
    chart_show_natr_5m_14: chartShowNatr5m14Draft.value,
    chart_show_range_5m: chartShowRange5mDraft.value,
    chart_show_correlation: chartShowCorrelationDraft.value,
    chart_show_trades_count: chartShowTradesCountDraft.value,
    chart_show_volume_24h: chartShowVolume24hDraft.value,
    home_exchange: exchange.value,
    grid: gridSize.value,
  }
}

const toBooleanConfigValue = (value: unknown): boolean | null => {
  if (typeof value === 'boolean') {
    return value
  }
  if (typeof value === 'number') {
    return value !== 0
  }
  if (typeof value === 'string') {
    const normalized = value.trim().toLowerCase()
    if (normalized === 'true' || normalized === '1') {
      return true
    }
    if (normalized === 'false' || normalized === '0') {
      return false
    }
  }
  return null
}

const applySettings = (settings: Record<string, unknown>): void => {
  const hasGrid = Object.prototype.hasOwnProperty.call(settings, 'grid')
  const rawSetupMinImpulse = Number(settings.setup_min_impulse_volume_usd)
  const rawExchange = settings.home_exchange
  const rawGrid = settings.grid
  const rawShowImpulses = toBooleanConfigValue(settings.setup_show_impulses)
  const rawShowDensities = toBooleanConfigValue(settings.show_densities)
  const rawShowTwaps = toBooleanConfigValue(settings.setup_show_twaps)
  const rawShowBreakoutLevels = toBooleanConfigValue(settings.chart_show_breakout_levels)
  const rawShowVatagaButton = toBooleanConfigValue(settings.show_vataga_button)
  const rawShowTigerTradeButton = toBooleanConfigValue(settings.show_tigertrade_button)
  const rawTigerTradeLinkGroup = settings.tigertrade_link_group
  const rawChartShowFunding = toBooleanConfigValue(settings.chart_show_funding)
  const rawChartShowVolume = toBooleanConfigValue(settings.chart_show_volume)
  const rawChartShowMarketLevels = toBooleanConfigValue(settings.chart_show_market_levels)
  const rawChartShowTrendLines = toBooleanConfigValue(settings.chart_show_trend_lines)
  const rawChartMarketLevelTimeframes = normalizeLevelTimeframes(settings.chart_market_level_timeframes)
  const rawChartBreakoutLevelTimeframes = normalizeLevelTimeframes(settings.chart_breakout_level_timeframes)
  const rawMetrics: Record<ChartMetricKey, boolean | null> = {
    change24h: toBooleanConfigValue(settings.chart_show_change_24h),
    natr: toBooleanConfigValue(settings.chart_show_natr),
    natr1m30: toBooleanConfigValue(settings.chart_show_natr_1m_30),
    natr5m14: toBooleanConfigValue(settings.chart_show_natr_5m_14),
    range5m: toBooleanConfigValue(settings.chart_show_range_5m),
    correlation: toBooleanConfigValue(settings.chart_show_correlation),
    tradesCount: toBooleanConfigValue(settings.chart_show_trades_count),
    volume24h: toBooleanConfigValue(settings.chart_show_volume_24h),
  }
  const rawSortRefreshMode = settings.home_sort_refresh_mode

  if (typeof rawExchange === 'string' && (exchangeOptions as readonly string[]).includes(rawExchange)) {
    exchange.value = rawExchange as Exchange
  }
  if (hasGrid) {
    gridSize.value = normalizeGrid(rawGrid)
  }
  if (Number.isFinite(rawSetupMinImpulse)) {
    const normalizedMin = Math.max(0, Math.floor(rawSetupMinImpulse))
    minImpulseVolumeUsd.value = normalizedMin
    minImpulseVolumeInputUsd.value = normalizedMin
  } else {
    minImpulseVolumeUsd.value = DEFAULT_MIN_IMPULSE_VOLUME_USD
    minImpulseVolumeInputUsd.value = DEFAULT_MIN_IMPULSE_VOLUME_USD
  }
  if (rawShowImpulses !== null) {
    showImpulses.value = rawShowImpulses
  } else {
    showImpulses.value = DEFAULT_SHOW_IMPULSES
  }
  if (rawShowDensities !== null) {
    showDensities.value = rawShowDensities
  } else {
    showDensities.value = DEFAULT_SHOW_DENSITIES
  }
  if (rawShowTwaps !== null) {
    showTwaps.value = rawShowTwaps
  } else {
    showTwaps.value = DEFAULT_SHOW_TWAPS
  }
  if (rawShowVatagaButton !== null) {
    showVatagaButton.value = rawShowVatagaButton
  }
  if (rawShowTigerTradeButton !== null) {
    showTigerTradeButton.value = rawShowTigerTradeButton
  }
  if (typeof rawTigerTradeLinkGroup === 'string') {
    tigerTradeLinkGroup.value = rawTigerTradeLinkGroup
  }
  if (rawChartShowFunding !== null) {
    chartShowFunding.value = rawChartShowFunding
  } else {
    chartShowFunding.value = DEFAULT_CHART_SHOW_FUNDING
  }
  chartShowTradingSessions.value = toBooleanConfigValue(settings.chart_show_trading_sessions) ?? false
  if (rawChartShowVolume !== null) {
    chartShowVolume.value = rawChartShowVolume
  } else {
    chartShowVolume.value = DEFAULT_CHART_SHOW_VOLUME
  }
  if (rawChartShowTrendLines !== null) {
    chartShowTrendLines.value = rawChartShowTrendLines
  } else {
    chartShowTrendLines.value = DEFAULT_CHART_SHOW_TREND_LINES
  }
  const marketLevelsEnabled = rawChartShowMarketLevels ?? DEFAULT_CHART_SHOW_MARKET_LEVELS
  const breakoutLevelsEnabled = rawShowBreakoutLevels ?? DEFAULT_CHART_SHOW_BREAKOUT_LEVELS
  chartMarketLevelTimeframes.value = marketLevelsEnabled
    ? rawChartMarketLevelTimeframes ?? [...LEVEL_TIMEFRAMES]
    : []
  chartBreakoutLevelTimeframes.value = breakoutLevelsEnabled
    ? rawChartBreakoutLevelTimeframes ?? [...LEVEL_TIMEFRAMES]
    : []
  chartShowMarketLevels.value = chartMarketLevelTimeframes.value.length > 0
  chartShowBreakoutLevels.value = chartBreakoutLevelTimeframes.value.length > 0
  chartShowChange24h.value = rawMetrics.change24h ?? true
  chartShowNatr.value = rawMetrics.natr ?? true
  chartShowNatr1m30.value = rawMetrics.natr1m30 ?? true
  chartShowNatr5m14.value = rawMetrics.natr5m14 ?? true
  chartShowRange5m.value = rawMetrics.range5m ?? true
  chartShowCorrelation.value = rawMetrics.correlation ?? true
  chartShowTradesCount.value = rawMetrics.tradesCount ?? true
  chartShowVolume24h.value = rawMetrics.volume24h ?? true
  sortRefreshMode.value = normalizeSortRefreshMode(rawSortRefreshMode)
}

const loadUserSettings = (): void => {
  const settings = loadSettingsStorage()
  applySettings(settings)
  persistState()
}

const saveUserSettings = (): void => {
  if (isSettingsSaving.value) {
    return
  }
  isSettingsSaving.value = true
  try {
    const previousExchange = exchange.value
    const settings = buildSettingsRecord()
    persistSettingsStorage(settings)
    applySettings(settings)
    setBlacklist(blacklistDraft.value)
    onGridChange(gridSizeDraft.value)
    if (exchange.value !== previousExchange) {
      currentPage.value = 0
      syncAndLoad()
    }
  } finally {
    isSettingsSaving.value = false
  }
}

const gridColumns = computed(() => {
  const [cols] = effectiveGridSize.value.split('x')
  return Number(cols)
})

const gridRows = computed(() => {
  const [, rows] = effectiveGridSize.value.split('x')
  return Number(rows)
})

const areImpulseSettingsDisabled = computed(() => !showImpulsesDraft.value)

let stopAppSettingsSync: (() => void) | null = null

onMounted(() => {
  stopAppSettingsSync = onAppSettingsApplied(() => applySettings(loadSettingsStorage()))
  window.addEventListener('keydown', onWindowKeydown)
  window.addEventListener('pointerdown', onWindowPointerDown)
  window.addEventListener('resize', updateToolbarHeight)
  applyState(buildInitialState())
  fullscreenExchange.value = exchange.value
  fullscreenTimeframe.value = timeframe.value
  persistState()
  updateToolbarHeight()
  loadUserSettings()
  syncAndLoad()
})

watch(isMetricsLoading, (loading) => {
  if (!loading) {
    rebuildSymbolOrder()
  }
})

watch(isSymbolsDataLoading, (loading) => {
  if (!loading) {
    rebuildSymbolOrder()
  }
})

watch(gridItems, (items) => {
  if (!expandedSymbol.value) {
    return
  }
  if (expandedSymbolExchange.value) {
    return
  }
  if (!items.some((item) => item.symbol === expandedSymbol.value)) {
    closeExpandedChart()
  }
})

onBeforeUnmount(() => {
  stopAppSettingsSync?.()
  stopAppSettingsSync = null
  offGridFlush()
  if (gridThrottle) clearTimeout(gridThrottle)
  teardownSortRefresh()
  window.removeEventListener('keydown', onWindowKeydown)
  window.removeEventListener('pointerdown', onWindowPointerDown)
  window.removeEventListener('resize', updateToolbarHeight)
})

return {
  exchange,
  gridSize,
  timeframe,
  currentPage,
  fullscreenExchange,
  fullscreenTimeframe,
  isExchangeMenuOpen,
  sortRefreshMode,
  isSortRefreshMenuOpen,
  sortRefreshOptions,
  getSortRefreshLabel,
  expandedSymbol,
  expandedSymbolExchange,
  toolbarHeight,
  isSearchModalOpen,
  isSettingsModalOpen,
  isCustomAlertsModalOpen,
  activeSettingsSection,
  minImpulseVolumeUsd,
  minImpulseVolumeInputUsd,
  gridSizeDraft,
  showImpulses,
  showImpulsesDraft,
  showDensities,
  showDensitiesDraft,
  showTwaps,
  showTwapsDraft,
  toggleShowTwaps,
  onShowTwapsChange,
  showTape,
  toggleShowTape,
  chartShowBreakoutLevels,
  showVatagaButton,
  showVatagaButtonDraft,
  showTigerTradeButton,
  showTigerTradeButtonDraft,
  tigerTradeLinkGroup,
  tigerTradeLinkGroupDraft,
  chartShowFunding,
  chartShowFundingDraft,
  chartShowVolume,
  chartShowVolumeDraft,
  chartShowTradingSessions,
  chartShowTradingSessionsDraft,
  chartShowMarketLevels,
  chartShowTrendLines,
  chartShowTrendLinesDraft,
  chartMarketLevelTimeframes,
  chartMarketLevelTimeframesDraft,
  chartBreakoutLevelTimeframes,
  chartBreakoutLevelTimeframesDraft,
  chartShowChange24h,
  chartShowNatr,
  chartShowNatr1m30,
  chartShowNatr5m14,
  chartShowRange5m,
  chartShowCorrelation,
  chartShowTradesCount,
  chartShowVolume24h,
  chartShowChange24hDraft,
  chartShowNatrDraft,
  chartShowNatr1m30Draft,
  chartShowNatr5m14Draft,
  chartShowRange5mDraft,
  chartShowCorrelationDraft,
  chartShowTradesCountDraft,
  chartShowVolume24hDraft,
  blacklistDraft,
  searchIndex,
  isFullscreen,
  activeToolbarExchange,
  gridPageSize,
  totalPages,
  pageLabel,
  activeToolbarTimeframe,
  activeToolbarTimeframeOptions,
  fullscreenTimeframeOptions,
  displayGridItems,
  expandedItem,
  expandedExchange,
  expandedExchangeOptions,
  isSymbolsLoading,
  isEmpty,
  canGoPrev,
  canGoNext,
  isSettingsSaving,
  gridColumns,
  gridRows,
  areImpulseSettingsDisabled,
  exchangeOptions,
  timeframeOptions,
  getChangeClass,
  getTimeframeLabel,
  getExchangeLabel,
  getExchangeLogo,
  onExchangeDropdownToggle,
  onExchangeOptionSelect,
  onSortRefreshDropdownToggle,
  onSortRefreshOptionSelect,
  onManualSortRefresh,
  bindGridSource,
  onGridSourceSettingsChange,
  watchlistKeySet,
  watchlistTotalCount,
  onTimeframeChange,
  onExpandedTimeframeChange,
  onExpandedExchangeChange,
  setDensityFullscreenOpen,
  onPrevPage,
  onNextPage,
  openExpandedChart,
  closeExpandedChart,
  navigateExpandedToAdjacentPage,
  handleSymbolSelect,
  onSettingsOpen,
  onSettingsClose,
  onShowImpulsesChange,
  onShowDensitiesChange,
  toggleShowImpulses,
  toggleShowDensities,
  hideChartIndicator,
  setMinImpulseVolumeUsd,
  onMinImpulseVolumeInput,
  onMinImpulseVolumeCommit,
  onShowVatagaButtonChange,
  onShowTigerTradeButtonChange,
  onTigerTradeLinkGroupChange,
  onChartShowFundingChange,
  onChartShowVolumeChange,
  onChartShowTradingSessionsChange,
  onChartShowTrendLinesChange,
  onChartMarketLevelTimeframesChange,
  onChartBreakoutLevelTimeframesChange,
  onChartMetricChange,
  saveUserSettings,
  setToolbarRef,
  updateToolbarHeight,
  metricsByKey,
  setupBySymbol,
  getMarketMetrics,
  onAnyMetricsFlush,
  getBaseAsset,
  getTickSize,
  getSymbolsForExchange,
  findSymbolByBaseAsset,
  watchlistOnly,
  watchlistGroupOnly,
  getItemWatchGroup,
  watchlist,
  watchGroup,
  onWatchlistFilterSelect,
  onSetItemWatchGroup,
  onSidebarSetWatchGroup,
  setWatchGroup,
}
}
