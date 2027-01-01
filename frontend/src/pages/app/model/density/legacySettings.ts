import { ALL_DENSITY_EXCHANGE_KEYS } from './exchanges'
import {
  DEFAULT_DENSITY_DISTANCE_PERCENT,
  DEFAULT_DENSITY_MIN_LIFETIME_SEC,
  DENSITY_MAX_DISTANCE_PERCENT,
  mergeSelectedExchanges,
  parseKnownExchanges,
} from './settings'

export const DEFAULT_MIN_SIZE = 100_000

const DENSITY_VOL_MAX_NORMAL = 2_000_000
const DENSITY_VOL_MAX_HEAVY = 20_000_000

export const densityVolMax = (volMin: number, isHeavyweight: boolean): number =>
  Math.max(isHeavyweight ? DENSITY_VOL_MAX_HEAVY : DENSITY_VOL_MAX_NORMAL, volMin + DEFAULT_MIN_SIZE)

export interface DensityTier {
  multiplier: number
  visible: boolean
  color: string
}

export interface SymbolOverride {
  baseAsset: string
  minSizeSpot: number
  minSizeFutures: number
  visible: boolean
  exchanges: string[]
  tier1Multiplier: number | null
  tier2Multiplier: number | null
}

export interface DensityBaseTier {
  visible: boolean
  color: string
}

export interface LegacyDensitySettings {
  selectedExchanges: string[]
  knownExchanges: string[]
  minSizes: Record<string, number>
  densitiesPerSide: number
  baseTier: DensityBaseTier
  tiers: [DensityTier, DensityTier]
  favorites: string[]
  symbolOverrides: SymbolOverride[]
  minLifetimeSec: number
  distanceLimitPercent: number
}

export const LEGACY_TIER_LABELS = {
  base_tier: 'Базовая',
  tier_1: 'Средняя',
  tier_2: 'Большая',
} as const

const buildDefaultMinSizes = (): Record<string, number> => {
  const result: Record<string, number> = {}
  for (const key of ALL_DENSITY_EXCHANGE_KEYS) {
    result[key] = DEFAULT_MIN_SIZE
  }
  return result
}

export const createDefaultLegacySettings = (): LegacyDensitySettings => ({
  selectedExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
  knownExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
  minSizes: buildDefaultMinSizes(),
  densitiesPerSide: 5,
  baseTier: { visible: true, color: '#6b7280' },
  tiers: [
    { multiplier: 5, visible: true, color: '#5b9bd5' },
    { multiplier: 10, visible: true, color: '#a855f7' },
  ],
  favorites: [],
  symbolOverrides: [],
  minLifetimeSec: DEFAULT_DENSITY_MIN_LIFETIME_SEC,
  distanceLimitPercent: DEFAULT_DENSITY_DISTANCE_PERCENT,
})

export const parseLegacySettings = (raw: unknown): LegacyDensitySettings => {
  const defaults = createDefaultLegacySettings()
  if (!raw || typeof raw !== 'object') return defaults
  const parsed = raw as Record<string, unknown>
  const knownExchanges = parseKnownExchanges(parsed.knownExchanges)
  return {
    selectedExchanges: mergeSelectedExchanges(defaults.selectedExchanges, parsed.selectedExchanges, knownExchanges),
    knownExchanges: [...ALL_DENSITY_EXCHANGE_KEYS],
    minSizes: mergeMinSizes(defaults.minSizes, parsed.minSizes),
    densitiesPerSide: typeof parsed.densitiesPerSide === 'number' && parsed.densitiesPerSide >= 0 ? parsed.densitiesPerSide : defaults.densitiesPerSide,
    baseTier: parseBaseTier(parsed.baseTier, defaults.baseTier),
    tiers: parseTiers(parsed.tiers, defaults.tiers),
    favorites: Array.isArray(parsed.favorites) ? parsed.favorites.filter((f: unknown): f is string => typeof f === 'string') : defaults.favorites,
    symbolOverrides: parseSymbolOverrides(parsed.symbolOverrides),
    minLifetimeSec: typeof parsed.minLifetimeSec === 'number' && Number.isFinite(parsed.minLifetimeSec) && parsed.minLifetimeSec >= 0
      ? Math.round(parsed.minLifetimeSec)
      : defaults.minLifetimeSec,
    distanceLimitPercent: typeof parsed.distanceLimitPercent === 'number' && parsed.distanceLimitPercent > 0 && parsed.distanceLimitPercent <= DENSITY_MAX_DISTANCE_PERCENT
      ? parsed.distanceLimitPercent
      : defaults.distanceLimitPercent,
  }
}

const mergeMinSizes = (defaults: Record<string, number>, saved: unknown): Record<string, number> => {
  if (!saved || typeof saved !== 'object') return { ...defaults }
  const result = { ...defaults }
  for (const key of Object.keys(result)) {
    const val = (saved as Record<string, unknown>)[key]
    if (typeof val === 'number' && val > 0) {
      result[key] = val
    }
  }
  return result
}

const parseBaseTier = (raw: unknown, fallback: DensityBaseTier): DensityBaseTier => {
  if (!raw || typeof raw !== 'object') return { ...fallback }
  const obj = raw as Record<string, unknown>
  return {
    visible: typeof obj.visible === 'boolean' ? obj.visible : fallback.visible,
    color: typeof obj.color === 'string' && /^#[0-9a-fA-F]{6}$/.test(obj.color) ? obj.color : fallback.color,
  }
}

const parseTier = (raw: unknown, fallback: DensityTier): DensityTier => {
  if (!raw || typeof raw !== 'object') return { ...fallback }
  const obj = raw as Record<string, unknown>
  return {
    multiplier: typeof obj.multiplier === 'number' && obj.multiplier >= 1 ? obj.multiplier : fallback.multiplier,
    visible: typeof obj.visible === 'boolean' ? obj.visible : fallback.visible,
    color: typeof obj.color === 'string' && /^#[0-9a-fA-F]{6}$/.test(obj.color) ? obj.color : fallback.color,
  }
}

const parseTiers = (raw: unknown, fallback: [DensityTier, DensityTier]): [DensityTier, DensityTier] => {
  if (!Array.isArray(raw) || raw.length < 2) return [{ ...fallback[0] }, { ...fallback[1] }]
  return [parseTier(raw[0], fallback[0]), parseTier(raw[1], fallback[1])]
}

const parseSymbolOverrides = (raw: unknown): SymbolOverride[] => {
  if (!Array.isArray(raw)) return []
  const result: SymbolOverride[] = []
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue
    const obj = item as Record<string, unknown>
    const legacy = typeof obj.minSize === 'number' && obj.minSize > 0 ? obj.minSize : null
    const spot = typeof obj.minSizeSpot === 'number' && obj.minSizeSpot > 0 ? obj.minSizeSpot : legacy
    const futures = typeof obj.minSizeFutures === 'number' && obj.minSizeFutures > 0 ? obj.minSizeFutures : legacy
    if (
      typeof obj.baseAsset !== 'string' ||
      spot === null ||
      futures === null ||
      typeof obj.visible !== 'boolean' ||
      !Array.isArray(obj.exchanges)
    ) continue
    const t1 = typeof obj.tier1Multiplier === 'number' && obj.tier1Multiplier > 0 ? obj.tier1Multiplier : null
    const t2 = typeof obj.tier2Multiplier === 'number' && obj.tier2Multiplier > 0 ? obj.tier2Multiplier : null
    result.push({
      baseAsset: obj.baseAsset,
      minSizeSpot: spot,
      minSizeFutures: futures,
      visible: obj.visible,
      exchanges: (obj.exchanges as unknown[]).filter((e): e is string => typeof e === 'string'),
      tier1Multiplier: t1,
      tier2Multiplier: t2,
    })
  }
  return result
}
