import type { DensityMode, LegacyDensityOverride, LegacyDensityPreferences, V2DensityPreferences } from '@/shared/api/types'
import { syncedReactive } from '@/shared/settings'

export interface DensitiesSettings {
  mode: DensityMode
  legacy: LegacyDensityPreferences | null
  v2: V2DensityPreferences | null
}

type RawRecord = Record<string, unknown>

const asRecord = (raw: unknown): RawRecord | null =>
  typeof raw === 'object' && raw !== null && !Array.isArray(raw) ? (raw as RawRecord) : null

const bool = (value: unknown, fallback: boolean): boolean => (typeof value === 'boolean' ? value : fallback)

const num = (value: unknown, fallback: number): number =>
  typeof value === 'number' && Number.isFinite(value) ? value : fallback

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []

const stringMap = (value: unknown): Record<string, string> => {
  const out: Record<string, string> = {}
  const record = asRecord(value)
  if (!record) return out
  for (const [key, item] of Object.entries(record)) {
    if (typeof item === 'string') out[key] = item
  }
  return out
}

const numberMap = (value: unknown): Record<string, number> => {
  const out: Record<string, number> = {}
  const record = asRecord(value)
  if (!record) return out
  for (const [key, item] of Object.entries(record)) {
    if (typeof item === 'number' && Number.isFinite(item)) out[key] = item
  }
  return out
}

const optionalNumber = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? value : null

const parseOverrides = (value: unknown): LegacyDensityOverride[] => {
  if (!Array.isArray(value)) return []
  const out: LegacyDensityOverride[] = []
  for (const item of value) {
    const o = asRecord(item)
    if (!o || typeof o.base_asset !== 'string' || !o.base_asset) continue
    out.push({
      base_asset: o.base_asset,
      visible: bool(o.visible, true),
      min_size_spot: num(o.min_size_spot, 0),
      min_size_futures: num(o.min_size_futures, 0),
      exchanges: strings(o.exchanges),
      tier_1_multiplier: optionalNumber(o.tier_1_multiplier),
      tier_2_multiplier: optionalNumber(o.tier_2_multiplier),
    })
  }
  return out
}

export const parseLegacyPreferences = (raw: unknown): LegacyDensityPreferences | null => {
  const r = asRecord(raw)
  if (!r) return null
  return {
    tg_enabled: bool(r.tg_enabled, false),
    base_tier_tg_enabled: bool(r.base_tier_tg_enabled, false),
    tier_1_tg_enabled: bool(r.tier_1_tg_enabled, false),
    tier_2_tg_enabled: bool(r.tier_2_tg_enabled, false),
    approach_tg_enabled: bool(r.approach_tg_enabled, false),
    erosion_tg_enabled: bool(r.erosion_tg_enabled, false),
    base_tier_visible: bool(r.base_tier_visible, true),
    tier_1_visible: bool(r.tier_1_visible, true),
    tier_2_visible: bool(r.tier_2_visible, true),
    tier_1_multiplier: num(r.tier_1_multiplier, 0),
    tier_2_multiplier: num(r.tier_2_multiplier, 0),
    selected_exchanges: strings(r.selected_exchanges),
    min_sizes: numberMap(r.min_sizes),
    overrides: parseOverrides(r.overrides),
    distance_limit_percent: num(r.distance_limit_percent, 0),
    min_lifetime_seconds: num(r.min_lifetime_seconds, -1),
    colors: stringMap(r.colors),
    densities_per_side: num(r.densities_per_side, -1),
  }
}

export const parseV2Preferences = (raw: unknown): V2DensityPreferences | null => {
  const r = asRecord(raw)
  if (!r) return null
  return {
    tg_enabled: bool(r.tg_enabled, false),
    small_tg_enabled: bool(r.small_tg_enabled, false),
    medium_tg_enabled: bool(r.medium_tg_enabled, false),
    large_tg_enabled: bool(r.large_tg_enabled, false),
    approach_tg_enabled: bool(r.approach_tg_enabled, false),
    erosion_tg_enabled: bool(r.erosion_tg_enabled, false),
    small_visible: bool(r.small_visible, true),
    medium_visible: bool(r.medium_visible, true),
    large_visible: bool(r.large_visible, true),
    selected_exchanges: strings(r.selected_exchanges),
    hidden_assets: strings(r.hidden_assets),
    min_size: num(r.min_size, 0),
    distance_limit_percent: num(r.distance_limit_percent, 0),
    min_lifetime_seconds: num(r.min_lifetime_seconds, 0),
    colors: stringMap(r.colors),
    densities_per_side: num(r.densities_per_side, -1),
  }
}

const parseDensitiesSettings = (raw: unknown): DensitiesSettings => {
  const r = asRecord(raw) ?? {}
  return {
    mode: r.mode === 'v2' ? 'v2' : 'legacy',
    legacy: parseLegacyPreferences(r.legacy),
    v2: parseV2Preferences(r.v2),
  }
}

export const densitiesSettings = syncedReactive<DensitiesSettings>({
  name: 'densities',
  typed: true,
  parse: parseDensitiesSettings,
})
