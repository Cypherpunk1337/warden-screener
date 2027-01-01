import { computed, shallowRef, watch, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { toMarketKey } from '@/shared/lib/exchange'
import { hasSameFields, reuseUnchangedItems } from '@/shared/lib/reuseUnchangedItems'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import { useWatchlist, watchGroupRank, type WatchlistGroup } from '@/shared/composables/useWatchlist'
import { useSymbolBlacklist } from '@/shared/composables/useSymbolBlacklist'
import { useRealtimeMetrics } from '@/shared/composables/useRealtimeMetrics'
import {
  SIDEBAR_COLUMN_KEYS,
  isSidebarColumnAllowedForExchange,
  useSidebarColumns,
  type SidebarColumn,
  type SidebarColumnKey,
} from '@/pages/app/model/useSidebarColumns'
import type { WidgetInstance } from '@/pages/app/model/useWorkspaces'

export type SymbolListSortKey = SidebarColumnKey | 'watchlist'
export type SymbolListSortOrder = 'asc' | 'desc'

export type SymbolListFilterOp = '>=' | '<='
export interface SymbolListFilter {
  op: SymbolListFilterOp
  value: number
}

export interface SymbolListRow {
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
}

const FILTER_KEYS: SidebarColumnKey[] = ['volume', 'change', 'natr', 'natr1m30', 'natr5m14', 'range5m', 'correlation', 'tradesCount']

const FILTER_ACCESSORS: Record<string, (row: SymbolListRow) => number | null> = {
  volume: (r) => r.volumeUsd,
  change: (r) => r.change24hPercent,
  natr: (r) => r.natr,
  natr1m30: (r) => r.natr1m30,
  natr5m14: (r) => r.natr5m14,
  range5m: (r) => r.range5m,
  correlation: (r) => r.correlation,
  tradesCount: (r) => r.tradeCount24h,
}

const SORT_ACCESSORS: Record<string, (row: SymbolListRow) => number | string | null> = {
  symbol: (r) => r.baseAsset,
  volume: (r) => r.volumeUsd,
  change: (r) => r.change24hPercent,
  natr: (r) => r.natr,
  natr1m30: (r) => r.natr1m30,
  natr5m14: (r) => r.natr5m14,
  range5m: (r) => r.range5m,
  correlation: (r) => r.correlation,
  tradesCount: (r) => r.tradeCount24h,
}

const isSortKey = (v: unknown): v is SymbolListSortKey =>
  typeof v === 'string' && (v === 'watchlist' || (SIDEBAR_COLUMN_KEYS as string[]).includes(v))

const readColumnsConfig = (raw: unknown): SidebarColumn[] => {
  const out: SidebarColumn[] = []
  if (Array.isArray(raw)) {
    const seen = new Set<SidebarColumnKey>()
    for (const item of raw) {
      if (!item || typeof item !== 'object') continue
      const key = (item as { key?: unknown }).key
      const visible = (item as { visible?: unknown }).visible
      if (typeof key !== 'string') continue
      if (!(SIDEBAR_COLUMN_KEYS as string[]).includes(key)) continue
      if (seen.has(key as SidebarColumnKey)) continue
      seen.add(key as SidebarColumnKey)
      out.push({ key: key as SidebarColumnKey, visible: typeof visible === 'boolean' ? visible : true })
    }
    for (const k of SIDEBAR_COLUMN_KEYS) {
      if (!seen.has(k)) out.push({ key: k, visible: true })
    }
    return out
  }
  return SIDEBAR_COLUMN_KEYS.map((k) => ({ key: k, visible: true }))
}

const readFiltersConfig = (raw: unknown): Record<string, SymbolListFilter> => {
  const out: Record<string, SymbolListFilter> = {}
  if (!raw || typeof raw !== 'object') return out
  for (const key of FILTER_KEYS) {
    const entry = (raw as Record<string, unknown>)[key]
    if (!entry || typeof entry !== 'object') continue
    const op = (entry as { op?: unknown }).op
    const value = (entry as { value?: unknown }).value
    if ((op === '>=' || op === '<=') && typeof value === 'number' && Number.isFinite(value)) {
      out[key] = { op, value }
    }
  }
  return out
}

export interface UseWorkspaceSymbolListParams {
  widget: Ref<WidgetInstance>
  emitConfigPatch: (patch: Record<string, unknown>) => void
  searchQuery: Ref<string>
}

export const useWorkspaceSymbolList = ({ widget, emitConfigPatch, searchQuery }: UseWorkspaceSymbolListParams) => {
  const { getSymbolsForExchange, getBaseAsset } = useSymbolsData()
  const { watchGroup, setWatchGroup } = useWatchlist()
  const { blacklistSet } = useSymbolBlacklist()

  const exchange = computed<Exchange>(() => {
    const e = widget.value.config?.exchange
    return (typeof e === 'string' && e.length > 0 ? e : 'binance_futures') as Exchange
  })

  const { metricsByKey, onFlush: onMetricsFlush } = useRealtimeMetrics(exchange)

  const sortKey = computed<SymbolListSortKey>(() => {
    const v = widget.value.config?.sortKey
    if (isSortKey(v)) return v
    return 'volume'
  })

  const sortOrder = computed<SymbolListSortOrder>(() => {
    const v = widget.value.config?.sortOrder
    return v === 'asc' ? 'asc' : 'desc'
  })

  const { columns: sidebarColumns } = useSidebarColumns()

  const hasColumnsOverride = computed<boolean>(() => Array.isArray(widget.value.config?.columns))

  const columns = computed<SidebarColumn[]>(() => {
    const base = hasColumnsOverride.value
      ? readColumnsConfig(widget.value.config?.columns)
      : sidebarColumns.value
    return base.filter((c) => c.key !== 'setup')
  })

  const resetColumns = (): void => {
    emitConfigPatch({ columns: null })
  }

  const filters = computed<Record<string, SymbolListFilter>>(() => readFiltersConfig(widget.value.config?.filters))

  const visibleColumns = computed<SidebarColumn[]>(() =>
    columns.value.filter((c) => c.visible && isSidebarColumnAllowedForExchange(c.key, exchange.value)),
  )

  const rawRows = shallowRef<SymbolListRow[]>([])

  const buildRawRows = (): SymbolListRow[] => {
    const metrics = metricsByKey.value
    const ex = exchange.value
    return getSymbolsForExchange(ex).map((symbol) => {
      const key = toMarketKey(ex, symbol)
      const m = metrics[key]
      return {
        symbol,
        baseAsset: getBaseAsset(ex, symbol),
        volumeUsd: m?.volume_usd ?? null,
        change24hPercent: m?.change_24h_percent ?? null,
        natr: m?.natr ?? null,
        natr1m30: m?.natr_1m_30 ?? null,
        natr5m14: m?.natr_5m_14 ?? null,
        range5m: m?.range_5m ?? null,
        correlation: m?.correlation ?? null,
        tradeCount24h: ex === 'binance_futures' ? (m?.trade_count_24h ?? null) : null,
      }
    })
  }

  const refreshRawRows = (): void => {
    rawRows.value = reuseUnchangedItems(rawRows.value, buildRawRows(), hasSameFields)
  }

  watch(exchange, refreshRawRows, { immediate: true })

  let flushThrottle: ReturnType<typeof setTimeout> | null = null
  const offFlush = onMetricsFlush
    ? onMetricsFlush(() => {
      if (flushThrottle) return
      flushThrottle = setTimeout(() => {
        flushThrottle = null
        refreshRawRows()
      }, 250)
    })
    : null

  const passesFilters = (row: SymbolListRow): boolean => {
    const fs = filters.value
    for (const key of FILTER_KEYS) {
      const f = fs[key]
      if (!f) continue
      const value = FILTER_ACCESSORS[key](row)
      if (value === null) continue
      if (f.op === '>=' && value < f.value) return false
      if (f.op === '<=' && value > f.value) return false
    }
    return true
  }

  const rows = computed<SymbolListRow[]>(() => {
    const blSet = blacklistSet.value
    const q = searchQuery.value.trim().toUpperCase()
    const items = rawRows.value.filter((r) =>
      !blSet.has(r.symbol)
      && passesFilters(r)
      && (q === '' || r.baseAsset.toUpperCase().includes(q)),
    )
    const key = sortKey.value
    const dir = sortOrder.value === 'asc' ? 1 : -1
    const ex = exchange.value

    if (key === 'watchlist') {
      items.sort((a, b) => {
        const ra = watchGroupRank(watchGroup(toMarketKey(ex, a.symbol)))
        const rb = watchGroupRank(watchGroup(toMarketKey(ex, b.symbol)))
        if (ra !== rb) return ra - rb
        return a.symbol.localeCompare(b.symbol)
      })
      return items
    }

    const accessor = SORT_ACCESSORS[key]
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

  const setSort = (key: SymbolListSortKey): void => {
    if (sortKey.value === key) {
      emitConfigPatch({ sortOrder: sortOrder.value === 'asc' ? 'desc' : 'asc' })
    } else {
      emitConfigPatch({ sortKey: key, sortOrder: 'desc' })
    }
  }

  const setExchange = (value: Exchange): void => {
    emitConfigPatch({ exchange: value })
  }

  const setColumns = (next: SidebarColumn[]): void => {
    emitConfigPatch({ columns: next })
  }

  const setColumnVisible = (key: SidebarColumnKey, visible: boolean): void => {
    const next = columns.value.map((c) => (c.key === key ? { ...c, visible } : c))
    setColumns(next)
  }

  const moveColumn = (key: SidebarColumnKey, targetIndex: number): void => {
    const list = [...columns.value]
    const from = list.findIndex((c) => c.key === key)
    if (from < 0) return
    const [moved] = list.splice(from, 1)
    const clamped = Math.max(0, Math.min(list.length, targetIndex))
    list.splice(clamped, 0, moved)
    setColumns(list)
  }

  const setFilter = (key: SidebarColumnKey, filter: SymbolListFilter | null): void => {
    const next = { ...filters.value }
    if (filter === null) delete next[key]
    else next[key] = filter
    emitConfigPatch({ filters: next })
  }

  const watchGroupRow = (symbol: string): WatchlistGroup | null =>
    watchGroup(toMarketKey(exchange.value, symbol))

  const setWatchGroupRow = (symbol: string, group: WatchlistGroup | null): void => {
    setWatchGroup(toMarketKey(exchange.value, symbol), group)
  }


  const dispose = (): void => {
    if (flushThrottle) {
      clearTimeout(flushThrottle)
      flushThrottle = null
    }
    if (offFlush) offFlush()
  }

  return {
    exchange,
    setExchange,
    sortKey,
    sortOrder,
    setSort,
    columns,
    visibleColumns,
    hasColumnsOverride,
    resetColumns,
    setColumnVisible,
    moveColumn,
    filters,
    setFilter,
    rows,
    watchGroupRow,
    setWatchGroupRow,
    dispose,
  }
}
