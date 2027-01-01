import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import type { Exchange, LevelSummaryItem } from '@/shared/api'
import type { MetricsStreamItem } from '@/shared/ws'
import { useSymbolBlacklist } from '@/shared/composables'
import { watchGroupRank, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import { fromMarketKey, toMarketKey } from '@/shared/lib/exchange'
import { hasSameFields, reuseUnchangedItems } from '@/shared/lib/reuseUnchangedItems'
import type { SidebarColumnFilter, SidebarNumericColumnKey } from './useSidebarFilters'
import { getListSettings, updateListSettings, type SidebarSortKey } from './sidebarListSettings'

const STORAGE_KEY_COLLAPSED = 'app-sidebar'

const readCollapsed = (): boolean => {
  try {
    return localStorage.getItem(STORAGE_KEY_COLLAPSED) === '1'
  } catch {
    return false
  }
}

const writeCollapsed = (collapsed: boolean): void => {
  try {
    localStorage.setItem(STORAGE_KEY_COLLAPSED, collapsed ? '1' : '0')
  } catch {}
}

export type { SidebarSortKey } from './sidebarListSettings'

export interface SidebarSymbolItem {
  key: string
  exchange: Exchange
  symbol: string
  baseAsset: string
  volumeUsd: number | null
  change24hPercent: number | null
  natr: number | null
  natr1m30: number | null
  natr5m14: number | null
  range5m: number | null
  correlation: number | null
  tradeCount24h: number | null
  setupTouches: number | null
  setupDistancePercent: number | null
}

interface UseAppSidebarOptions {
  exchange: Ref<Exchange>
  getMarketMetrics: (exchangeKey: Exchange, symbol: string) => MetricsStreamItem | undefined
  setupBySymbol: Ref<Record<string, LevelSummaryItem>>
  onMetricsFlush: (handler: () => void) => () => void
  getSymbolsForExchange: (exchangeKey: Exchange) => string[]
  getBaseAsset: (exchangeKey: Exchange, symbol: string) => string
  watchGroup: (marketKey: string) => WatchlistGroup | null
  getFilter: (key: SidebarNumericColumnKey) => SidebarColumnFilter | null
  watchlistKeys: Ref<ReadonlySet<string> | null>
  isActive: () => boolean
}

const FILTER_ACCESSORS: Record<SidebarNumericColumnKey, (i: SidebarSymbolItem) => number | null> = {
  volume: (i) => i.volumeUsd,
  change: (i) => i.change24hPercent,
  natr: (i) => i.natr,
  natr1m30: (i) => i.natr1m30,
  natr5m14: (i) => i.natr5m14,
  range5m: (i) => i.range5m,
  correlation: (i) => i.correlation,
  tradesCount: (i) => i.tradeCount24h,
  setup: (i) => i.setupTouches,
}

const FILTER_KEYS: SidebarNumericColumnKey[] = ['volume', 'change', 'natr', 'natr1m30', 'natr5m14', 'range5m', 'correlation', 'tradesCount', 'setup']

const passesFilter = (
  item: SidebarSymbolItem,
  getFilter: (key: SidebarNumericColumnKey) => SidebarColumnFilter | null,
): boolean => {
  for (const key of FILTER_KEYS) {
    const f = getFilter(key)
    if (!f) continue
    const value = FILTER_ACCESSORS[key](item)
    if (value === null) continue
    if (f.op === '>=' && value < f.value) return false
    if (f.op === '<=' && value > f.value) return false
  }
  return true
}

export const useAppSidebar = (options: UseAppSidebarOptions) => {
  const { blacklistSet } = useSymbolBlacklist()
  const isCollapsed = ref(readCollapsed())
  const sortKey = computed<SidebarSortKey>(() => getListSettings(options.exchange.value).sortKey)
  const sortOrder = computed<'asc' | 'desc'>(() => getListSettings(options.exchange.value).sortOrder)
  const setSort = (key: SidebarSortKey, order: 'asc' | 'desc'): void => {
    updateListSettings(options.exchange.value, { sortKey: key, sortOrder: order })
  }

  const rawSymbols = shallowRef<SidebarSymbolItem[]>([])
  const otherExchangeWatchlistSymbols = shallowRef<SidebarSymbolItem[]>([])

  const buildItem = (ex: Exchange, symbol: string): SidebarSymbolItem => {
    const m = options.getMarketMetrics(ex, symbol)
    const setup = ex === options.exchange.value ? options.setupBySymbol.value[symbol] : undefined
    return {
      key: toMarketKey(ex, symbol),
      exchange: ex,
      symbol,
      baseAsset: options.getBaseAsset(ex, symbol),
      volumeUsd: m?.volume_usd ?? null,
      change24hPercent: m?.change_24h_percent ?? null,
      natr: m?.natr ?? null,
      natr1m30: m?.natr_1m_30 ?? null,
      natr5m14: m?.natr_5m_14 ?? null,
      range5m: m?.range_5m ?? null,
      correlation: m?.correlation ?? null,
      tradeCount24h: ex === 'binance_futures' ? (m?.trade_count_24h ?? null) : null,
      setupTouches: setup?.touch_count ?? null,
      setupDistancePercent: setup?.distance_percent ?? null,
    }
  }

  const buildRawSymbols = (): SidebarSymbolItem[] => {
    const ex = options.exchange.value
    return options.getSymbolsForExchange(ex).map((symbol) => buildItem(ex, symbol))
  }

  const buildOtherExchangeWatchlistSymbols = (): SidebarSymbolItem[] => {
    const keys = options.watchlistKeys.value
    if (keys === null) return []
    const current = options.exchange.value
    const listed = new Map<Exchange, Map<string, string>>()
    const items: SidebarSymbolItem[] = []
    for (const key of keys) {
      const market = fromMarketKey(key)
      if (!market || market.exchange === current) continue
      let symbols = listed.get(market.exchange)
      if (!symbols) {
        symbols = new Map(options.getSymbolsForExchange(market.exchange).map((symbol) => [symbol.toUpperCase(), symbol]))
        listed.set(market.exchange, symbols)
      }
      const symbol = symbols.get(market.symbol.toUpperCase())
      if (symbol) items.push(buildItem(market.exchange, symbol))
    }
    return items
  }

  const refreshRawSymbols = (): void => {
    rawSymbols.value = reuseUnchangedItems(rawSymbols.value, buildRawSymbols(), hasSameFields)
    otherExchangeWatchlistSymbols.value = reuseUnchangedItems(
      otherExchangeWatchlistSymbols.value,
      buildOtherExchangeWatchlistSymbols(),
      hasSameFields,
    )
  }

  watch([options.exchange, options.setupBySymbol, options.watchlistKeys], refreshRawSymbols, { immediate: true })

  watch(() => options.getSymbolsForExchange(options.exchange.value).length, refreshRawSymbols)

  watch(options.isActive, (active, wasActive) => {
    if (active && !wasActive) {
      refreshRawSymbols()
    }
  })

  let sidebarThrottle: ReturnType<typeof setTimeout> | null = null
  const offFlush = options.onMetricsFlush(() => {
    if (!options.isActive()) return
    if (sidebarThrottle) return
    sidebarThrottle = setTimeout(() => {
      sidebarThrottle = null
      refreshRawSymbols()
    }, 250)
  })

  const symbols = computed<SidebarSymbolItem[]>(() => {
    const blSet = blacklistSet.value
    const watchlistSet = options.watchlistKeys.value
    const items = watchlistSet === null
      ? rawSymbols.value.filter((item) => !blSet.has(item.symbol) && passesFilter(item, options.getFilter))
      : [...rawSymbols.value, ...otherExchangeWatchlistSymbols.value]
        .filter((item) => !blSet.has(item.symbol) && watchlistSet.has(item.key))
    const key = sortKey.value
    const dir = sortOrder.value === 'asc' ? 1 : -1

    if (key === 'watchlist') {
      items.sort((a, b) => {
        const ra = watchGroupRank(options.watchGroup(a.key))
        const rb = watchGroupRank(options.watchGroup(b.key))
        if (ra !== rb) return ra - rb
        return a.symbol.localeCompare(b.symbol) || a.exchange.localeCompare(b.exchange)
      })
      return items
    }

    const accessors: Record<string, (i: SidebarSymbolItem) => number | string | null> = {
      symbol: (i) => i.baseAsset,
      volume: (i) => i.volumeUsd,
      change: (i) => i.change24hPercent,
      natr: (i) => i.natr,
      natr1m30: (i) => i.natr1m30,
      natr5m14: (i) => i.natr5m14,
      range5m: (i) => i.range5m,
      correlation: (i) => i.correlation,
      tradesCount: (i) => i.tradeCount24h,
      setup: (i) => i.setupTouches,
    }

    const accessor = accessors[key]
    if (accessor) {
      items.sort((a, b) => {
        const va = accessor(a)
        const vb = accessor(b)
        if (va === null && vb === null) return 0
        if (va === null) return 1
        if (vb === null) return -1
        if (typeof va === 'string' && typeof vb === 'string') return va.localeCompare(vb) * dir
        return ((va as number) - (vb as number)) * dir
      })
    }

    return items
  })

  const allCount = computed<number>(() => {
    const blSet = blacklistSet.value
    return rawSymbols.value.filter((item) => !blSet.has(item.symbol) && passesFilter(item, options.getFilter)).length
  })

  watch(isCollapsed, (v) => writeCollapsed(v))

  const toggleCollapsed = (): void => {
    isCollapsed.value = !isCollapsed.value
  }

  const toggleSort = (key: SidebarSortKey): void => {
    if (key === 'watchlist') {
      if (sortKey.value === 'watchlist') setSort('symbol', 'asc')
      else setSort('watchlist', 'desc')
      return
    }
    if (sortKey.value === key) setSort(key, sortOrder.value === 'asc' ? 'desc' : 'asc')
    else setSort(key, key === 'symbol' ? 'asc' : 'desc')
  }

  onBeforeUnmount(() => {
    offFlush()
    if (sidebarThrottle) clearTimeout(sidebarThrottle)
  })

  return {
    isCollapsed,
    symbols,
    allCount,
    sortKey,
    sortOrder,
    toggleCollapsed,
    toggleSort,
  }
}
