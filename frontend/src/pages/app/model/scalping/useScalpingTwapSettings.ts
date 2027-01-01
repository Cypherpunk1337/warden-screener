import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'

export type ScalpingTwapSort = 'recent' | 'volume'

export interface ScalpingTwapSettings {
  min_notional_usd: number
  max_minutes: number
  sort: ScalpingTwapSort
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

const STORAGE_KEY = 'ScalpingTwapSettings'

const DEFAULT_MIN_NOTIONAL_USD = 200000
const DEFAULT_MAX_MINUTES = 60
const DEFAULT_SORT: ScalpingTwapSort = 'recent'
const DEFAULT_SOUND_ID = 'sound-5'
const DEFAULT_VOICE_RATE = 1
const DEFAULT_VOICE_VOLUME = 100
const DEFAULT_VOICE_TEMPLATE = 'ТВАП {coin} {side} {volume}'
const DEFAULT_TIGERTRADE_LINK_GROUP = '0'
const DEFAULT_OPEN_COOLDOWN_SEC = 10

const createDefaults = (): ScalpingTwapSettings => ({
  min_notional_usd: DEFAULT_MIN_NOTIONAL_USD,
  max_minutes: DEFAULT_MAX_MINUTES,
  sort: DEFAULT_SORT,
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

const parse = (raw: unknown): ScalpingTwapSettings => {
  const defaults = createDefaults()
  try {
    if (!raw || typeof raw !== 'object') return defaults
    const parsed = raw as Partial<ScalpingTwapSettings>
    return {
      min_notional_usd: sanitizeNumber(parsed.min_notional_usd, defaults.min_notional_usd),
      max_minutes: Math.floor(sanitizeNumber(parsed.max_minutes, defaults.max_minutes)),
      sort: parsed.sort === 'volume' ? 'volume' : defaults.sort,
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

const state = syncedReactive<ScalpingTwapSettings>({ name: 'scalpingTwap', legacyKey: STORAGE_KEY, parse })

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

const setIgnoredAssets = (assets: string[]): void => {
  state.ignored_assets = sanitizeAssets(assets)
}

const reset = (): void => {
  Object.assign(state, createDefaults())
}

const createDraft = (): ScalpingTwapSettings => recordDraftOrigin('scalpingTwap', {
  ...state,
  ignored_assets: [...state.ignored_assets],
})

const commitDraft = (draft: ScalpingTwapSettings): void => commitSectionDraft('scalpingTwap', draft, () => {
  Object.assign(state, {
    ...draft,
    ignored_assets: sanitizeAssets(draft.ignored_assets),
  })
})

const resetDraft = (draft: ScalpingTwapSettings): void => {
  Object.assign(draft, createDefaults())
}

export const useScalpingTwapSettings = () => ({
  settings: state,
  ignoreAsset,
  unignoreAsset,
  setSoundEnabled,
  setIgnoredAssets,
  reset,
  createDraft,
  commitDraft,
  resetDraft,
})
