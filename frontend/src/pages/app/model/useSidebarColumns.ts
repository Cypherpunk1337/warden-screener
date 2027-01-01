import { computed } from 'vue'
import { syncedRef } from '@/shared/settings'
import type { Exchange } from '@/shared/api'

export type SidebarColumnKey = 'symbol' | 'volume' | 'change' | 'natr' | 'natr1m30' | 'natr5m14' | 'range5m' | 'correlation' | 'tradesCount' | 'setup'

export interface SidebarColumn {
  key: SidebarColumnKey
  visible: boolean
}

export const SIDEBAR_COLUMN_KEYS: SidebarColumnKey[] = ['symbol', 'volume', 'change', 'natr', 'natr1m30', 'natr5m14', 'range5m', 'correlation', 'tradesCount', 'setup']

export const SIDEBAR_COLUMN_LABELS: Record<SidebarColumnKey, string> = {
  symbol: 'Монета',
  volume: 'Объём',
  change: '24ч%',
  natr: 'NATR(15)',
  natr1m30: 'NATR 1/30',
  natr5m14: 'NATR 5/14',
  range5m: 'R5',
  correlation: 'Корр.',
  tradesCount: 'Сделки',
  setup: 'Сетап',
}

export const SIDEBAR_COLUMN_HEADER_LABELS: Record<SidebarColumnKey, string> = {
  ...SIDEBAR_COLUMN_LABELS,
  setup: 'SET',
}

export const SIDEBAR_COLUMN_WIDTH: Record<SidebarColumnKey, number> = {
  symbol: 110,
  volume: 54,
  change: 60,
  natr: 70,
  natr1m30: 72,
  natr5m14: 72,
  range5m: 46,
  correlation: 46,
  tradesCount: 54,
  setup: 64,
}

export const SIDEBAR_FAV_COL_WIDTH = 26
export const SIDEBAR_ADD_COL_WIDTH = 36

export const isSidebarColumnAllowedForExchange = (key: SidebarColumnKey, exchange: Exchange): boolean => {
  if (key === 'tradesCount') return exchange === 'binance_futures' || exchange === 'binance_spot'
  return true
}

export const computeSidebarWidth = (visibleColumns: SidebarColumn[], exchange: Exchange): number => {
  let total = SIDEBAR_FAV_COL_WIDTH + SIDEBAR_ADD_COL_WIDTH
  for (const col of visibleColumns) {
    if (!isSidebarColumnAllowedForExchange(col.key, exchange)) continue
    total += SIDEBAR_COLUMN_WIDTH[col.key]
  }
  return total
}

const STORAGE_KEY = 'app-sidebar-columns'

const defaultColumns = (): SidebarColumn[] =>
  SIDEBAR_COLUMN_KEYS.map((key) => ({ key, visible: true }))

const parseColumns = (raw: unknown): SidebarColumn[] => {
  try {
    if (!Array.isArray(raw)) return defaultColumns()
    const parsed = raw as Array<{ key: string; visible: boolean }>
    const known = new Map<SidebarColumnKey, SidebarColumn>()
    for (const item of parsed) {
      if (SIDEBAR_COLUMN_KEYS.includes(item.key as SidebarColumnKey)) {
        known.set(item.key as SidebarColumnKey, {
          key: item.key as SidebarColumnKey,
          visible: item.key === 'symbol' || Boolean(item.visible),
        })
      }
    }
    const ordered: SidebarColumn[] = []
    for (const item of parsed) {
      const col = known.get(item.key as SidebarColumnKey)
      if (col && !ordered.some((c) => c.key === col.key)) ordered.push(col)
    }
    for (const key of SIDEBAR_COLUMN_KEYS) {
      if (!ordered.some((c) => c.key === key)) ordered.push({ key, visible: true })
    }
    return ordered
  } catch {
    return defaultColumns()
  }
}

const sidebarColumns = syncedRef<SidebarColumn[]>({ name: 'sidebarColumns', legacyKey: STORAGE_KEY, parse: parseColumns })

const createColumnsState = () => {
  const columns = sidebarColumns

  const visibleColumns = computed<SidebarColumn[]>(() => {
    return columns.value.filter((c) => c.visible)
  })

  const moveColumn = (fromKey: SidebarColumnKey, toKey: SidebarColumnKey): void => {
    if (fromKey === toKey) return
    const fromIdx = columns.value.findIndex((c) => c.key === fromKey)
    const toIdx = columns.value.findIndex((c) => c.key === toKey)
    if (fromIdx === -1 || toIdx === -1) return
    const next = [...columns.value]
    const moved = next.splice(fromIdx, 1)[0]
    if (!moved) return
    next.splice(toIdx, 0, moved)
    columns.value = next
  }

  const setColumnVisible = (key: SidebarColumnKey, visible: boolean): void => {
    if (key === 'symbol') return
    const idx = columns.value.findIndex((c) => c.key === key)
    if (idx === -1) return
    const next = [...columns.value]
    const current = next[idx]
    if (!current) return
    next[idx] = { key: current.key, visible }
    columns.value = next
  }

  return {
    columns,
    visibleColumns,
    moveColumn,
    setColumnVisible,
  }
}

let sharedColumnsState: ReturnType<typeof createColumnsState> | null = null

export const useSidebarColumns = () => {
  if (!sharedColumnsState) {
    sharedColumnsState = createColumnsState()
  }
  return sharedColumnsState
}
