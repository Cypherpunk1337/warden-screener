<script setup lang="ts">
import { SECOND_TIMEFRAMES } from '../model/state'
import { supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'
import { computed, nextTick, onBeforeUnmount, onMounted, provide, ref, shallowRef, watch } from 'vue'
import { clearAllDrawings } from '@/shared/lib/charts/drawingStorage'
import { SymbolSearchModal } from '@/features/symbol-search'
import { toExchangeKey } from '@/shared/lib/exchange'
import { useInfoModal } from '@/shared/composables/useInfoModal'
import {
  useDensityNotificationSettings,
  type DensityNotificationSettings,
} from '@/shared/composables/useDensityNotificationSettings'
import {
  useImpulseNotificationSettings,
  type ImpulseNotificationSettings,
} from '@/shared/composables/useImpulseNotificationSettings'
import { useBigTradeNotificationSettings } from '@/shared/composables/useBigTradeNotificationSettings'
import { useRealtimeBigTrades } from '@/shared/composables/useRealtimeBigTrades'
import {
  useTwapNotificationSettings,
  type TwapNotificationSettings,
} from '@/shared/composables/useTwapNotificationSettings'
import {
  useUptickNotificationSettings,
  type UptickNotificationSettings,
} from '@/shared/composables/useUptickNotificationSettings'
import { useAlertPreferences } from '@/shared/composables/useAlertPreferences'
import type { AlertPreferences, DensityMode, TgChartPreference, TgChartSection } from '@/shared/api/types'
import {
  useNotificationSoundSettings,
  type NotificationSoundSettings,
  type NotificationSoundType,
} from '@/shared/composables'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import { ACTIVE_ALERTS_KEY, useActiveAlerts } from '@/shared/composables/useActiveAlerts'
import { ACTIVE_TREND_ALERTS_KEY, useActiveTrendAlerts } from '@/shared/composables/useActiveTrendAlerts'
import { useRealtimeAlerts } from '@/shared/composables/useRealtimeAlerts'
import { useRealtimeMetrics } from '@/shared/composables/useRealtimeMetrics'
import { CustomAlertTriggeredKey, useRealtimeCustomAlerts } from '@/shared/composables/useRealtimeCustomAlerts'
import { useRealtimeImpulses } from '@/shared/composables/useRealtimeImpulses'
import { useRealtimeUpticks } from '@/shared/composables/useRealtimeUpticks'
import { useTelegramStatus } from '@/shared/composables/useTelegramStatus'
import { useIsMobile } from '@/shared/composables/useIsMobile'
import type { LegacyDensitySettings } from '../model/density/legacySettings'
import type { DensitySettings } from '../model/density/settings'
import { useDensityPreferences } from '../model/density/useDensityPreferences'
import { useLegacyDensityServerInfo } from '../model/density/useLegacyDensityServerInfo'
import { DensityViewKey } from '../model/density/view'
import { DensityWorkspaceContextKey } from '../model/density/workspaceContext'
import { useRealtimeDensityNotifications } from '../model/useRealtimeDensityNotifications'
import { useRealtimeTwapNotifications } from '../model/useRealtimeTwapNotifications'
import { useAppPageController } from '../model/useAppPageController'
import { setNotificationSoundMuted } from '@/shared/composables/useNotificationSound'
import { useWorkspaces } from '../model/useWorkspaces'
import { BreakoutLevelTimeframesKey, GlobalChartSettingsKey, MarketLevelTimeframesKey, OpenAppSettingsKey, TigerTradeLinkGroupKey } from '../model/useGlobalChartSettings'
import { isAnyChartLoading } from '../model/chartsLoadingRegistry'
import { useAppSidebar } from '../model/useAppSidebar'
import { useSidebarColumns, computeSidebarWidth, type SidebarColumnKey } from '../model/useSidebarColumns'
import { useSidebarFilters, SIDEBAR_NUMERIC_COLUMN_KEYS, type SidebarNumericColumnKey } from '../model/useSidebarFilters'
import AppDensities from './AppDensities.vue'
import AppGrid from './AppGrid.vue'
import AppExpandedChartModal from './AppExpandedChartModal.vue'
import AppScalpingLayoutMenu from './AppScalpingLayoutMenu.vue'
import InfoModal from '@/shared/ui/info-modal/ui/InfoModal.vue'
import type { Exchange } from '@/shared/api'
import { openInTigerTradeOrNotify } from '@/shared/lib/tigertrade'
import { openInVatagaOrNotify } from '@/shared/lib/vataga'
import { toMarketKey } from '@/shared/lib/exchange'
import { formatTime } from '../model/format'
import { EXPANDED_CHART_ANIMATION_MS } from '../model/expandedChart'
import { fullscreenTimeframeOptionsWithSeconds, type Timeframe } from '../model/state'
import type { AppGridItem } from '../model/types'
import AppNotificationOverlay from './AppNotificationOverlay.vue'
import AppSettingsModal from './AppSettingsModal.vue'
import AppCustomAlertsModal from './AppCustomAlertsModal.vue'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import AppGridToolbar from './AppGridToolbar.vue'
import AppMobilePagerBar from './AppMobilePagerBar.vue'
import AppScalping from './AppScalping.vue'
import AppWorkspaces from './AppWorkspaces.vue'
import { applyAppThemeToDocument, clearAppThemeFromDocument, useAppTheme } from '@/shared/lib/appTheme'

const isMobile = useIsMobile()

const { settings: impulseSettings, createDraft, commitDraft } = useImpulseNotificationSettings()
const {
  settings: bigTradeSettings,
  createDraft: createBigTradeDraft,
  commitDraft: commitBigTradeDraft,
} = useBigTradeNotificationSettings()
let bigTradeNotificationDraft = createBigTradeDraft()
const impulseNotificationDraft = shallowRef<ImpulseNotificationSettings>(createDraft())

const { createDraft: createDensityDraft, commitDraft: commitDensityDraft } = useDensityNotificationSettings()
const densityNotificationDraft = shallowRef<DensityNotificationSettings>(createDensityDraft())

const { settings: uptickSettings, createDraft: createUptickDraft, commitDraft: commitUptickDraft } = useUptickNotificationSettings()
const uptickNotificationDraft = shallowRef<UptickNotificationSettings>(createUptickDraft())

const {
  createDraft: createTwapDraft,
  commitDraft: commitTwapDraft,
} = useTwapNotificationSettings()
const twapNotificationDraft = shallowRef<TwapNotificationSettings>(createTwapDraft())

const {
  createDraft: createAlertPrefsDraft,
  commitDraft: commitAlertPrefsDraft,
  setTgChart,
} = useAlertPreferences()
const alertPreferencesDraft = shallowRef<AlertPreferences>(createAlertPrefsDraft())

const densityPrefs = useDensityPreferences()
const densityTgEnabledDraft = ref<boolean>(densityPrefs.activeTgEnabled.value)
watch([densityPrefs.activeTiers, densityPrefs.activeTgEnabled], ([tiers, tgEnabled]) => {
  commitDensityDraft(tiers)
  densityNotificationDraft.value = createDensityDraft()
  densityTgEnabledDraft.value = tgEnabled
}, { immediate: true })

const {
  createDraft: createSoundDraft,
  commitDraft: commitSoundDraft,
} = useNotificationSoundSettings()
const soundNotificationDraft = shallowRef<NotificationSoundSettings>(createSoundDraft())

const onSoundEnabledChange = (value: boolean): void => {
  soundNotificationDraft.value.enabled = value
}

const onSoundVolumeChange = (value: number): void => {
  soundNotificationDraft.value.volume = value
}

const onSoundSelectChange = (type: NotificationSoundType, soundId: string): void => {
  soundNotificationDraft.value.sounds[type] = soundId
}

const toggleUptickVenue = (venue: string, on: boolean): void => {
  const current = alertPreferencesDraft.value.uptick_venues.filter((v) => v !== venue)
  alertPreferencesDraft.value.uptick_venues = on ? [...current, venue] : current
}

const syncTwapIntoAlertPrefs = (): void => {
  alertPreferencesDraft.value.twap_enabled = twapNotificationDraft.value.enabled
  alertPreferencesDraft.value.twap_min_ntl_usd = twapNotificationDraft.value.min_total_ntl_usd
}

const onSaveNotificationSettings = (): void => {
  syncTwapIntoAlertPrefs()
  commitDraft(impulseNotificationDraft.value)
  commitBigTradeDraft(bigTradeNotificationDraft)
  commitDensityDraft(densityNotificationDraft.value)
  commitUptickDraft(uptickNotificationDraft.value)
  commitTwapDraft(twapNotificationDraft.value)
  commitAlertPrefsDraft(alertPreferencesDraft.value)
  commitSoundDraft(soundNotificationDraft.value)
  commitDensityTelegram()
}

const commitDensityTelegram = (): void => {
  commitDensityDraft(densityNotificationDraft.value)
  densityPrefs.updateNotifications(densityNotificationDraft.value, densityTgEnabledDraft.value)
}

const VIEW_MODE_STORAGE_KEY = 'app-view-mode'
const readViewMode = (): 'grid' | 'densities' | 'scalping' | 'workspaces' => {
  try {
    const stored = localStorage.getItem(VIEW_MODE_STORAGE_KEY)
    if (stored === 'densities') return 'densities'
    if (stored === 'scalping') return 'scalping'
    if (stored === 'workspaces') return 'workspaces'
    return 'grid'
  } catch {
    return 'grid'
  }
}
const viewMode = ref<'grid' | 'densities' | 'scalping' | 'workspaces'>(readViewMode())

const { active: activeWorkspace } = useWorkspaces()
const overlayVisible = computed(() => {
  if (viewMode.value === 'scalping') return false
  return viewMode.value !== 'workspaces' || activeWorkspace.value?.settings.showNotifications === true
})

watch(overlayVisible, (visible) => setNotificationSoundMuted(!visible), { immediate: true })

const {
  exchange,
  timeframe,
  fullscreenTimeframe,
  isExchangeMenuOpen,
  expandedSymbol,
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
  activeToolbarExchange,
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
  sortRefreshMode,
  sortRefreshOptions,
  isSortRefreshMenuOpen,
  getSortRefreshLabel,
  timeframeOptions,
  getTimeframeLabel,
  getExchangeLabel,
  getExchangeLogo,
  getChangeClass,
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
} = useAppPageController({
  isSearchLocked: () => viewMode.value !== 'grid',
  isGridViewActive: () => viewMode.value === 'grid',
  isMobile,
})

const drawingClearNonce = ref(0)
provide('drawingClearNonce', drawingClearNonce)

const isGridCovered = ref(false)
let gridCoverTimer: ReturnType<typeof setTimeout> | null = null

watch(expandedSymbol, (next) => {
  if (gridCoverTimer !== null) {
    clearTimeout(gridCoverTimer)
    gridCoverTimer = null
  }
  if (next === null) {
    isGridCovered.value = false
    return
  }
  gridCoverTimer = setTimeout(() => {
    gridCoverTimer = null
    isGridCovered.value = true
  }, EXPANDED_CHART_ANIMATION_MS)
})

onBeforeUnmount(() => {
  if (gridCoverTimer !== null) {
    clearTimeout(gridCoverTimer)
    gridCoverTimer = null
  }
})

const expandedChartBaseAsset = computed<string | null>(() => {
  const sym = expandedSymbol.value
  if (!sym) return null
  return getBaseAsset(expandedExchange.value, sym)
})

const densityFullscreenChart = ref<{ exchange: Exchange; symbol: string; baseAsset: string } | null>(null)

const CHART_EXCHANGES_PRIORITY: Exchange[] = ['binance_futures', 'bybit_futures']

interface DensityOpenPayload {
  baseAsset: string
  sourceExchange: string
  sourceMarketType: string
  sourceSymbol: string
}

const resolveChartTarget = (payload: DensityOpenPayload): { exchange: Exchange; symbol: string } | null => {
  const sourceExchange = toExchangeKey(payload.sourceExchange, payload.sourceMarketType)
  if (sourceExchange) {
    return { exchange: sourceExchange, symbol: payload.sourceSymbol }
  }
  for (const ex of CHART_EXCHANGES_PRIORITY) {
    const symbol = findSymbolByBaseAsset(ex, payload.baseAsset)
    if (symbol) return { exchange: ex, symbol }
  }
  return null
}

const openDensityFullscreenChart = (payload: DensityOpenPayload): void => {
  const target = resolveChartTarget(payload)
  if (!target) return
  densityFullscreenChart.value = { exchange: target.exchange, symbol: target.symbol, baseAsset: payload.baseAsset }
  setDensityFullscreenOpen(true)
}

const notifyCoinUnavailable = (): void => {
  const { showInfoModal } = useInfoModal()
  showInfoModal({
    title: 'Монета недоступна',
    message: 'Эта монета не торгуется на поддерживаемой бирже терминала.',
  })
}

const onDensityOpenTigerTrade = (payload: DensityOpenPayload): void => {
  if (!payload.sourceSymbol) {
    notifyCoinUnavailable()
    return
  }
  void openInTigerTradeOrNotify(payload.sourceExchange, payload.sourceMarketType, payload.sourceSymbol, tigerTradeLinkGroup.value)
}

const onDensityOpenVataga = (payload: DensityOpenPayload): void => {
  if (!payload.sourceSymbol) {
    notifyCoinUnavailable()
    return
  }
  void openInVatagaOrNotify(payload.sourceExchange, payload.sourceMarketType, payload.sourceSymbol)
}

const closeDensityFullscreenChart = (): void => {
  densityFullscreenChart.value = null
  setDensityFullscreenOpen(false)
}

const densityFullscreenItem = computed<AppGridItem | null>(() => {
  const target = densityFullscreenChart.value
  if (!target) return null
  const key = toMarketKey(target.exchange, target.symbol)
  const m = target.exchange === exchange.value
    ? metricsByKey.value[key]
    : densityMetricsByKey.value[key] ?? metricsByKey.value[key]
  return {
    exchange: target.exchange,
    symbol: target.symbol,
    baseAsset: getBaseAsset(target.exchange, target.symbol),
    volumeUsd: m?.volume_usd ?? 0,
    change24hPercent: m?.change_24h_percent ?? 0,
    natr: m?.natr ?? null,
    natr1m30: m?.natr_1m_30 ?? null,
    natr5m14: m?.natr_5m_14 ?? null,
    range5m: m?.range_5m ?? null,
    correlation: m?.correlation ?? null,
    tradeCount24h: m?.trade_count_24h ?? null,
    tickSize: getTickSize(target.exchange, target.symbol),
    updatedAtLabel: m ? formatTime(m.updated_at) : '—',
  }
})

const densityMetricsExchange = computed<Exchange>(() => densityFullscreenChart.value?.exchange ?? exchange.value)

const isDensityMetricsEnabled = computed(() =>
  densityFullscreenChart.value !== null && densityFullscreenChart.value.exchange !== exchange.value)

const densityMetricsBaseAssets = computed<string[]>(() => {
  const target = densityFullscreenChart.value
  return target === null ? [] : [target.baseAsset]
})

const { metricsByKey: densityMetricsByKey } = useRealtimeMetrics(densityMetricsExchange, {
  autoConnect: false,
  enabled: isDensityMetricsEnabled,
  baseAssets: densityMetricsBaseAssets,
})

const densityFullscreenExchangeOptions = computed<Exchange[]>(() => {
  const target = densityFullscreenChart.value
  if (!target) return []
  return exchangeOptions.filter((option) =>
    option === target.exchange || findSymbolByBaseAsset(option, target.baseAsset) !== null)
})

const densityFullscreenTimeframeOptions = computed<Timeframe[]>(() => {
  const target = densityFullscreenChart.value
  if (!target) return timeframeOptions
  const options = supportsSeconds(target.exchange)
    ? fullscreenTimeframeOptionsWithSeconds
    : timeframeOptions
  return supportsTwoHours(target.exchange) ? options : options.filter((tf) => tf !== '2h')
})

const onDensityFullscreenExchangeChange = (next: Exchange): void => {
  const target = densityFullscreenChart.value
  if (!target || target.exchange === next) return
  const symbol = findSymbolByBaseAsset(next, target.baseAsset)
  if (symbol === null) return
  if (!supportsSeconds(next) && SECOND_TIMEFRAMES.has(fullscreenTimeframe.value)) onExpandedTimeframeChange('1m')
  if (!supportsTwoHours(next) && fullscreenTimeframe.value === '2h') onExpandedTimeframeChange('1h')
  densityFullscreenChart.value = { ...target, exchange: next, symbol }
}

const densityFullscreenWatchGroup = computed<WatchlistGroup | null>(() => {
  const target = densityFullscreenChart.value
  if (!target) return null
  return watchGroup(toMarketKey(target.exchange, target.symbol))
})

const onDensityFullscreenSetWatchGroup = (group: WatchlistGroup | null): void => {
  const target = densityFullscreenChart.value
  if (!target) return
  setWatchGroup(toMarketKey(target.exchange, target.symbol), group)
}

const { content: infoModalContent } = useInfoModal()
const { isTelegramConfigured } = useTelegramStatus()

const isAnyBlockingModalOpen = computed<boolean>(() =>
  isSearchModalOpen.value
  || isSettingsModalOpen.value
  || isCustomAlertsModalOpen.value
  || densityFullscreenChart.value !== null
  || infoModalContent.value !== null,
)

const isEditableTarget = (target: EventTarget | null): boolean => {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  return target.isContentEditable
}

const onFullscreenKeydown = (e: KeyboardEvent): void => {
  if (e.key === 'Escape' && densityFullscreenChart.value) {
    closeDensityFullscreenChart()
    return
  }

  if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
  if (viewMode.value !== 'grid') return
  if (!expandedSymbol.value) return
  if (isAnyBlockingModalOpen.value) return
  if (isEditableTarget(e.target)) return

  const items = displayGridItems.value
  const idx = items.findIndex((item) => item.symbol === expandedSymbol.value && item.exchange === expandedExchange.value)
  if (idx === -1) return

  const direction: 'prev' | 'next' = e.key === 'ArrowLeft' ? 'prev' : 'next'
  const nextIdx = direction === 'prev' ? idx - 1 : idx + 1

  e.preventDefault()
  const nextItem = items[nextIdx]
  if (!nextItem) {
    navigateExpandedToAdjacentPage(direction)
    return
  }
  openExpandedChart(nextItem)
}

onMounted(() => {
  window.addEventListener('keydown', onFullscreenKeydown)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onFullscreenKeydown)
})

provide('chartShowFunding', chartShowFunding)
provide('chartShowVolume', chartShowVolume)
provide('chartShowTradingSessions', chartShowTradingSessions)

provide('hideChartIndicator', hideChartIndicator)

const workspaceShowDrawingsGlobal = ref(true)

provide(GlobalChartSettingsKey, {
  showVolume24h: chartShowVolume24h,
  showChange24h: chartShowChange24h,
  showNatr: chartShowNatr,
  showNatr1m30: chartShowNatr1m30,
  showNatr5m14: chartShowNatr5m14,
  showRange5m: chartShowRange5m,
  showCorrelation: chartShowCorrelation,
  showTradesCount: chartShowTradesCount,
  showMarketLevels: chartShowMarketLevels,
  showTrendLines: chartShowTrendLines,
  showFunding: chartShowFunding,
  showDensities: showDensities,
  showImpulses: showImpulses,
  showTwap: showTwaps,
  showDrawings: workspaceShowDrawingsGlobal,
  showCandleVolume: chartShowVolume,
  showVatagaButton: showVatagaButton,
  showTigerTradeButton: showTigerTradeButton,
})

provide(TigerTradeLinkGroupKey, tigerTradeLinkGroup)

provide(MarketLevelTimeframesKey, chartMarketLevelTimeframes)

provide(BreakoutLevelTimeframesKey, chartBreakoutLevelTimeframes)

provide(OpenAppSettingsKey, (section) => onSettingsOpen(section))

const onClearAllDrawings = (): void => {
  clearAllDrawings()
  drawingClearNonce.value++
}

const {
  notifications: bigTradeNotifications,
  dismiss: dismissBigTrade,
  clear: clearBigTrades,
} = useRealtimeBigTrades({
  onAutoOpen: (n) => {
    if (bigTradeSettings.open_tigertrade) {
      void openInTigerTradeOrNotify(n.exchange, n.marketType, n.symbol, bigTradeSettings.tigertrade_link_group)
    }
    if (bigTradeSettings.open_vataga) {
      void openInVatagaOrNotify(n.exchange, n.marketType, n.symbol)
    }
  },
})

const {
  notifications: impulseNotifications,
  dismiss: dismissImpulse,
  clear: clearImpulses,
} = useRealtimeImpulses({
  onAutoOpen: (n) => {
    if (impulseSettings.aggtrade_open_tigertrade) {
      void openInTigerTradeOrNotify(n.exchange, n.marketType, n.symbol, impulseSettings.aggtrade_tigertrade_link_group)
    }
    if (impulseSettings.aggtrade_open_vataga) {
      void openInVatagaOrNotify(n.exchange, n.marketType, n.symbol)
    }
  },
})

const {
  notifications: uptickNotifications,
  dismiss: dismissUptick,
  clear: clearUpticks,
} = useRealtimeUpticks({
  onAutoOpen: (n) => {
    if (uptickSettings.openTigerTrade) {
      void openInTigerTradeOrNotify(n.exchange, n.marketType, n.symbol, uptickSettings.tigerTradeLinkGroup)
    }
    if (uptickSettings.openVataga) {
      void openInVatagaOrNotify(n.exchange, n.marketType, n.symbol)
    }
  },
})

const {
  filters: sidebarFilters,
  getFilter: getSidebarFilter,
  setFilter: setSidebarFilter,
  clearFilter: clearSidebarFilter,
} = useSidebarFilters(exchange)

const {
  isCollapsed: isSidebarCollapsed,
  symbols: sidebarSymbols,
  allCount: sidebarAllCount,
  sortKey: sidebarSortKey,
  sortOrder: sidebarSortOrder,
  toggleCollapsed: toggleSidebarCollapsed,
  toggleSort: toggleSidebarSort,
} = useAppSidebar({
  exchange,
  getMarketMetrics,
  setupBySymbol,
  onMetricsFlush: onAnyMetricsFlush,
  getSymbolsForExchange,
  getBaseAsset,
  watchGroup,
  getFilter: getSidebarFilter,
  watchlistKeys: watchlistKeySet,
  isActive: () => viewMode.value === 'grid',
})

const isMobileListOpen = ref(false)
const isSidebarHidden = computed<boolean>(() => (isMobile.value ? !isMobileListOpen.value : isSidebarCollapsed.value))

const onSidebarToggle = (): void => {
  if (isMobile.value) {
    isMobileListOpen.value = !isMobileListOpen.value
    return
  }
  toggleSidebarCollapsed()
}

const stopGridSource = bindGridSource(computed(() => sidebarSymbols.value.map((item) => `${item.exchange}:${item.symbol}`)))
onBeforeUnmount(stopGridSource)

const { theme: appTheme } = useAppTheme()
const stopThemeWatch = watch(appTheme, applyAppThemeToDocument, { immediate: true })
onBeforeUnmount(() => {
  stopThemeWatch()
  clearAppThemeFromDocument()
})

watch([exchange, sidebarSortKey, sidebarSortOrder, sidebarFilters], onGridSourceSettingsChange)

const sidebarFilterCount = computed(() => (watchlistOnly.value ? 0 : Object.keys(sidebarFilters.value).length))

const {
  columns: sidebarColumns,
  visibleColumns: sidebarVisibleColumns,
  moveColumn: moveSidebarColumn,
  setColumnVisible: setSidebarColumnVisibleRaw,
} = useSidebarColumns()

const setSidebarColumnVisible = (key: SidebarColumnKey, visible: boolean): void => {
  setSidebarColumnVisibleRaw(key, visible)
  if (!visible && SIDEBAR_NUMERIC_COLUMN_KEYS.includes(key as SidebarNumericColumnKey)) {
    clearSidebarFilter(key as SidebarNumericColumnKey)
  }
}

const sidebarWidth = computed<number>(() =>
  computeSidebarWidth(sidebarVisibleColumns.value, exchange.value),
)

watch(viewMode, (v) => {
  try {
    localStorage.setItem(VIEW_MODE_STORAGE_KEY, v)
  } catch {}
  void nextTick(() => updateToolbarHeight())
})

const densitySettings = densityPrefs.settings
const legacyDensitySettings = densityPrefs.legacySettings
const densityMode = densityPrefs.mode
provide('densitySettings', densitySettings)
provide(DensityViewKey, densityPrefs.view)
const legacyDensityInfo = useLegacyDensityServerInfo()

const {
  notifications: densityNotifications,
  signals: densitySignalNotifications,
  dismiss: dismissDensity,
  dismissSignal: dismissDensitySignal,
  clear: clearDensities,
  clearSignals: clearDensitySignals,
  resyncSubscription: resyncDensitySubscription,
} = useRealtimeDensityNotifications(densityPrefs.view)

const {
  notifications: twapNotifications,
  dismiss: dismissTwap,
  clear: clearTwapNotifications,
} = useRealtimeTwapNotifications()

const {
  notifications: alertNotifications,
  triggeredAlertIds,
  dismiss: dismissAlert,
  clear: clearAlerts,
  forgetTriggered: forgetTriggeredAlert,
} = useRealtimeAlerts()

const {
  notifications: customAlertNotifications,
  triggered: customAlertTriggered,
  dismiss: dismissCustomAlert,
  clear: clearCustomAlerts,
} = useRealtimeCustomAlerts({
  onAutoOpen: (n) => {
    if (n.openTigerTrade) {
      void openInTigerTradeOrNotify(n.exchange, n.market, n.symbol, n.linkGroup || tigerTradeLinkGroup.value)
    }
    if (n.openVataga) {
      void openInVatagaOrNotify(n.exchange, n.market, n.symbol)
    }
  },
})

provide(CustomAlertTriggeredKey, customAlertTriggered)

const activeAlertsApi = useActiveAlerts()
provide(ACTIVE_ALERTS_KEY, activeAlertsApi)

const activeTrendAlertsApi = useActiveTrendAlerts()
provide(ACTIVE_TREND_ALERTS_KEY, activeTrendAlertsApi)

watch(triggeredAlertIds, (ids) => {
  if (ids.size === 0) return
  for (const id of ids) {
    activeAlertsApi.remove(id)
    forgetTriggeredAlert(id)
  }
})

provide(DensityWorkspaceContextKey, {
  mode: densityMode,
  globalSettings: densitySettings,
  globalLegacySettings: legacyDensitySettings,
  globalView: densityPrefs.view,
  serverBaseSizes: legacyDensityInfo.serverBaseSizes,
  serverDefaultBaseSize: legacyDensityInfo.serverDefaultBaseSize,
  baseAssets: legacyDensityInfo.baseAssets,
  resolveChartTarget,
  openTigerTrade: onDensityOpenTigerTrade,
  openVataga: onDensityOpenVataga,
})

legacyDensityInfo.load()

const handleDensitySettingsUpdate = (next: DensitySettings): void => {
  densityPrefs.stageNotifications(densityNotificationDraft.value, densityTgEnabledDraft.value)
  setTgChart('density', alertPreferencesDraft.value.tg_charts.density)
  densityPrefs.updateSettings(next)
}

const handleLegacyDensitySettingsUpdate = (next: LegacyDensitySettings): void => {
  densityPrefs.stageNotifications(densityNotificationDraft.value, densityTgEnabledDraft.value)
  setTgChart('density', alertPreferencesDraft.value.tg_charts.density)
  densityPrefs.updateLegacySettings(next)
}

const onViewModeChange = (mode: 'grid' | 'densities' | 'scalping' | 'workspaces'): void => {
  if (viewMode.value === mode) return
  if (mode !== viewMode.value && expandedSymbol.value) {
    closeExpandedChart()
  }
  viewMode.value = mode
  if (mode === 'grid') {
    nextTick(() => resyncDensitySubscription())
  }
}

watch(isMobile, (mobile) => {
  if (mobile && (viewMode.value === 'scalping' || viewMode.value === 'workspaces')) onViewModeChange('grid')
}, { immediate: true })

const activeMarketKeys = computed<ReadonlySet<string>>(() => {
  if (expandedSymbol.value) return new Set([toMarketKey(expandedExchange.value, expandedSymbol.value)])
  return new Set()
})

const onSidebarSelect = (symbol: string, symbolExchange: Exchange): void => {
  handleSymbolSelect({ symbol, exchange: symbolExchange })
}

const onNotificationSelect = (symbol: string, notifExchange: string, marketType: string): void => {
  const exchangeKey = toExchangeKey(notifExchange, marketType)
  if (!exchangeKey) return
  handleSymbolSelect({ symbol, exchange: exchangeKey })
}

const onTwapNotificationSelect = (baseAsset: string): void => {
  const target = baseAsset.toUpperCase()
  const group = searchIndex.value.find((g) => g.baseAsset.toUpperCase() === target)
  if (!group) return
  const onCurrent = group.markets.find((m) => m.exchange === exchange.value)
  const market = onCurrent ?? group.markets[0]
  if (!market) return
  handleSymbolSelect({ symbol: market.symbol, exchange: market.exchange })
}
</script>

<template>
  <div
    class="app-page"
    :class="{ 'app-page_mobile': isMobile }"
    :style="{
      '--app-toolbar-height': `${toolbarHeight}px`,
      '--app-sidebar-width': viewMode !== 'grid' || isSidebarCollapsed ? '0px' : `${sidebarWidth}px`,
    }"
  >
    <div
      class="app-page__chrome"
      :ref="setToolbarRef"
    >
      <AppHeader
        :view-mode="viewMode"
        @view-mode-change="onViewModeChange"
        @settings-open="impulseNotificationDraft = createDraft(); bigTradeNotificationDraft = createBigTradeDraft(); densityNotificationDraft = createDensityDraft(); uptickNotificationDraft = createUptickDraft(); soundNotificationDraft = createSoundDraft(); twapNotificationDraft = createTwapDraft(); alertPreferencesDraft = createAlertPrefsDraft(); onSettingsOpen(viewMode === 'densities' ? 'densities' : 'chart')"
      >
        <template #actions>
          <AppScalpingLayoutMenu v-if="viewMode === 'scalping'" />
        </template>
      </AppHeader>
      <AppGridToolbar
        v-if="viewMode === 'grid'"
        :active-toolbar-exchange="activeToolbarExchange"
        :exchange-options="exchangeOptions"
        :is-exchange-menu-open="isExchangeMenuOpen"
        :sort-refresh-mode="sortRefreshMode"
        :sort-refresh-options="sortRefreshOptions"
        :is-sort-refresh-menu-open="isSortRefreshMenuOpen"
        :get-sort-refresh-label="getSortRefreshLabel"
        :timeframe-options="activeToolbarTimeframeOptions"
        :active-toolbar-timeframe="activeToolbarTimeframe"
        :is-timeframe-locked="isAnyChartLoading"
        :can-go-prev="canGoPrev"
        :can-go-next="canGoNext"
        :page-label="pageLabel"
        :is-sidebar-collapsed="isSidebarHidden"
        :sidebar-symbol-count="sidebarSymbols.length"
        :sidebar-filter-count="sidebarFilterCount"
        :sidebar-watchlist-only="watchlistOnly"
        :get-timeframe-label="getTimeframeLabel"
        :get-exchange-label="getExchangeLabel"
        :get-exchange-logo="getExchangeLogo"
        @exchange-dropdown-toggle="onExchangeDropdownToggle"
        @exchange-option-select="void onExchangeOptionSelect($event)"
        @sort-refresh-dropdown-toggle="onSortRefreshDropdownToggle"
        @sort-refresh-option-select="onSortRefreshOptionSelect($event)"
        @manual-sort-refresh="onManualSortRefresh"
        @timeframe-change="void onTimeframeChange($event)"
        @prev-page="void onPrevPage()"
        @next-page="void onNextPage()"
        @sidebar-toggle="onSidebarToggle"
        @search-open="isSearchModalOpen = true"
        @custom-alerts-open="isCustomAlertsModalOpen = true"
      />
    </div>

    <div class="app-page__body">
      <AppDensities
        v-if="viewMode === 'densities'"
        :mode="densityMode"
        :settings="densitySettings"
        :legacy-settings="legacyDensitySettings"
        @update:settings="handleDensitySettingsUpdate"
        @update:legacy-settings="handleLegacyDensitySettingsUpdate"
        @open-chart="openDensityFullscreenChart"
        @open-tigertrade="onDensityOpenTigerTrade"
        @open-vataga="onDensityOpenVataga"
      />
      <AppScalping
        v-else-if="viewMode === 'scalping'"
        :expanded-symbol="expandedSymbol"
        @open-chart="handleSymbolSelect($event); onExpandedTimeframeChange($event.timeframe)"
        @open-custom-alerts="isCustomAlertsModalOpen = true"
      />
      <AppWorkspaces v-else-if="viewMode === 'workspaces'" />
      <template v-else>
        <AppSidebar
          :symbols="sidebarSymbols"
          :is-covered="isGridCovered"
          :is-collapsed="isSidebarHidden"
          :exchange="exchange"
          :active-market-keys="activeMarketKeys"
          :sort-key="sidebarSortKey"
          :sort-order="sidebarSortOrder"
          :columns="sidebarColumns"
          :visible-columns="sidebarVisibleColumns"
          :filters="sidebarFilters"
          :get-exchange-logo="getExchangeLogo"
          :get-exchange-label="getExchangeLabel"
          :get-change-class="getChangeClass"
          :watch-group="watchGroup"
          :is-watchlist-only="watchlistOnly"
          :watchlist-group="watchlistGroupOnly"
          :watchlist-total-count="watchlistTotalCount"
          :all-count="sidebarAllCount"
          @select="onSidebarSelect"
          @watchlist-filter-select="onWatchlistFilterSelect"
          @toggle-collapse="onSidebarToggle"
          @set-watch-group="onSidebarSetWatchGroup"
          @toggle-sort="toggleSidebarSort"
          @move-column="moveSidebarColumn"
          @set-column-visible="setSidebarColumnVisible"
          @set-column-filter="setSidebarFilter"
          @clear-column-filter="clearSidebarFilter"
        />

        <AppGrid
          :is-symbols-loading="isSymbolsLoading"
        :is-empty="isEmpty"
        :grid-columns="gridColumns"
        :grid-rows="gridRows"
        :display-grid-items="displayGridItems"
        :is-covered="isGridCovered"
        :timeframe="timeframe"
        :get-timeframe-label="getTimeframeLabel"
        :chart-show-breakout-levels="chartShowBreakoutLevels"
        :chart-show-market-levels="chartShowMarketLevels"
        :chart-show-trend-lines="chartShowTrendLines"
        :show-impulses="showImpulses"
        :show-densities="showDensities"
        :show-twaps="showTwaps"
        :show-tape="showTape"
        :min-impulse-volume-usd="minImpulseVolumeUsd"
        :show-vataga-button="showVatagaButton"
        :show-tiger-trade-button="showTigerTradeButton"
        :tiger-trade-link-group="tigerTradeLinkGroup"
        :get-exchange-label="getExchangeLabel"
        :get-exchange-logo="getExchangeLogo"
        :get-change-class="getChangeClass"
        :get-item-watch-group="getItemWatchGroup"
        @toggle-expand="openExpandedChart"
        @set-watch-group="onSetItemWatchGroup"
        @toggle-impulses="toggleShowImpulses"
        @toggle-twaps="toggleShowTwaps"
        @toggle-tape="toggleShowTape"
        @update:min-impulse-volume-usd="setMinImpulseVolumeUsd($event)"
      />
      </template>
    </div>

    <AppMobilePagerBar
      v-if="isMobile && viewMode === 'grid' && !isMobileListOpen"
      :label="pageLabel"
      :can-go-prev="canGoPrev"
      :can-go-next="canGoNext"
      @prev="void onPrevPage()"
      @next="void onNextPage()"
    />

    <Transition name="expanded-chart">
      <AppExpandedChartModal
        v-if="expandedItem"
        :item="expandedItem"
        :exchange="expandedExchange"
        :exchange-options="expandedExchangeOptions"
        :timeframe="fullscreenTimeframe"
        :timeframe-options="fullscreenTimeframeOptions"
        :watch-group="getItemWatchGroup(expandedItem)"
        :chart-show-breakout-levels="chartShowBreakoutLevels"
        :chart-show-market-levels="chartShowMarketLevels"
        :chart-show-trend-lines="chartShowTrendLines"
        :show-impulses="showImpulses"
        :show-densities="showDensities"
        :show-twaps="showTwaps"
        :show-tape="showTape"
        :min-impulse-volume-usd="minImpulseVolumeUsd"
        :show-vataga-button="showVatagaButton"
        :show-tiger-trade-button="showTigerTradeButton"
        :tiger-trade-link-group="tigerTradeLinkGroup"
        :densities-base-asset="expandedChartBaseAsset"
        :get-exchange-label="getExchangeLabel"
        :get-exchange-logo="getExchangeLogo"
        :get-change-class="getChangeClass"
        :get-timeframe-label="getTimeframeLabel"
        @close="closeExpandedChart"
        @open-indicators="onSettingsOpen('indicators')"
        @open-chart-settings="onSettingsOpen('chart')"
        @exchange-change="onExpandedExchangeChange"
        @timeframe-change="onExpandedTimeframeChange"
        @set-watch-group="onSetItemWatchGroup(expandedItem, $event)"
        @toggle-impulses="toggleShowImpulses"
        @toggle-twaps="toggleShowTwaps"
        @toggle-tape="toggleShowTape"
        @update:min-impulse-volume-usd="setMinImpulseVolumeUsd($event)"
      />
    </Transition>

    <Transition name="expanded-chart">
      <AppExpandedChartModal
        v-if="densityFullscreenChart && densityFullscreenItem"
        :item="densityFullscreenItem"
        :exchange="densityFullscreenChart.exchange"
        :exchange-options="densityFullscreenExchangeOptions"
        :timeframe="fullscreenTimeframe"
        :timeframe-options="densityFullscreenTimeframeOptions"
        :watch-group="densityFullscreenWatchGroup"
        :chart-show-breakout-levels="chartShowBreakoutLevels"
        :chart-show-market-levels="chartShowMarketLevels"
        :chart-show-trend-lines="chartShowTrendLines"
        :show-impulses="showImpulses"
        :show-densities="true"
        :show-twaps="showTwaps"
        :show-tape="showTape"
        :min-impulse-volume-usd="minImpulseVolumeUsd"
        :show-vataga-button="showVatagaButton"
        :show-tiger-trade-button="showTigerTradeButton"
        :tiger-trade-link-group="tigerTradeLinkGroup"
        :densities-base-asset="densityFullscreenChart.baseAsset"
        :get-exchange-label="getExchangeLabel"
        :get-exchange-logo="getExchangeLogo"
        :get-change-class="getChangeClass"
        :get-timeframe-label="getTimeframeLabel"
        @close="closeDensityFullscreenChart"
        @open-indicators="onSettingsOpen('indicators')"
        @open-chart-settings="onSettingsOpen('chart')"
        @exchange-change="onDensityFullscreenExchangeChange"
        @timeframe-change="onExpandedTimeframeChange"
        @set-watch-group="onDensityFullscreenSetWatchGroup"
        @toggle-impulses="toggleShowImpulses"
        @toggle-twaps="toggleShowTwaps"
        @toggle-tape="toggleShowTape"
        @update:min-impulse-volume-usd="setMinImpulseVolumeUsd($event)"
      />
    </Transition>

    <SymbolSearchModal
      v-model="isSearchModalOpen"
      :exchange="exchange"
      :search-index="searchIndex"
      :watchlist="watchlist"
      @select="void handleSymbolSelect($event)"
    />

    <AppNotificationOverlay
      v-if="overlayVisible"
      :impulse-notifications="impulseNotifications"
      :big-trade-notifications="bigTradeNotifications"
      :density-notifications="densityNotifications"
      :density-signal-notifications="densitySignalNotifications"
      :twap-notifications="twapNotifications"
      :alert-notifications="alertNotifications"
      :custom-alert-notifications="customAlertNotifications"
      :uptick-notifications="uptickNotifications"
      @dismiss-uptick="dismissUptick"
      @dismiss-impulse="dismissImpulse"
      @dismiss-big-trade="dismissBigTrade"
      @dismiss-density="dismissDensity"
      @dismiss-density-signal="dismissDensitySignal"
      @dismiss-twap="dismissTwap"
      @dismiss-alert="dismissAlert"
      @dismiss-custom-alert="dismissCustomAlert"
      @dismiss-all="clearImpulses(); clearBigTrades(); clearDensities(); clearDensitySignals(); clearTwapNotifications(); clearAlerts(); clearCustomAlerts(); clearUpticks()"
      @select-symbol="onNotificationSelect"
      @select-base-asset="onTwapNotificationSelect"
    />

    <InfoModal />

    <AppCustomAlertsModal
      :is-open="isCustomAlertsModalOpen"
      :search-index="searchIndex"
      :telegram-linked="isTelegramConfigured === true"
      @close="isCustomAlertsModalOpen = false"
    />

    <AppSettingsModal
      :is-open="isSettingsModalOpen"
      :active-settings-section="activeSettingsSection"
      :active-toolbar-exchange="activeToolbarExchange"
      :exchange-options="exchangeOptions"
      :get-exchange-label="getExchangeLabel"
      :get-exchange-logo="getExchangeLogo"
      :grid-size-draft="gridSizeDraft"
      :are-impulse-settings-disabled="areImpulseSettingsDisabled"
      :show-impulses="showImpulsesDraft"
      :show-densities="showDensitiesDraft"
      :show-twaps="showTwapsDraft"
      :min-impulse-volume-input-usd="minImpulseVolumeInputUsd"
      :chart-market-level-timeframes="chartMarketLevelTimeframesDraft"
      :chart-breakout-level-timeframes="chartBreakoutLevelTimeframesDraft"
      :chart-show-trend-lines="chartShowTrendLinesDraft"
      :chart-show-change24h="chartShowChange24hDraft"
      :chart-show-natr="chartShowNatrDraft"
      :chart-show-natr1m30="chartShowNatr1m30Draft"
      :chart-show-natr5m14="chartShowNatr5m14Draft"
      :chart-show-range5m="chartShowRange5mDraft"
      :chart-show-correlation="chartShowCorrelationDraft"
      :chart-show-trades-count="chartShowTradesCountDraft"
      :chart-show-volume24h="chartShowVolume24hDraft"
      :is-telegram-configured="isTelegramConfigured"
      :impulse-notification-settings="impulseNotificationDraft"
      :big-trade-notification-settings="bigTradeNotificationDraft"
      :density-notification-settings="densityNotificationDraft"
      :uptick-notification-settings="uptickNotificationDraft"
      :density-tg-enabled="densityTgEnabledDraft"
      :twap-notification-settings="twapNotificationDraft"
      :alert-preferences="alertPreferencesDraft"
      :sound-notification-settings="soundNotificationDraft"
      :is-settings-saving="isSettingsSaving"
      :density-settings="densitySettings"
      :legacy-density-settings="legacyDensitySettings"
      :density-mode="densityMode"
      :density-base-assets="legacyDensityInfo.baseAssets.value"
      :density-server-base-sizes="legacyDensityInfo.serverBaseSizes.value"
      :density-server-default-base-size="legacyDensityInfo.serverDefaultBaseSize.value"
      :show-vataga-button="showVatagaButtonDraft"
      :show-tiger-trade-button="showTigerTradeButtonDraft"
      :tiger-trade-link-group="tigerTradeLinkGroupDraft"
      :chart-show-funding="chartShowFundingDraft"
      :chart-show-volume="chartShowVolumeDraft"
      :chart-show-trading-sessions="chartShowTradingSessionsDraft"
      :search-index="searchIndex"
      :blacklist-draft="blacklistDraft"
      @update:density-settings="handleDensitySettingsUpdate"
      @update:legacy-density-settings="handleLegacyDensitySettingsUpdate"
      @update:density-mode="(m: DensityMode) => void densityPrefs.switchMode(m)"
      @update:blacklist-draft="blacklistDraft = $event"
      @update:grid-size-draft="gridSizeDraft = $event"
      @close="onSettingsClose"
      @set-section="activeSettingsSection = $event"
      @show-impulses-change="onShowImpulsesChange"
      @show-twaps-change="onShowTwapsChange"
      @show-densities-change="onShowDensitiesChange"
      @min-impulse-volume-input="onMinImpulseVolumeInput"
      @min-impulse-volume-commit="onMinImpulseVolumeCommit"
      @chart-market-level-timeframes-change="onChartMarketLevelTimeframesChange"
      @chart-breakout-level-timeframes-change="onChartBreakoutLevelTimeframesChange"
      @chart-metric-change="onChartMetricChange"
      @chart-show-trend-lines-change="onChartShowTrendLinesChange"
      @show-vataga-button-change="onShowVatagaButtonChange"
      @show-tiger-trade-button-change="onShowTigerTradeButtonChange"
      @tiger-trade-link-group-change="onTigerTradeLinkGroupChange"
      @chart-show-funding-change="onChartShowFundingChange"
      @chart-show-volume-change="onChartShowVolumeChange"
      @chart-show-trading-sessions-change="onChartShowTradingSessionsChange"
      @save-settings="void saveUserSettings()"
      @impulse-notification-toggle="(g: 'aggtrade' | 'kline_1m' | 'kline_5m', e, v) => { alertPreferencesDraft[g][e] = v }"
      @big-trade-change="(patch) => { Object.assign(bigTradeNotificationDraft, patch) }"
      @big-trade-exchange-toggle="(e, v) => { bigTradeNotificationDraft.exchanges[e] = v }"
      @aggtade-min-volume-input="(v) => { alertPreferencesDraft.aggtrade_min_volume_usd = v }"
      @aggtrade-threshold-input="(field, v) => { alertPreferencesDraft[field] = v }"
      @aggtade-min-percent-input="(v) => { alertPreferencesDraft.aggtrade_min_percent = v }"
      @aggtade-subscribed-assets-change="(v: string[]) => { alertPreferencesDraft.aggtrade_assets = v }"
      @aggtade-ignored-assets-change="(v: string[]) => { alertPreferencesDraft.aggtrade_ignored_assets = v }"
      @kline-ignored-assets-change="(v: string[]) => { alertPreferencesDraft.kline_ignored_assets = v }"
      @impulse-notification-open-tiger-trade-change="(v: boolean) => { impulseNotificationDraft.aggtrade_open_tigertrade = v }"
      @impulse-notification-open-vataga-change="(v: boolean) => { impulseNotificationDraft.aggtrade_open_vataga = v }"
      @impulse-notification-link-group-change="(v: string) => { impulseNotificationDraft.aggtrade_tigertrade_link_group = v }"
      @impulse-notification-open-cooldown-input="(v: number) => { impulseNotificationDraft.aggtrade_open_cooldown_sec = v }"
      @density-notification-toggle="(t, v) => { densityNotificationDraft[t] = v }"
      @density-tg-enabled-change="(v: boolean) => { densityTgEnabledDraft = v }"
      @twap-notification-enabled-change="(v) => { twapNotificationDraft.enabled = v }"
      @twap-notification-min-notional-input="(v) => { twapNotificationDraft.min_total_ntl_usd = v }"
      @uptick-notification-enabled-change="toggleUptickVenue"
      @uptick-notification-ignored-assets-change="(v: string[]) => { alertPreferencesDraft.uptick_ignored_assets = v }"
      @uptick-notification-open-tiger-trade-change="(v: boolean) => { uptickNotificationDraft.openTigerTrade = v }"
      @uptick-notification-open-vataga-change="(v: boolean) => { uptickNotificationDraft.openVataga = v }"
      @uptick-notification-link-group-change="(v: string) => { uptickNotificationDraft.tigerTradeLinkGroup = v }"
      @uptick-notification-open-cooldown-input="(v: number) => { uptickNotificationDraft.openCooldownSec = v }"
      @alert-tg-enabled-change="(v) => { alertPreferencesDraft.tg_enabled = v }"
      @alert-tg-chart-change="(s: TgChartSection, v: TgChartPreference) => { alertPreferencesDraft.tg_charts[s] = v }"
      @alert-trend-tg-enabled-change="(v) => { alertPreferencesDraft.trend_tg_enabled = v }"
      @alert-twap-tg-enabled-change="(v) => { alertPreferencesDraft.twap_tg_enabled = v }"
      @alert-uptick-tg-enabled-change="(v) => { alertPreferencesDraft.uptick_tg_enabled = v }"
      @alert-impulse-tg-enabled-change="(g: 'aggtrade' | 'kline_1m' | 'kline_5m', v) => { alertPreferencesDraft[g].tg_enabled = v }"
      @sound-enabled-change="onSoundEnabledChange"
      @sound-volume-change="onSoundVolumeChange"
      @sound-select="onSoundSelectChange"
      @save-notification-settings="onSaveNotificationSettings"
      @clear-all-drawings="onClearAllDrawings"
    />
  </div>
</template>

<style lang="scss">
.app-page.app-page {
  --grid-separator-color: color-mix(in srgb, var(--app-border), var(--app-contrast) 14%);
  font-family: var(--app-font-terminal);
  font-weight: 500;
  position: relative;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  gap: 0;
  height: 100vh;
  overflow: hidden;
  background: var(--app-bg);
  color: var(--app-text);

  &::before {
    content: '';
    position: fixed;
    inset: 0;
    z-index: -1;
    pointer-events: none;
  }

  & .app-page__chrome {
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
  }

  &:has(.app-page__header_collapsed) {
    --app-expanded-header-offset: 12px;
  }

  & .app-page__body {
    position: relative;
    display: flex;
    flex: 1 1 0;
    min-height: 0;
  }

  & .app-page__state {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--app-muted);
  }

}

.app-page.app-page_mobile {
  height: 100dvh;
}
</style>
