import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'
import type { Exchange } from '@/shared/api'
import type { DensitySizeClass } from '@/shared/api/types'
import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'
import type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'
import { toExchangeKey } from '@/shared/lib/exchange'
import { DENSITY_SIZE_CLASSES, passesDensityLifetime, type DensitySettings } from '../density/settings'
import { colorDensities } from '../density/chartFilter'
import type { ChartDensityFilter } from '../chartDensityFilters'

export type ScalpingDensityRuleKey = 'appeared' | 'cluster' | 'approach' | 'erosion'

export const SCALPING_DENSITY_RULE_KEYS: readonly ScalpingDensityRuleKey[] = ['appeared', 'cluster', 'approach', 'erosion']

export interface ScalpingDensityRule {
  enabled: boolean
  classes: Record<DensitySizeClass, boolean>
  min_lifetime_sec: number
  max_distance_percent: number
}

export interface ScalpingDensitySettings {
  exchanges: string[]
  rules: Record<ScalpingDensityRuleKey, ScalpingDensityRule>
  min_volume_usd: number
  only_assets: string[]
  ignored_assets: string[]
  sound_enabled: boolean
  sound_id: string
  voice_enabled: boolean
  voice_uri: string
  voice_rate: number
  voice_volume: number
  voice_template: string
}

export const SCALPING_DENSITY_EXCHANGES: readonly Exchange[] = (Object.keys(EXCHANGE_FILTER_MAP) as Exchange[])
  .filter((key) => key !== 'hyperliquid_futures')

export const SCALPING_DENSITY_DISTANCE_OPTIONS: readonly number[] = [0.1, 0.2, 0.3, 0.5, 1, 2, 3, 5]

export const SCALPING_DENSITY_SUBSCRIPTION_MIN_DISTANCE = 1

const STORAGE_KEY = 'ScalpingDensitySettings'

export const passesScalpingDensityChart = (
  item: CandlesChartDensityInput,
  settings: ScalpingDensitySettings,
  nowSec: number,
): boolean => {
  const rule = settings.rules[item.priceFrom !== null ? 'cluster' : 'appeared']
  if (!rule.enabled || !item.sizeClass || !rule.classes[item.sizeClass]) return false
  if ((item.notionalUsd ?? 0) < settings.min_volume_usd) return false
  if (Math.abs(item.distancePercent) > rule.max_distance_percent) return false
  return passesDensityLifetime(item.firstSeenAt, rule.min_lifetime_sec, nowSec)
}

export const buildScalpingDensityChartFilter = (
  exchange: Exchange,
  colors: DensitySettings | null,
): ChartDensityFilter => (items) => {
  const nowSec = Date.now() / 1000
  const own = items.filter((item) =>
    toExchangeKey(item.exchange, item.marketType) === exchange
    && passesScalpingDensityChart(item, state, nowSec))
  return colors ? colorDensities(own, colors) : own
}

const DEFAULT_SOUND_ID = 'sound-11'
const DEFAULT_VOICE_RATE = 1
const DEFAULT_VOICE_VOLUME = 100
const DEFAULT_VOICE_TEMPLATE = '{event} {coin} {side} {volume}'

const classes = (small: boolean, medium: boolean, large: boolean): Record<DensitySizeClass, boolean> =>
  ({ small, medium, large })

const createDefaultRules = (): Record<ScalpingDensityRuleKey, ScalpingDensityRule> => ({
  appeared: { enabled: true, classes: classes(false, true, true), min_lifetime_sec: 5, max_distance_percent: 0.3 },
  cluster: { enabled: true, classes: classes(false, true, true), min_lifetime_sec: 5, max_distance_percent: 0.3 },
  approach: { enabled: true, classes: classes(false, false, true), min_lifetime_sec: 60, max_distance_percent: 0.3 },
  erosion: { enabled: false, classes: classes(false, false, true), min_lifetime_sec: 60, max_distance_percent: 0.3 },
})

const createDefaults = (): ScalpingDensitySettings => ({
  exchanges: [],
  rules: createDefaultRules(),
  min_volume_usd: 0,
  only_assets: [],
  ignored_assets: [],
  sound_enabled: true,
  sound_id: DEFAULT_SOUND_ID,
  voice_enabled: true,
  voice_uri: '',
  voice_rate: DEFAULT_VOICE_RATE,
  voice_volume: DEFAULT_VOICE_VOLUME,
  voice_template: DEFAULT_VOICE_TEMPLATE,
})

const sanitizeExchanges = (raw: unknown): string[] => {
  const out: string[] = []
  const seen = new Set<string>()
  for (const value of Array.isArray(raw) ? raw : []) {
    if (typeof value !== 'string') continue
    if (!SCALPING_DENSITY_EXCHANGES.includes(value as Exchange) || seen.has(value)) continue
    seen.add(value)
    out.push(value)
  }
  return out
}

const sanitizeAssets = (raw: unknown): string[] => {
  if (!Array.isArray(raw)) return []
  const out: string[] = []
  const seen = new Set<string>()
  for (const value of raw) {
    if (typeof value !== 'string') continue
    const upper = value.trim().toUpperCase()
    if (!upper || seen.has(upper)) continue
    seen.add(upper)
    out.push(upper)
  }
  return out
}

const sanitizeNumber = (raw: unknown, fallback: number): number => {
  const value = Number(raw)
  return Number.isFinite(value) && value >= 0 ? value : fallback
}

const sanitizeBool = (raw: unknown, fallback: boolean): boolean =>
  typeof raw === 'boolean' ? raw : fallback

const sanitizeRule = (raw: unknown, fallback: ScalpingDensityRule): ScalpingDensityRule => {
  if (typeof raw !== 'object' || raw === null) return fallback
  const rule = raw as Partial<ScalpingDensityRule>
  const rawClasses = (typeof rule.classes === 'object' && rule.classes !== null ? rule.classes : {}) as Partial<Record<DensitySizeClass, unknown>>
  const nextClasses = { ...fallback.classes }
  for (const sizeClass of DENSITY_SIZE_CLASSES) nextClasses[sizeClass] = sanitizeBool(rawClasses[sizeClass], fallback.classes[sizeClass])
  const distance = sanitizeNumber(rule.max_distance_percent, fallback.max_distance_percent)
  return {
    enabled: sanitizeBool(rule.enabled, fallback.enabled),
    classes: nextClasses,
    min_lifetime_sec: Math.floor(sanitizeNumber(rule.min_lifetime_sec, fallback.min_lifetime_sec)),
    max_distance_percent: distance > 0 ? distance : fallback.max_distance_percent,
  }
}

const sanitizeRules = (raw: unknown): Record<ScalpingDensityRuleKey, ScalpingDensityRule> => {
  const defaults = createDefaultRules()
  const source = (typeof raw === 'object' && raw !== null ? raw : {}) as Partial<Record<ScalpingDensityRuleKey, unknown>>
  return {
    appeared: sanitizeRule(source.appeared, defaults.appeared),
    cluster: sanitizeRule(source.cluster, defaults.cluster),
    approach: sanitizeRule(source.approach, defaults.approach),
    erosion: sanitizeRule(source.erosion, defaults.erosion),
  }
}

const parse = (raw: unknown): ScalpingDensitySettings => {
  const defaults = createDefaults()
  try {
    if (!raw || typeof raw !== 'object') return defaults
    const parsed = raw as Partial<ScalpingDensitySettings>
    return {
      exchanges: sanitizeExchanges(parsed.exchanges),
      rules: sanitizeRules(parsed.rules),
      min_volume_usd: sanitizeNumber(parsed.min_volume_usd, defaults.min_volume_usd),
      only_assets: sanitizeAssets(parsed.only_assets),
      ignored_assets: sanitizeAssets(parsed.ignored_assets),
      sound_enabled: sanitizeBool(parsed.sound_enabled, defaults.sound_enabled),
      sound_id: typeof parsed.sound_id === 'string' ? parsed.sound_id : defaults.sound_id,
      voice_enabled: sanitizeBool(parsed.voice_enabled, defaults.voice_enabled),
      voice_uri: typeof parsed.voice_uri === 'string' ? parsed.voice_uri : defaults.voice_uri,
      voice_rate: sanitizeNumber(parsed.voice_rate, defaults.voice_rate),
      voice_volume: sanitizeNumber(parsed.voice_volume, defaults.voice_volume),
      voice_template: typeof parsed.voice_template === 'string' ? parsed.voice_template : defaults.voice_template,
    }
  } catch {
    return defaults
  }
}

const state = syncedReactive<ScalpingDensitySettings>({ name: 'scalpingDensity', legacyKey: STORAGE_KEY, parse })

const cloneRules = (rules: Record<ScalpingDensityRuleKey, ScalpingDensityRule>): Record<ScalpingDensityRuleKey, ScalpingDensityRule> =>
  sanitizeRules(JSON.parse(JSON.stringify(rules)))

const ignoreAsset = (baseAsset: string): void => {
  const upper = baseAsset.trim().toUpperCase()
  if (!upper || state.ignored_assets.includes(upper)) return
  state.ignored_assets = [...state.ignored_assets, upper]
}

const setSoundEnabled = (value: boolean): void => {
  state.sound_enabled = value
}

const createDraft = (): ScalpingDensitySettings => recordDraftOrigin('scalpingDensity', {
  ...state,
  exchanges: [...state.exchanges],
  rules: cloneRules(state.rules),
  only_assets: [...state.only_assets],
  ignored_assets: [...state.ignored_assets],
})

const commitDraft = (draft: ScalpingDensitySettings): void => commitSectionDraft('scalpingDensity', draft, () => {
  Object.assign(state, {
    ...draft,
    exchanges: sanitizeExchanges(draft.exchanges),
    rules: cloneRules(draft.rules),
    min_volume_usd: sanitizeNumber(draft.min_volume_usd, 0),
    only_assets: sanitizeAssets(draft.only_assets),
    ignored_assets: sanitizeAssets(draft.ignored_assets),
  })
})

const resetDraft = (draft: ScalpingDensitySettings): void => {
  Object.assign(draft, createDefaults())
}

export const useScalpingDensitySettings = () => ({
  settings: state,
  ignoreAsset,
  setSoundEnabled,
  createDraft,
  commitDraft,
  resetDraft,
})
