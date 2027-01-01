import type { DensitySizeClass } from '@/shared/api/types'
import { ALL_DENSITY_EXCHANGE_KEYS } from './exchanges'

export const DENSITY_SIZE_CLASSES: readonly DensitySizeClass[] = ['small', 'medium', 'large']

export const DEFAULT_DENSITY_CLASS_COLORS: Record<DensitySizeClass, string> = {
  small: '#6b7280',
  medium: '#5b9bd5',
  large: '#a855f7',
}

export const DENSITY_CLASS_LABELS: Record<DensitySizeClass, string> = {
  small: 'Малая',
  medium: 'Средняя',
  large: 'Крупная',
}

export const DENSITY_CLUSTER_CLASS_LABELS: Record<DensitySizeClass, string> = {
  small: 'Малый',
  medium: 'Средний',
  large: 'Крупный',
}

export const DENSITY_CLASS_RANK: Record<DensitySizeClass, number> = {
  small: 1,
  medium: 2,
  large: 3,
}

export const densitySizeClassOf = (value: unknown): DensitySizeClass =>
  value === 'medium' || value === 'large' ? value : 'small'

export type DensityVisibleClasses = Record<DensitySizeClass, boolean>

export type DensityClassColors = Record<DensitySizeClass, string>

export const DEFAULT_DENSITY_MIN_LIFETIME_SEC = 300

export const DENSITY_LIFETIME_OPTIONS: ReadonlyArray<{ value: number; label: string }> = [
  { value: 1, label: '1 сек' },
  { value: 5, label: '5 сек' },
  { value: 30, label: '30 сек' },
  { value: 60, label: '1 мин' },
  { value: 120, label: '2 мин' },
  { value: 300, label: '5 мин' },
  { value: 900, label: '15 мин' },
  { value: 1800, label: '30 мин' },
  { value: 3600, label: '1 час' },
]

export const DEFAULT_DENSITY_DISTANCE_PERCENT = 10

export const DENSITY_DISTANCE_OPTIONS: readonly number[] = [1, 2, 3, 5, 7, 10, 15, 20]

export const DENSITY_MAX_DISTANCE_PERCENT = 20

export const DEFAULT_DENSITY_MIN_SIZE = 10_000

export interface DensitySettings {
  selectedExchanges: string[]
  knownExchanges: string[]
  densitiesPerSide: number
  visibleClasses: DensityVisibleClasses
  classColors: DensityClassColors
  minLifetimeSec: number
  distanceLimitPercent: number
  minSize: number
  favorites: string[]
  hiddenAssets: string[]
}

export const densityAgeSec = (firstSeenAt: number | null | undefined, nowSec: number): number | null =>
  typeof firstSeenAt === 'number' && Number.isFinite(firstSeenAt) && firstSeenAt > 0 ? nowSec - firstSeenAt : null

export const passesDensityLifetime = (firstSeenAt: number | null | undefined, minLifetimeSec: number, nowSec: number): boolean => {
  if (minLifetimeSec <= 0) return true
  const age = densityAgeSec(firstSeenAt, nowSec)
  return age !== null && age >= minLifetimeSec
}

const KNOWN_EXCHANGES_BEFORE_OKX: readonly string[] = [
  'binance:spot', 'binance:futures',
  'bybit:spot', 'bybit:linear',
  'bitget:spot', 'bitget:futures',
  'gate:spot', 'gate:futures',
  'kucoin:spot', 'kucoin:futures',
  'aster:spot', 'aster:futures',
]

export const createDefaultSettings = (): DensitySettings => ({
  selectedExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
  knownExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
  densitiesPerSide: 5,
  visibleClasses: { small: true, medium: true, large: true },
  classColors: { ...DEFAULT_DENSITY_CLASS_COLORS },
  minLifetimeSec: DEFAULT_DENSITY_MIN_LIFETIME_SEC,
  distanceLimitPercent: DEFAULT_DENSITY_DISTANCE_PERCENT,
  minSize: DEFAULT_DENSITY_MIN_SIZE,
  favorites: [],
  hiddenAssets: [],
})

const readVisible = (raw: unknown): boolean | null => {
  if (!raw || typeof raw !== 'object') return null
  const visible = (raw as Record<string, unknown>).visible
  return typeof visible === 'boolean' ? visible : null
}

const parseVisibleClasses = (parsed: Record<string, unknown>, fallback: DensityVisibleClasses): DensityVisibleClasses => {
  const raw = parsed.visibleClasses
  if (raw && typeof raw === 'object') {
    const obj = raw as Record<string, unknown>
    return {
      small: typeof obj.small === 'boolean' ? obj.small : fallback.small,
      medium: typeof obj.medium === 'boolean' ? obj.medium : fallback.medium,
      large: typeof obj.large === 'boolean' ? obj.large : fallback.large,
    }
  }
  const legacyTiers = Array.isArray(parsed.tiers) ? parsed.tiers : []
  return {
    small: readVisible(parsed.baseTier) ?? fallback.small,
    medium: readVisible(legacyTiers[0]) ?? fallback.medium,
    large: readVisible(legacyTiers[1]) ?? fallback.large,
  }
}

const HEX_COLOR = /^#[0-9a-fA-F]{6}$/

const readColor = (raw: unknown): string | null => {
  if (!raw || typeof raw !== 'object') return null
  const color = (raw as Record<string, unknown>).color
  return typeof color === 'string' && HEX_COLOR.test(color) ? color : null
}

const parseClassColors = (parsed: Record<string, unknown>, fallback: DensityClassColors): DensityClassColors => {
  const raw = parsed.classColors
  if (raw && typeof raw === 'object') {
    const obj = raw as Record<string, unknown>
    const pick = (key: DensitySizeClass): string => {
      const value = obj[key]
      return typeof value === 'string' && HEX_COLOR.test(value) ? value : fallback[key]
    }
    return { small: pick('small'), medium: pick('medium'), large: pick('large') }
  }
  const legacyTiers = Array.isArray(parsed.tiers) ? parsed.tiers : []
  return {
    small: readColor(parsed.baseTier) ?? fallback.small,
    medium: readColor(legacyTiers[0]) ?? fallback.medium,
    large: readColor(legacyTiers[1]) ?? fallback.large,
  }
}

const parseMinLifetime = (raw: unknown, fallback: number): number =>
  typeof raw === 'number' && Number.isFinite(raw) && raw > 0 ? Math.round(raw) : fallback

const parseDistance = (raw: unknown, fallback: number): number =>
  typeof raw === 'number' && Number.isFinite(raw) && raw > 0 && raw <= DENSITY_MAX_DISTANCE_PERCENT ? raw : fallback

const parseStringList = (raw: unknown): string[] =>
  Array.isArray(raw) ? raw.filter((item): item is string => typeof item === 'string') : []

const parseHiddenAssets = (parsed: Record<string, unknown>): string[] => {
  if (Array.isArray(parsed.hiddenAssets)) return Array.from(new Set(parseStringList(parsed.hiddenAssets)))
  if (!Array.isArray(parsed.symbolOverrides)) return []
  const hidden = new Set<string>()
  for (const item of parsed.symbolOverrides) {
    if (!item || typeof item !== 'object') continue
    const obj = item as Record<string, unknown>
    if (typeof obj.baseAsset === 'string' && obj.visible === false) hidden.add(obj.baseAsset)
  }
  return Array.from(hidden)
}

export const parseSettings = (raw: unknown): DensitySettings => {
  const defaults = createDefaultSettings()
  if (!raw || typeof raw !== 'object') return defaults
  const parsed = raw as Record<string, unknown>
  const knownExchanges = parseKnownExchanges(parsed.knownExchanges)
  return {
    selectedExchanges: mergeSelectedExchanges(defaults.selectedExchanges, parsed.selectedExchanges, knownExchanges),
    knownExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
    densitiesPerSide: typeof parsed.densitiesPerSide === 'number' && parsed.densitiesPerSide >= 0 ? parsed.densitiesPerSide : defaults.densitiesPerSide,
    visibleClasses: parseVisibleClasses(parsed, defaults.visibleClasses),
    classColors: parseClassColors(parsed, defaults.classColors),
    minLifetimeSec: parseMinLifetime(parsed.minLifetimeSec, defaults.minLifetimeSec),
    distanceLimitPercent: parseDistance(parsed.distanceLimitPercent, defaults.distanceLimitPercent),
    minSize: typeof parsed.minSize === 'number' && parsed.minSize > 0 ? parsed.minSize : defaults.minSize,
    favorites: parseStringList(parsed.favorites),
    hiddenAssets: parseHiddenAssets(parsed),
  }
}

export const parseKnownExchanges = (raw: unknown): string[] => {
  if (Array.isArray(raw)) {
    return raw.filter((k): k is string => typeof k === 'string')
  }
  return [...KNOWN_EXCHANGES_BEFORE_OKX]
}

export const mergeSelectedExchanges = (defaults: string[], saved: unknown, knownExchanges: string[]): string[] => {
  if (!Array.isArray(saved)) return [...defaults]
  const result = saved.filter((k): k is string => typeof k === 'string')
  const knownSet = new Set(knownExchanges)
  for (const key of defaults) {
    if (!knownSet.has(key) && !result.includes(key)) {
      result.push(key)
    }
  }
  return result
}
