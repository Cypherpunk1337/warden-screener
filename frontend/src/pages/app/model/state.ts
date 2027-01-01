import type { LocationQuery, LocationQueryRaw, LocationQueryValue } from 'vue-router'
import type { Exchange } from '@/shared/api'
import { supportsTwoHours } from '@/shared/lib/exchange'

export type GridSize = `${number}x${number}`
export type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'
export type SortKey = '' | 'change_24h_percent' | 'volume_usd' | 'natr' | 'natr_1m_30' | 'natr_5m_14' | 'range_5m' | 'correlation' | 'trade_count_24h' | 'setup'
export type SortOrder = 'asc' | 'desc'
export type SortRefreshMode = 'auto' | '5s' | '15s' | 'off'

export interface AppState {
  exchange: Exchange
  grid: GridSize
  timeframe: Timeframe
  page: number
}

export const STORAGE_KEY = 'home_page_state_v1'
export const VOLUME_MIN = 0
export const VOLUME_MAX = 500_000_000
export const VOLUME_STEP = 100_000
export const DEFAULT_EXCHANGE: Exchange = 'binance_futures'
export const DEFAULT_GRID: GridSize = '2x2'
export const MOBILE_GRID: GridSize = '1x1'
export const GRID_MIN_DIM = 1
export const GRID_MAX_DIM = 6
export const GRID_MIN_CELLS = 2
export const DEFAULT_TIMEFRAME: Timeframe = '5m'
export const DEFAULT_PAGE = 0

export const timeframeOptions: Timeframe[] = ['1m', '5m', '15m', '1h', '2h', '4h', '1d']
export const fullscreenTimeframeOptionsWithSeconds: Timeframe[] = ['1s', '5s', '15s', '1m', '5m', '15m', '1h', '2h', '4h', '1d']
export const SECOND_TIMEFRAMES: ReadonlySet<Timeframe> = new Set<Timeframe>(['1s', '5s', '15s'])

export const getTimeframeLabel = (value: Timeframe): string => {
  if (value.endsWith('s')) {
    return `${value.slice(0, -1)}с`
  }
  if (value.endsWith('m')) {
    return `${value.slice(0, -1)}м`
  }
  if (value.endsWith('h')) {
    return `${value.slice(0, -1)}ч`
  }
  if (value.endsWith('d')) {
    return `${value.slice(0, -1)}д`
  }
  if (value.endsWith('w')) {
    return `${value.slice(0, -1)}н`
  }
  return value
}
export const exchangeOptions: Exchange[] = ['binance_futures', 'binance_spot', 'bybit_futures', 'bybit_spot', 'okx_swap', 'okx_spot', 'gate_futures', 'gate_spot', 'aster_futures', 'aster_spot', 'bitget_futures', 'bitget_spot', 'kucoin_futures', 'kucoin_spot', 'hyperliquid_futures']
export const sortRefreshOptions: SortRefreshMode[] = ['auto', '5s', '15s', 'off']
export const DEFAULT_SORT_REFRESH_MODE: SortRefreshMode = 'auto'

export const normalizeSortRefreshMode = (value: unknown): SortRefreshMode => {
  if (value === 'auto' || value === '5s' || value === '15s' || value === 'off') {
    return value
  }
  return DEFAULT_SORT_REFRESH_MODE
}

export const getSortRefreshLabel = (mode: SortRefreshMode): string => {
  if (mode === 'auto') return 'Авто'
  if (mode === '5s') return '5с'
  if (mode === '15s') return '15с'
  return 'Выкл'
}

const firstQueryValue = (value: LocationQueryValue | LocationQueryValue[] | undefined): string | undefined => {
  if (Array.isArray(value)) {
    const first = value[0]
    return first === null || first === undefined ? undefined : String(first)
  }
  if (value === null || value === undefined) {
    return undefined
  }
  return String(value)
}

export const normalizeExchange = (value: unknown): Exchange =>
  typeof value === 'string' && (exchangeOptions as readonly string[]).includes(value) ? (value as Exchange) : DEFAULT_EXCHANGE

export const normalizeGrid = (value: unknown): GridSize => {
  if (typeof value !== 'string') {
    return DEFAULT_GRID
  }
  const match = value.match(/^(\d+)x(\d+)$/)
  if (!match) {
    return DEFAULT_GRID
  }
  const cols = Number(match[1])
  const rows = Number(match[2])
  if (!Number.isInteger(cols) || !Number.isInteger(rows)) {
    return DEFAULT_GRID
  }
  if (cols < GRID_MIN_DIM || cols > GRID_MAX_DIM || rows < GRID_MIN_DIM || rows > GRID_MAX_DIM) {
    return DEFAULT_GRID
  }
  if (cols * rows < GRID_MIN_CELLS) {
    return DEFAULT_GRID
  }
  return `${cols}x${rows}`
}

export const normalizeTimeframe = (value: unknown): Timeframe => {
  if (typeof value !== 'string') {
    return DEFAULT_TIMEFRAME
  }
  const normalizedValue = value.trim().toLowerCase() === '5м' ? '5m' : value
  return timeframeOptions.includes(normalizedValue as Timeframe) ? (normalizedValue as Timeframe) : DEFAULT_TIMEFRAME
}

export const normalizePage = (value: unknown): number => {
  const parsed = Number(value)
  if (!Number.isFinite(parsed)) {
    return DEFAULT_PAGE
  }
  return Math.max(0, Math.floor(parsed))
}

export const buildState = (base: Partial<AppState>): AppState => {
  const nextExchange = normalizeExchange(base.exchange)
  const nextTimeframe = normalizeTimeframe(base.timeframe)

  return {
    exchange: nextExchange,
    grid: normalizeGrid(base.grid),
    timeframe: nextTimeframe === '2h' && !supportsTwoHours(nextExchange) ? '1h' : nextTimeframe,
    page: normalizePage(base.page),
  }
}

export const readStoredState = (): Partial<AppState> => {
  if (typeof window === 'undefined') {
    return {}
  }

  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return {}
    }
    const parsed = JSON.parse(raw) as Record<string, unknown>
    return {
      exchange: normalizeExchange(parsed.exchange),
      grid: normalizeGrid(parsed.grid),
      timeframe: normalizeTimeframe(parsed.timeframe),
      page: normalizePage(parsed.page),
    }
  } catch {
    return {}
  }
}

export const writeStoredState = (state: AppState): void => {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state))
  } catch {
    return
  }
}

export const parseQueryState = (query: LocationQuery): Partial<AppState> => {
  const exchange = firstQueryValue(query.exchange)
  const grid = firstQueryValue(query.grid)
  const tf = firstQueryValue(query.tf)
  const page = firstQueryValue(query.page)

  return {
    exchange: exchange === undefined ? undefined : normalizeExchange(exchange),
    grid: grid === undefined ? undefined : normalizeGrid(grid),
    timeframe: tf === undefined ? undefined : normalizeTimeframe(tf),
    page: page === undefined ? undefined : normalizePage(Number(page) - 1),
  }
}

export const buildInitialState = (query: LocationQuery = {}): AppState => {
  const stored = readStoredState()
  const queryState = parseQueryState(query)
  return buildState({
    exchange: queryState.exchange ?? stored.exchange ?? DEFAULT_EXCHANGE,
    grid: queryState.grid ?? stored.grid ?? DEFAULT_GRID,
    timeframe: queryState.timeframe ?? stored.timeframe ?? DEFAULT_TIMEFRAME,
    page: queryState.page ?? stored.page ?? DEFAULT_PAGE,
  })
}

export const buildRouteQuery = (state: AppState): LocationQueryRaw => ({
  exchange: state.exchange,
  grid: state.grid,
  tf: state.timeframe,
  page: String(state.page + 1),
})

export const isQueryEqual = (query: LocationQuery, nextQuery: LocationQueryRaw): boolean => {
  const keys = ['exchange', 'grid', 'tf', 'page'] as const

  return keys.every((key) => {
    const current = firstQueryValue(query[key])
    const next = firstQueryValue(nextQuery[key] as LocationQueryValue | LocationQueryValue[] | undefined)
    return current === next
  })
}

export const getGridPageSize = (grid: GridSize): number => {
  const [columnsRaw, rowsRaw] = grid.split('x')
  const columns = Number(columnsRaw)
  const rows = Number(rowsRaw)
  const total = columns * rows
  return Number.isFinite(total) && total > 0 ? total : 4
}
