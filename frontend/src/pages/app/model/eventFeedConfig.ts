import { SERVER_IMPULSE_MIN_PERCENT } from './impulseThresholds'
import type { UiTermSelectOption } from '@/shared/ui/terminal'
import type { EventMergeSettings, MergeExchange } from '@/shared/composables/useEventMergeSettings'
import { EXCHANGE_LOGOS } from '@/shared/lib/exchange'

export interface FeedExchangeOption {
  key: string
  label: string
  icon: string
}

export const FEED_EXCHANGES: FeedExchangeOption[] = [
  { key: 'binance', label: 'Binance', icon: EXCHANGE_LOGOS.binance_futures },
  { key: 'bybit', label: 'Bybit', icon: EXCHANGE_LOGOS.bybit_futures },
  { key: 'bitget', label: 'Bitget', icon: EXCHANGE_LOGOS.bitget_futures },
  { key: 'gate', label: 'Gate', icon: EXCHANGE_LOGOS.gate_futures },
  { key: 'kucoin', label: 'KuCoin', icon: EXCHANGE_LOGOS.kucoin_futures },
  { key: 'aster', label: 'Aster', icon: EXCHANGE_LOGOS.aster_futures },
  { key: 'okx', label: 'OKX', icon: EXCHANGE_LOGOS.okx_swap },
]

const PERP_EXCHANGES = ['binance', 'bybit', 'okx', 'gate', 'aster', 'bitget', 'kucoin']

export const EXCHANGES_BY_CATEGORY: Record<string, string[]> = {
  density: FEED_EXCHANGES.map((exchange) => exchange.key),
  impulse: PERP_EXCHANGES,
  bigtrade: PERP_EXCHANGES,
  level: PERP_EXCHANGES,
  twap: [],
  uptick: ['okx', 'bybit'],
}

export const exchangeOptionsOf = (category: string): FeedExchangeOption[] => {
  const keys = EXCHANGES_BY_CATEGORY[category] ?? PERP_EXCHANGES
  return FEED_EXCHANGES.filter((exchange) => keys.includes(exchange.key))
}

export const hasExchangeFilter = (category: string): boolean =>
  (EXCHANGES_BY_CATEGORY[category] ?? PERP_EXCHANGES).length > 0

export const MERGE_EXCHANGE_OPTIONS: UiTermSelectOption[] = [
  { value: 'binance_futures', label: 'Binance' },
  { value: 'bybit_linear', label: 'Bybit' },
  { value: 'okx_swap', label: 'OKX Swap' },
  { value: 'binance_spot', label: 'Binance Spot' },
  { value: 'bybit_spot', label: 'Bybit Spot' },
  { value: 'okx_spot', label: 'OKX Spot' },
  { value: 'gate_futures', label: 'Gate Futures' },
  { value: 'gate_spot', label: 'Gate Spot' },
  { value: 'aster_futures', label: 'Aster Futures' },
  { value: 'aster_spot', label: 'Aster Spot' },
  { value: 'bitget_futures', label: 'Bitget Futures' },
  { value: 'bitget_spot', label: 'Bitget Spot' },
  { value: 'kucoin_futures', label: 'KuCoin Futures' },
  { value: 'kucoin_spot', label: 'KuCoin Spot' },
  { value: 'hyperliquid_futures', label: 'Hyperliquid' },
]

export const readCategoryExchanges = (
  config: Record<string, unknown>,
  category: string,
): string[] => {
  const available = EXCHANGES_BY_CATEGORY[category] ?? PERP_EXCHANGES
  const map = config.categoryExchanges
  if (map && typeof map === 'object' && !Array.isArray(map)) {
    const raw = (map as Record<string, unknown>)[category]
    if (Array.isArray(raw)) return available.filter((key) => raw.includes(key))
  }
  return available
}

export const readAllCategoryExchanges = (
  config: Record<string, unknown>,
): Record<string, unknown> => {
  const map = config.categoryExchanges
  return map && typeof map === 'object' && !Array.isArray(map) ? { ...map as Record<string, unknown> } : {}
}

export const readMinImpulseVolume = (config: Record<string, unknown>): number => {
  const raw = Number(config.minImpulseVolume)
  return Number.isFinite(raw) && raw >= 0 ? raw : 0
}

export const readMinImpulsePercent = (config: Record<string, unknown>): number => {
  const raw = Number(config.minImpulsePercent)
  return Number.isFinite(raw) && raw >= 0 ? raw : 0
}

export const readMergeSettings = (
  config: Record<string, unknown>,
  fallback: EventMergeSettings,
): EventMergeSettings => {
  const enabled = config.mergeEnabled
  const windowSec = Number(config.mergeWindowSec)
  const primary = config.mergePrimaryExchange
  return {
    enabled: typeof enabled === 'boolean' ? enabled : fallback.enabled,
    window_sec: Number.isFinite(windowSec) && windowSec > 0 ? windowSec : fallback.window_sec,
    primary_exchange: MERGE_EXCHANGE_OPTIONS.some((option) => option.value === primary)
      ? primary as MergeExchange
      : fallback.primary_exchange,
  }
}

export interface CategoryParams {
  minAmount: number
  minPercent: number
  maxDistance: number
  minLevels: number
  maxDurationMin: number
  subtypes: string[]
}

export const LEVEL_SUBTYPES: { key: string; label: string }[] = [
  { key: 'confirmed', label: 'подтверждён' },
  { key: 'touch', label: 'касание' },
  { key: 'broken', label: 'пробой' },
]

const ALL_LEVEL_SUBTYPES = LEVEL_SUBTYPES.map((subtype) => subtype.key)

const CATEGORY_PARAM_DEFAULTS: Record<string, Partial<CategoryParams>> = {
  'impulse:1s': { minPercent: 3 },
  'impulse:1m': { minPercent: SERVER_IMPULSE_MIN_PERCENT.min1 },
  'impulse:5m': { minPercent: SERVER_IMPULSE_MIN_PERCENT.min5 },
}

const positiveNumber = (raw: unknown, fallback: number): number => {
  const value = Number(raw)
  return Number.isFinite(value) && value >= 0 ? value : fallback
}

export const IMPULSE_KINDS: { key: string; label: string }[] = [
  { key: '1s', label: '1сек' },
  { key: '1m', label: '1м' },
  { key: '5m', label: '5м' },
]

export const paramsKeyOf = (category: string, impulseKind?: string): string =>
  category === 'impulse' && impulseKind ? `impulse:${impulseKind}` : category

export const readCategoryParams = (
  config: Record<string, unknown>,
  category: string,
): CategoryParams => {
  const map = config.categoryParams
  const stored = map && typeof map === 'object' && !Array.isArray(map)
    ? (map as Record<string, unknown>)[category]
    : undefined
  const params = stored && typeof stored === 'object' && !Array.isArray(stored)
    ? stored as Record<string, unknown>
    : {}
  const defaults = CATEGORY_PARAM_DEFAULTS[category] ?? {}
  const fallbackAmount = category === 'impulse:1s' && config.minImpulseVolume !== undefined
    ? readMinImpulseVolume(config)
    : defaults.minAmount ?? 0
  const fallbackPercent = category === 'impulse:1s' && config.minImpulsePercent !== undefined
    ? readMinImpulsePercent(config)
    : defaults.minPercent ?? 0
  const rawSubtypes = params.subtypes
  return {
    minAmount: positiveNumber(params.minAmount, fallbackAmount),
    minPercent: positiveNumber(params.minPercent, fallbackPercent),
    maxDistance: positiveNumber(params.maxDistance, 0),
    minLevels: positiveNumber(params.minLevels, 0),
    maxDurationMin: positiveNumber(params.maxDurationMin, 0),
    subtypes: Array.isArray(rawSubtypes)
      ? ALL_LEVEL_SUBTYPES.filter((key) => rawSubtypes.includes(key))
      : ALL_LEVEL_SUBTYPES,
  }
}

export const readAllCategoryParams = (config: Record<string, unknown>): Record<string, unknown> => {
  const map = config.categoryParams
  return map && typeof map === 'object' && !Array.isArray(map)
    ? { ...map as Record<string, unknown> }
    : {}
}
