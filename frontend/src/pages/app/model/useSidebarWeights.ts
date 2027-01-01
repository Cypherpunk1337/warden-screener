import { computed } from 'vue'
import { syncedReactive } from '@/shared/settings'
import type { SidebarColumnKey } from './useSidebarColumns'
import { formatVolumeShort, formatTradesCount } from './format'

export type WeightedColumnKey = Exclude<SidebarColumnKey, 'symbol' | 'change'>

export const SIDEBAR_WEIGHT_KEYS: WeightedColumnKey[] = [
  'volume',
  'natr',
  'natr1m30',
  'natr5m14',
  'range5m',
  'correlation',
  'tradesCount',
  'setup',
]

export const SIDEBAR_WEIGHT_LABELS: Record<WeightedColumnKey, string> = {
  volume: 'Объём, 24ч, $',
  natr: 'NATR, 1м/15',
  natr1m30: 'NATR, 1м/30',
  natr5m14: 'NATR, 5м/14',
  range5m: 'Ренж цены, 1м/5, %',
  correlation: 'Корреляция к BTC, 1м/20',
  tradesCount: 'Сделок, 24ч',
  setup: 'Сетап, касаний',
}

export type SidebarWeightOp = '>=' | '<='

export const SIDEBAR_WEIGHT_OPS: Record<WeightedColumnKey, SidebarWeightOp> = {
  volume: '>=',
  natr: '>=',
  natr1m30: '>=',
  natr5m14: '>=',
  range5m: '>=',
  correlation: '<=',
  tradesCount: '>=',
  setup: '>=',
}

export const SIDEBAR_WEIGHT_OP_SYMBOLS: Record<SidebarWeightOp, string> = {
  '>=': '≥',
  '<=': '≤',
}

export const DEFAULT_SIDEBAR_WEIGHT_COLOR = '#f59e0b'

export const formatWeightValue = (key: WeightedColumnKey, v: number): string => {
  switch (key) {
    case 'volume':
      return `$${formatVolumeShort(v)}`
    case 'natr':
    case 'natr1m30':
    case 'natr5m14':
      return `${v.toFixed(1)}%`
    case 'range5m':
      return `${v.toFixed(1)}%`
    case 'correlation':
      return v.toFixed(1)
    case 'tradesCount':
      return formatTradesCount(v)
    case 'setup':
      return String(Math.round(v))
  }
}

interface StoredState {
  weights: Partial<Record<WeightedColumnKey, number>>
  colors: Partial<Record<WeightedColumnKey, string>>
}

const STORAGE_KEY = 'sidebar_weights_v2'

const isWeightKey = (k: string): k is WeightedColumnKey =>
  (SIDEBAR_WEIGHT_KEYS as string[]).includes(k)

const parseStored = (raw: unknown): StoredState => {
  try {
    if (!raw || typeof raw !== 'object') return { weights: {}, colors: {} }
    const parsed = raw as Partial<StoredState> & Record<string, unknown>
    const weights: Partial<Record<WeightedColumnKey, number>> = {}
    const colors: Partial<Record<WeightedColumnKey, string>> = {}
    const w = parsed.weights ?? parsed
    const c = parsed.colors ?? {}
    for (const key of SIDEBAR_WEIGHT_KEYS) {
      const wv = (w as Record<string, unknown>)[key]
      if (typeof wv === 'number' && Number.isFinite(wv)) weights[key] = wv
      const cv = (c as Record<string, unknown>)[key]
      if (typeof cv === 'string' && cv.length > 0) colors[key] = cv
    }
    return { weights, colors }
  } catch {
    return { weights: {}, colors: {} }
  }
}

const stored = syncedReactive<StoredState>({ name: 'sidebarWeights', legacyKey: STORAGE_KEY, parse: parseStored })
const weights = stored.weights
const colors = stored.colors

const weightsSignature = computed(() => JSON.stringify([weights, colors]))

export const useSidebarWeights = () => {
  const setWeight = (key: WeightedColumnKey, value: number | null): void => {
    if (value === null || !Number.isFinite(value)) {
      delete weights[key]
      return
    }
    weights[key] = value
  }

  const setColor = (key: WeightedColumnKey, color: string | null): void => {
    if (color === null) {
      delete colors[key]
      return
    }
    colors[key] = color
  }

  const getColor = (key: WeightedColumnKey): string =>
    colors[key] ?? DEFAULT_SIDEBAR_WEIGHT_COLOR

  const isEmphasized = (key: WeightedColumnKey, value: number | null): boolean => {
    if (value === null) return false
    const w = weights[key]
    if (w === undefined) return false
    return SIDEBAR_WEIGHT_OPS[key] === '<=' ? value <= w : value >= w
  }

  return {
    weights,
    colors,
    setWeight,
    setColor,
    getColor,
    isEmphasized,
    isWeightKey,
    weightsSignature,
  }
}
