import { readLegacyJson, syncedRef, toJson, type Json } from '@/shared/settings'
import type { Exchange } from '@/shared/api'
import { exchangeOptions, STORAGE_KEY as GRID_STATE_STORAGE_KEY } from './state'
import type { SidebarColumnFilter, SidebarNumericColumnKey } from './useSidebarFilters'

export type SidebarSortKey = 'symbol' | 'volume' | 'change' | 'natr' | 'natr1m30' | 'natr5m14' | 'range5m' | 'correlation' | 'tradesCount' | 'setup' | 'watchlist'

export type SidebarFilters = Partial<Record<SidebarNumericColumnKey, SidebarColumnFilter>>

export interface SidebarListSettings {
  sortKey: SidebarSortKey
  sortOrder: 'asc' | 'desc'
  filters: SidebarFilters
}

export const SIDEBAR_SORT_KEYS: readonly SidebarSortKey[] = ['symbol', 'volume', 'change', 'natr', 'natr1m30', 'natr5m14', 'range5m', 'correlation', 'tradesCount', 'setup', 'watchlist']

const FILTER_KEYS: readonly SidebarNumericColumnKey[] = ['volume', 'change', 'natr', 'natr1m30', 'natr5m14', 'range5m', 'correlation', 'tradesCount', 'setup']

const STORAGE_KEY = 'app-sidebar-settings-v2'
const LEGACY_FILTERS_KEY = 'app-sidebar-filters'

const LEGACY_GRID_SORT_KEYS: Record<string, SidebarSortKey> = {
  change_24h_percent: 'change',
  volume_usd: 'volume',
  natr: 'natr',
  natr_1m_30: 'natr1m30',
  natr_5m_14: 'natr5m14',
  range_5m: 'range5m',
  correlation: 'correlation',
  trade_count_24h: 'tradesCount',
  setup: 'setup',
}

export const createDefaultListSettings = (): SidebarListSettings => ({
  sortKey: 'change',
  sortOrder: 'desc',
  filters: {},
})

const DEFAULT_SETTINGS = createDefaultListSettings()

const sanitizeFilters = (raw: unknown): SidebarFilters => {
  if (typeof raw !== 'object' || raw === null) return {}
  const source = raw as Record<string, unknown>
  const out: SidebarFilters = {}
  for (const key of FILTER_KEYS) {
    const entry = source[key]
    if (typeof entry !== 'object' || entry === null) continue
    const { op, value } = entry as { op?: unknown; value?: unknown }
    if (op !== '>=' && op !== '<=') continue
    if (typeof value !== 'number' || !Number.isFinite(value)) continue
    out[key] = { op, value }
  }
  return out
}

const sanitizeSettings = (raw: unknown): SidebarListSettings | null => {
  if (typeof raw !== 'object' || raw === null) return null
  const source = raw as { sortKey?: unknown; sortOrder?: unknown; filters?: unknown }
  const sortKey = SIDEBAR_SORT_KEYS.find((key) => key === source.sortKey) ?? DEFAULT_SETTINGS.sortKey
  return {
    sortKey,
    sortOrder: source.sortOrder === 'asc' ? 'asc' : 'desc',
    filters: sanitizeFilters(source.filters),
  }
}

const readJson = (key: string): unknown => readLegacyJson(key) ?? null

const migrateLegacy = (): Partial<Record<Exchange, SidebarListSettings>> => {
  const legacyFilters = sanitizeFilters(readJson(LEGACY_FILTERS_KEY))
  const gridState = readJson(GRID_STATE_STORAGE_KEY) as { sortKey?: unknown; sortOrder?: unknown } | null
  const gridSortKey = typeof gridState?.sortKey === 'string' ? LEGACY_GRID_SORT_KEYS[gridState.sortKey] : undefined
  if (Object.keys(legacyFilters).length === 0 && gridSortKey === undefined) return {}
  const template: SidebarListSettings = {
    sortKey: gridSortKey ?? DEFAULT_SETTINGS.sortKey,
    sortOrder: gridSortKey !== undefined && gridState?.sortOrder === 'asc' ? 'asc' : 'desc',
    filters: legacyFilters,
  }
  const out: Partial<Record<Exchange, SidebarListSettings>> = {}
  for (const exchange of exchangeOptions) out[exchange] = { ...template, filters: { ...template.filters } }
  return out
}

const readLegacyState = (): Json | undefined => {
  const stored = readLegacyJson(STORAGE_KEY)
  if (typeof stored === 'object' && stored !== null) return stored
  const migrated = migrateLegacy()
  return Object.keys(migrated).length > 0 ? toJson(migrated) : undefined
}

const parseState = (stored: unknown): Partial<Record<Exchange, SidebarListSettings>> => {
  if (typeof stored !== 'object' || stored === null) return {}
  const out: Partial<Record<Exchange, SidebarListSettings>> = {}
  for (const exchange of exchangeOptions) {
    const settings = sanitizeSettings((stored as Record<string, unknown>)[exchange])
    if (settings) out[exchange] = settings
  }
  return out
}

const state = syncedRef<Partial<Record<Exchange, SidebarListSettings>>>({
  name: 'sidebarList',
  legacyKey: STORAGE_KEY,
  readLegacy: readLegacyState,
  parse: parseState,
})

export const getListSettings = (exchange: Exchange): SidebarListSettings =>
  state.value[exchange] ?? DEFAULT_SETTINGS

export const updateListSettings = (exchange: Exchange, patch: Partial<SidebarListSettings>): void => {
  state.value = { ...state.value, [exchange]: { ...getListSettings(exchange), ...patch } }
}
