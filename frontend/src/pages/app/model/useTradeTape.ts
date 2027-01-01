import { computed, ref, type Ref } from 'vue'
import type { AggTradeRecord } from './useBinanceAggTrade1s'
import { sortIncrementally, type IncrementalSortState } from './tradesTape/incrementalSort'

export type TradeTapeSortKey = 'time' | 'price' | 'qty' | 'side'
export type TradeTapeSortDirection = 'asc' | 'desc'
export type TradeTapeSideFilter = 'all' | 'buy' | 'sell'

export interface TradeTapeFilters {
  priceMin: number | null
  priceMax: number | null
  qtyMin: number | null
  qtyMax: number | null
  msPattern: string | null
  side: TradeTapeSideFilter
}

export const matchesMsPattern = (timeMs: number, pattern: string): boolean => {
  if (!pattern) return true
  const ms = (timeMs % 1000).toString().padStart(3, '0')
  const len = Math.min(pattern.length, 3)
  for (let i = 0; i < len; i += 1) {
    const p = pattern[i]
    if (p === 'x' || p === 'X' || p === '*' || p === '?' || p === '_') continue
    if (p !== ms[i]) return false
  }
  return true
}

interface Options {
  rawTrades: Ref<AggTradeRecord[]>
}

export const useTradeTape = (options: Options) => {
  const sortKey = ref<TradeTapeSortKey>('time')
  const sortDirection = ref<TradeTapeSortDirection>('desc')

  const filters = ref<TradeTapeFilters>({
    priceMin: null,
    priceMax: null,
    qtyMin: null,
    qtyMax: null,
    msPattern: null,
    side: 'all',
  })

  const toggleSort = (key: TradeTapeSortKey): void => {
    if (sortKey.value === key) {
      sortDirection.value = sortDirection.value === 'asc' ? 'desc' : 'asc'
    } else {
      sortKey.value = key
      sortDirection.value = key === 'time' ? 'desc' : 'asc'
    }
  }

  const updateFilters = (next: Partial<TradeTapeFilters>): void => {
    filters.value = { ...filters.value, ...next }
  }

  const resetFilters = (): void => {
    filters.value = {
      priceMin: null,
      priceMax: null,
      qtyMin: null,
      qtyMax: null,
      msPattern: null,
      side: 'all',
    }
  }

  const matchesFilters = (record: AggTradeRecord, current: TradeTapeFilters): boolean => {
    if (current.priceMin !== null && record.price < current.priceMin) return false
    if (current.priceMax !== null && record.price > current.priceMax) return false
    if (current.qtyMin !== null && record.qty < current.qtyMin) return false
    if (current.qtyMax !== null && record.qty > current.qtyMax) return false
    if (current.msPattern && !matchesMsPattern(record.timeMs, current.msPattern)) return false
    if (current.side === 'buy' && record.isBuyerMaker) return false
    if (current.side === 'sell' && !record.isBuyerMaker) return false
    return true
  }

  const filteredTrades = computed<AggTradeRecord[]>(() => {
    const current = filters.value
    const source = options.rawTrades.value
    if (
      current.priceMin === null &&
      current.priceMax === null &&
      current.qtyMin === null &&
      current.qtyMax === null &&
      !current.msPattern &&
      current.side === 'all'
    ) {
      return source
    }
    const out: AggTradeRecord[] = []
    for (const t of source) {
      if (matchesFilters(t, current)) out.push(t)
    }
    return out
  })

  let sortState: (IncrementalSortState<AggTradeRecord> & {
    key: TradeTapeSortKey
    direction: number
    filters: TradeTapeFilters
  }) | null = null

  const sortedTrades = computed<AggTradeRecord[]>(() => {
    const direction = sortDirection.value === 'asc' ? 1 : -1
    const key = sortKey.value
    const currentFilters = filters.value
    const list = filteredTrades.value
    if (key === 'time') {
      sortState = null
      return list
    }

    const compare = (a: AggTradeRecord, b: AggTradeRecord): number => {
      if (key === 'price') return (a.price - b.price) * direction || (a.timeMs - b.timeMs)
      if (key === 'qty') return (a.qty - b.qty) * direction || (a.timeMs - b.timeMs)
      return (Number(a.isBuyerMaker) - Number(b.isBuyerMaker)) * direction || (a.timeMs - b.timeMs)
    }

    const previous = sortState
      && sortState.key === key
      && sortState.direction === direction
      && sortState.filters === currentFilters
      ? sortState
      : null
    const sorted = sortIncrementally(previous, list, compare)
    sortState = { source: list, sorted, key, direction, filters: currentFilters }
    return sorted
  })

  const displayIsReversed = computed<boolean>(() =>
    sortKey.value === 'time' && sortDirection.value === 'desc',
  )

  const hasActiveFilters = computed<boolean>(() => {
    const c = filters.value
    return (
      c.priceMin !== null ||
      c.priceMax !== null ||
      c.qtyMin !== null ||
      c.qtyMax !== null ||
      (c.msPattern !== null && c.msPattern !== '') ||
      c.side !== 'all'
    )
  })

  return {
    sortKey,
    sortDirection,
    filters,
    sortedTrades,
    displayIsReversed,
    hasActiveFilters,
    toggleSort,
    updateFilters,
    resetFilters,
  }
}
