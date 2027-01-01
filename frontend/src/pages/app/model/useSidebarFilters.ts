import { computed, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { SETUP_MIN_TOUCHES } from '@/shared/lib/setup'
import type { SidebarColumnKey } from './useSidebarColumns'
import { getListSettings, updateListSettings, type SidebarFilters } from './sidebarListSettings'

export type SidebarFilterOp = '>=' | '<='

export type SidebarNumericColumnKey = Exclude<SidebarColumnKey, 'symbol'>

export interface SidebarColumnFilter {
  op: SidebarFilterOp
  value: number
}

export const SIDEBAR_NUMERIC_COLUMN_KEYS: SidebarNumericColumnKey[] = [
  'volume',
  'change',
  'natr',
  'natr1m30',
  'natr5m14',
  'range5m',
  'correlation',
  'tradesCount',
  'setup',
]

export interface SidebarFilterRange {
  min: number
  max: number
  maxIndex: number
  indexToValue: (idx: number) => number
  valueToIndex: (v: number) => number
}

const linearRange = (min: number, max: number, step: number): SidebarFilterRange => {
  const maxIndex = Math.round((max - min) / step)
  return {
    min,
    max,
    maxIndex,
    indexToValue: (idx) => {
      const clamped = Math.min(maxIndex, Math.max(0, idx))
      return min + clamped * step
    },
    valueToIndex: (v) => {
      const clamped = Math.min(max, Math.max(min, v))
      return Math.round((clamped - min) / step)
    },
  }
}

const VOLUME_SEGMENTS: readonly { max: number; step: number }[] = [
  { max: 1_000_000, step: 50_000 },
  { max: 10_000_000, step: 500_000 },
  { max: 500_000_000, step: 10_000_000 },
  { max: 1_000_000_000, step: 100_000_000 },
  { max: 10_000_000_000, step: 1_000_000_000 },
]

const volumeRange = (): SidebarFilterRange => {
  let from = 0
  const segments = VOLUME_SEGMENTS.map((segment) => {
    const item = { from, max: segment.max, step: segment.step, count: Math.round((segment.max - from) / segment.step) }
    from = segment.max
    return item
  })
  const max = from
  const maxIndex = segments.reduce((sum, segment) => sum + segment.count, 0)
  return {
    min: 0,
    max,
    maxIndex,
    indexToValue: (idx) => {
      let rest = Math.min(maxIndex, Math.max(0, Math.round(idx)))
      for (const segment of segments) {
        if (rest <= segment.count) return segment.from + rest * segment.step
        rest -= segment.count
      }
      return max
    },
    valueToIndex: (v) => {
      let offset = 0
      for (const segment of segments) {
        if (v <= segment.max) return offset + Math.round((Math.max(segment.from, v) - segment.from) / segment.step)
        offset += segment.count
      }
      return maxIndex
    },
  }
}

export const SIDEBAR_FILTER_RANGES: Record<SidebarNumericColumnKey, SidebarFilterRange> = {
  volume: volumeRange(),
  change: linearRange(-99, 99, 1),
  natr: linearRange(0, 10, 0.5),
  natr1m30: linearRange(0, 10, 0.5),
  natr5m14: linearRange(0, 10, 0.5),
  range5m: linearRange(0, 10, 0.5),
  correlation: linearRange(-1, 1, 0.1),
  tradesCount: linearRange(0, 1_000_000, 10_000),
  setup: linearRange(SETUP_MIN_TOUCHES, 20, 1),
}

export const SIDEBAR_FILTER_OPS: Record<SidebarNumericColumnKey, readonly SidebarFilterOp[]> = {
  volume: ['>='],
  change: ['>=', '<='],
  natr: ['>='],
  natr1m30: ['>='],
  natr5m14: ['>='],
  range5m: ['>='],
  correlation: ['>=', '<='],
  tradesCount: ['>='],
  setup: ['>='],
}

const AMOUNT_KEYS: ReadonlySet<SidebarNumericColumnKey> = new Set(['volume', 'tradesCount'])

const AMOUNT_SUFFIXES: Record<string, number> = {
  '': 1,
  k: 1_000,
  к: 1_000,
  m: 1_000_000,
  м: 1_000_000,
  b: 1_000_000_000,
  б: 1_000_000_000,
}

const trimZeros = (value: string): string => value.replace(/\.?0+$/, '')

const formatAmount = (value: number): string => {
  const abs = Math.abs(value)
  if (abs >= 1_000_000_000) return `${trimZeros((value / 1_000_000_000).toFixed(2))}B`
  if (abs >= 1_000_000) return `${trimZeros((value / 1_000_000).toFixed(2))}M`
  if (abs >= 1_000) return `${trimZeros((value / 1_000).toFixed(2))}K`
  return String(Math.round(value))
}

export const formatSidebarFilterValue = (key: SidebarNumericColumnKey, value: number): string => {
  if (key === 'volume') return `$${formatAmount(value)}`
  if (key === 'tradesCount') return formatAmount(value)
  if (key === 'setup') return String(Math.round(value))
  if (key === 'correlation') return trimZeros(value.toFixed(2))
  return `${trimZeros(value.toFixed(2))}%`
}

export const formatSidebarFilterInput = (key: SidebarNumericColumnKey, value: number): string =>
  AMOUNT_KEYS.has(key) ? formatAmount(value) : trimZeros(value.toFixed(2))

export const parseSidebarFilterInput = (key: SidebarNumericColumnKey, raw: string): number | null => {
  const text = raw.trim().toLowerCase().replace(/[\s$%]/g, '').replace(',', '.')
  if (AMOUNT_KEYS.has(key)) {
    const match = text.match(/^(\d+(?:\.\d+)?)([a-zа-я]?)$/)
    const multiplier = match ? AMOUNT_SUFFIXES[match[2] ?? ''] : undefined
    return match && multiplier !== undefined ? Math.round(Number(match[1]) * multiplier) : null
  }
  if (!/^-?\d+(\.\d+)?$/.test(text)) return null
  return Number(text)
}

export const useSidebarFilters = (exchange: Ref<Exchange>) => {
  const filters = computed<SidebarFilters>(() => getListSettings(exchange.value).filters)

  const getFilter = (key: SidebarNumericColumnKey): SidebarColumnFilter | null =>
    filters.value[key] ?? null

  const setFilter = (key: SidebarNumericColumnKey, op: SidebarFilterOp, value: number): void => {
    updateListSettings(exchange.value, { filters: { ...filters.value, [key]: { op, value } } })
  }

  const clearFilter = (key: SidebarNumericColumnKey): void => {
    if (!(key in filters.value)) return
    const next = { ...filters.value }
    delete next[key]
    updateListSettings(exchange.value, { filters: next })
  }

  return {
    filters,
    getFilter,
    setFilter,
    clearFilter,
  }
}
