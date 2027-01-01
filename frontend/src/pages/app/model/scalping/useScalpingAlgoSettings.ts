import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'
import { EXCHANGE_FILTER_MAP } from '@/shared/lib/exchange'
import type { Exchange } from '@/shared/api'

export interface ScalpingAlgoSettings {
  exchanges: string[]
  pattern_p_enabled: boolean
  pattern_g_enabled: boolean
  pattern_s_enabled: boolean
  min_notional_usd_futures: number
  min_notional_usd_spot: number
  min_prints: number
  min_interval_sec: number
  max_interval_sec: number
  sides: 'all' | 'buy' | 'sell'
  only_assets: string[]
  ignored_assets: string[]
  sound_enabled: boolean
  sound_id: string
  voice_enabled: boolean
  voice_uri: string
  voice_rate: number
  voice_volume: number
  voice_template: string
  open_tigertrade: boolean
  open_vataga: boolean
  tigertrade_link_group: string
  open_cooldown_sec: number
}

const STORAGE_KEY = 'ScalpingAlgoSettings'

const DEFAULT_MIN_NOTIONAL_USD_FUTURES = 5000
const DEFAULT_MIN_NOTIONAL_USD_SPOT = 2000
export const MIN_SERIES_PRINTS = 5
export const MIN_PRINT_NOTIONAL_USD = 500
export const MIN_SERIES_INTERVAL_SEC = 0.5
export const MAX_SERIES_INTERVAL_SEC = 30

const clampInterval = (value: number): number =>
  Math.min(MAX_SERIES_INTERVAL_SEC, Math.max(MIN_SERIES_INTERVAL_SEC, value))

const DEFAULT_MIN_PRINTS = MIN_SERIES_PRINTS
const DEFAULT_MIN_INTERVAL_SEC = MIN_SERIES_INTERVAL_SEC
const DEFAULT_MAX_INTERVAL_SEC = MAX_SERIES_INTERVAL_SEC
const DEFAULT_SOUND_ID = 'sound-5'
const DEFAULT_VOICE_RATE = 1
const DEFAULT_VOICE_VOLUME = 100
const DEFAULT_VOICE_TEMPLATE = '{algo} {coin} {volume}'
const DEFAULT_TIGERTRADE_LINK_GROUP = '0'
const DEFAULT_OPEN_COOLDOWN_SEC = 10

const createDefaults = (): ScalpingAlgoSettings => ({
  exchanges: [],
  pattern_p_enabled: true,
  pattern_g_enabled: true,
  pattern_s_enabled: false,
  min_notional_usd_futures: DEFAULT_MIN_NOTIONAL_USD_FUTURES,
  min_notional_usd_spot: DEFAULT_MIN_NOTIONAL_USD_SPOT,
  min_prints: DEFAULT_MIN_PRINTS,
  min_interval_sec: DEFAULT_MIN_INTERVAL_SEC,
  max_interval_sec: DEFAULT_MAX_INTERVAL_SEC,
  sides: 'all',
  only_assets: [],
  ignored_assets: [],
  sound_enabled: true,
  sound_id: DEFAULT_SOUND_ID,
  voice_enabled: true,
  voice_uri: '',
  voice_rate: DEFAULT_VOICE_RATE,
  voice_volume: DEFAULT_VOICE_VOLUME,
  voice_template: DEFAULT_VOICE_TEMPLATE,
  open_tigertrade: false,
  open_vataga: false,
  tigertrade_link_group: DEFAULT_TIGERTRADE_LINK_GROUP,
  open_cooldown_sec: DEFAULT_OPEN_COOLDOWN_SEC,
})

const LEGACY_EXCHANGE_KEYS: Record<string, Exchange> = {
  bybit_linear: 'bybit_futures',
}

const sanitizeExchanges = (raw: unknown): string[] => {
  const out: string[] = []
  const seen = new Set<string>()
  for (const value of Array.isArray(raw) ? raw : []) {
    if (typeof value !== 'string') continue
    const key = LEGACY_EXCHANGE_KEYS[value] ?? value
    if (!(key in EXCHANGE_FILTER_MAP) || seen.has(key)) continue
    seen.add(key)
    out.push(key)
  }
  return out
}

const sanitizeStrings = (raw: unknown): string[] => {
  if (!Array.isArray(raw)) return []
  const out: string[] = []
  const seen = new Set<string>()
  for (const value of raw) {
    if (typeof value !== 'string') continue
    const trimmed = value.trim()
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    out.push(trimmed)
  }
  return out
}

const sanitizeAssets = (raw: unknown): string[] =>
  sanitizeStrings(raw).map((value) => value.toUpperCase())

const sanitizeNumber = (raw: unknown, fallback: number): number => {
  const value = Number(raw)
  return Number.isFinite(value) && value >= 0 ? value : fallback
}

const sanitizeBool = (raw: unknown, fallback: boolean): boolean =>
  typeof raw === 'boolean' ? raw : fallback

const parse = (raw: unknown): ScalpingAlgoSettings => {
  const defaults = createDefaults()
  try {
    if (!raw || typeof raw !== 'object') return defaults
    const parsed = raw as Partial<ScalpingAlgoSettings>
    const legacy = parsed as { min_notional_usd?: unknown }
    return {
      exchanges: sanitizeExchanges(parsed.exchanges),
      pattern_p_enabled: sanitizeBool(parsed.pattern_p_enabled, defaults.pattern_p_enabled),
      pattern_g_enabled: sanitizeBool(parsed.pattern_g_enabled, defaults.pattern_g_enabled),
      pattern_s_enabled: sanitizeBool(parsed.pattern_s_enabled, defaults.pattern_s_enabled),
      min_notional_usd_futures: Math.max(
        MIN_PRINT_NOTIONAL_USD,
        sanitizeNumber(parsed.min_notional_usd_futures ?? legacy.min_notional_usd, defaults.min_notional_usd_futures),
      ),
      min_notional_usd_spot: Math.max(
        MIN_PRINT_NOTIONAL_USD,
        sanitizeNumber(parsed.min_notional_usd_spot ?? legacy.min_notional_usd, defaults.min_notional_usd_spot),
      ),
      min_prints: Math.max(MIN_SERIES_PRINTS, Math.floor(sanitizeNumber(parsed.min_prints, defaults.min_prints))),
      min_interval_sec: clampInterval(sanitizeNumber(parsed.min_interval_sec, defaults.min_interval_sec)),
      max_interval_sec: clampInterval(sanitizeNumber(parsed.max_interval_sec, defaults.max_interval_sec)),
      sides: parsed.sides === 'buy' || parsed.sides === 'sell' ? parsed.sides : defaults.sides,
      only_assets: sanitizeAssets(parsed.only_assets),
      ignored_assets: sanitizeAssets(parsed.ignored_assets),
      sound_enabled: sanitizeBool(parsed.sound_enabled, defaults.sound_enabled),
      sound_id: typeof parsed.sound_id === 'string' ? parsed.sound_id : defaults.sound_id,
      voice_enabled: sanitizeBool(parsed.voice_enabled, defaults.voice_enabled),
      voice_uri: typeof parsed.voice_uri === 'string' ? parsed.voice_uri : defaults.voice_uri,
      voice_rate: sanitizeNumber(parsed.voice_rate, defaults.voice_rate),
      voice_volume: sanitizeNumber(parsed.voice_volume, defaults.voice_volume),
      voice_template: typeof parsed.voice_template === 'string' ? parsed.voice_template : defaults.voice_template,
      open_tigertrade: sanitizeBool(parsed.open_tigertrade, defaults.open_tigertrade),
      open_vataga: sanitizeBool(parsed.open_vataga, defaults.open_vataga),
      tigertrade_link_group: typeof parsed.tigertrade_link_group === 'string'
        ? parsed.tigertrade_link_group
        : defaults.tigertrade_link_group,
      open_cooldown_sec: Math.floor(sanitizeNumber(parsed.open_cooldown_sec, defaults.open_cooldown_sec)),
    }
  } catch {
    return defaults
  }
}

const state = syncedReactive<ScalpingAlgoSettings>({ name: 'scalpingAlgo', legacyKey: STORAGE_KEY, parse })

const ignoreAsset = (baseAsset: string): void => {
  const upper = baseAsset.trim().toUpperCase()
  if (!upper || state.ignored_assets.includes(upper)) return
  state.ignored_assets = [...state.ignored_assets, upper]
}

const unignoreAsset = (baseAsset: string): void => {
  const upper = baseAsset.trim().toUpperCase()
  state.ignored_assets = state.ignored_assets.filter((asset) => asset !== upper)
}

const setSoundEnabled = (value: boolean): void => {
  state.sound_enabled = value
}

const reset = (): void => {
  Object.assign(state, createDefaults())
}

const createDraft = (): ScalpingAlgoSettings => recordDraftOrigin('scalpingAlgo', {
  ...state,
  exchanges: [...state.exchanges],
  only_assets: [...state.only_assets],
  ignored_assets: [...state.ignored_assets],
})

const commitDraft = (draft: ScalpingAlgoSettings): void => commitSectionDraft('scalpingAlgo', draft, () => {
  Object.assign(state, {
    ...draft,
    min_prints: Math.max(MIN_SERIES_PRINTS, Math.floor(draft.min_prints)),
    min_notional_usd_futures: Math.max(MIN_PRINT_NOTIONAL_USD, draft.min_notional_usd_futures),
    min_notional_usd_spot: Math.max(MIN_PRINT_NOTIONAL_USD, draft.min_notional_usd_spot),
    min_interval_sec: clampInterval(draft.min_interval_sec),
    max_interval_sec: clampInterval(draft.max_interval_sec),
    exchanges: sanitizeExchanges(draft.exchanges),
    only_assets: sanitizeAssets(draft.only_assets),
    ignored_assets: sanitizeAssets(draft.ignored_assets),
  })
})

const resetDraft = (draft: ScalpingAlgoSettings): void => {
  Object.assign(draft, createDefaults())
}

export const useScalpingAlgoSettings = () => ({
  settings: state,
  ignoreAsset,
  unignoreAsset,
  setSoundEnabled,
  reset,
  createDraft,
  commitDraft,
  resetDraft,
})
