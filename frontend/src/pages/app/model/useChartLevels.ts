import { computed, inject, onBeforeUnmount, onMounted, shallowRef, watch, type ComputedRef, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useRealtimeLevels, useTabVisibility } from '@/shared/composables'
import { EXCHANGE_FILTER_MAP, toExchangeParams } from '@/shared/lib/exchange'
import { LEVEL_TIMEFRAMES, type LevelTimeframe } from '@/shared/lib/levelTimeframes'
import { BreakoutLevelTimeframesKey, MarketLevelTimeframesKey } from './useGlobalChartSettings'
import { fetchLevelsForTimeframes, normalizeChartLevelPoints, toChartLevelPoint, type ChartLevelPoint } from './chartLevels'

const LEVELS_LIMIT = 200
const LEVELS_SYNC_THROTTLE_MS = 250

interface UseChartLevelsOptions {
  exchange: Ref<Exchange> | ComputedRef<Exchange>
  symbol: Ref<string> | ComputedRef<string>
  showMarketLevels: Ref<boolean> | ComputedRef<boolean>
  showBreakoutLevels: Ref<boolean> | ComputedRef<boolean>
}

export const useChartLevels = ({
  exchange,
  symbol,
  showMarketLevels,
  showBreakoutLevels,
}: UseChartLevelsOptions) => {
  const marketLevels = shallowRef<ChartLevelPoint[]>([])
  const injectedTimeframes = inject<Ref<LevelTimeframe[]> | null>(MarketLevelTimeframesKey, null)
  const injectedBreakoutTimeframes = inject<Ref<LevelTimeframe[]> | null>(BreakoutLevelTimeframesKey, null)
  const activeTimeframes = computed<readonly LevelTimeframe[]>(() =>
    injectedTimeframes?.value ?? LEVEL_TIMEFRAMES)
  const breakoutTimeframes = computed<readonly LevelTimeframe[]>(() =>
    injectedBreakoutTimeframes?.value ?? LEVEL_TIMEFRAMES)
  const requestTimeframes = computed<readonly LevelTimeframe[]>(() => {
    if (!showBreakoutLevels.value) {
      return activeTimeframes.value
    }
    const selected = new Set<LevelTimeframe>([...activeTimeframes.value, ...breakoutTimeframes.value])
    return LEVEL_TIMEFRAMES.filter((timeframe) => selected.has(timeframe))
  })
  const {
    levels: realtimeLevelItems,
    replaceFromApi: replaceLevelsFromApi,
    subscribe: subscribeLevels,
    unsubscribe: unsubscribeLevels,
  } = useRealtimeLevels({ autoConnect: false, onResync: () => void reload() })

  const isAllowed = (): boolean =>
    showMarketLevels.value && requestTimeframes.value.length > 0

  const reload = async (): Promise<void> => {
    if (!isAllowed()) {
      marketLevels.value = []
      replaceLevelsFromApi([])
      return
    }
    const requestedSymbol = symbol.value
    try {
      const raw = await fetchLevelsForTimeframes(
        ...toExchangeParams(exchange.value),
        requestedSymbol,
        LEVELS_LIMIT,
        requestTimeframes.value,
      )
      if (symbol.value !== requestedSymbol) return
      replaceLevelsFromApi(raw)
    } catch {
      replaceLevelsFromApi([])
    }
  }

  const ensureSubscription = (): void => {
    if (isAllowed()) {
      subscribeLevels({
        symbol: symbol.value,
        filters: [EXCHANGE_FILTER_MAP[exchange.value]],
        timeframes: [...requestTimeframes.value],
      })
    } else {
      unsubscribeLevels()
    }
  }

  const isVisibleLevel = (item: ChartLevelPoint): boolean => {
    const timeframe = item.timeframe as LevelTimeframe
    if (item.breakout) {
      return showBreakoutLevels.value && breakoutTimeframes.value.includes(timeframe)
    }
    return activeTimeframes.value.includes(timeframe)
  }

  let syncTimer: ReturnType<typeof setTimeout> | null = null

  const syncMarketLevels = (): void => {
    syncTimer = null
    marketLevels.value = normalizeChartLevelPoints(
      realtimeLevelItems.value
        .map(toChartLevelPoint)
        .filter((item): item is ChartLevelPoint => item !== null)
        .filter(isVisibleLevel),
    )
  }

  const scheduleSyncMarketLevels = (): void => {
    if (syncTimer !== null) return
    syncTimer = setTimeout(syncMarketLevels, LEVELS_SYNC_THROTTLE_MS)
  }

  watch([realtimeLevelItems, activeTimeframes, breakoutTimeframes, showBreakoutLevels], () => {
    scheduleSyncMarketLevels()
  })

  watch([exchange, symbol], () => {
    ensureSubscription()
    void reload()
  })

  watch(showMarketLevels, () => {
    ensureSubscription()
    void reload()
  })

  watch(requestTimeframes, () => {
    ensureSubscription()
    void reload()
  })

  const levels = computed<ChartLevelPoint[]>(() => {
    if (!showMarketLevels.value) return []
    return marketLevels.value
  })

  useTabVisibility({
    onResume: () => {
      ensureSubscription()
      void reload()
    },
  })

  onMounted(() => {
    ensureSubscription()
    void reload()
  })

  onBeforeUnmount(() => {
    if (syncTimer !== null) {
      clearTimeout(syncTimer)
      syncTimer = null
    }
    unsubscribeLevels()
  })

  return {
    levels,
    marketLevels,
  }
}
