import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'
import { useEventMergeSettings, type EventMergeSettings } from '@/shared/composables/useEventMergeSettings'
import { BIG_TRADE_MIN_NOTIONAL_USD } from '@/shared/composables/useBigTradeNotificationSettings'
import { readMergeSettings } from '../eventFeedConfig'

export type ScalpingImpulseKind = 'sec1' | 'min1' | 'min5' | 'bigtrade'

export interface ScalpingImpulseExchanges {
  binance_futures: boolean
  bybit_linear: boolean
  okx_swap: boolean
  binance_spot: boolean
  bybit_spot: boolean
  okx_spot: boolean
  gate_futures: boolean
  gate_spot: boolean
  aster_futures: boolean
  aster_spot: boolean
  bitget_futures: boolean
  bitget_spot: boolean
  kucoin_futures: boolean
  kucoin_spot: boolean
  hyperliquid_futures: boolean
}

export interface ScalpingImpulseAutoOpen {
  sec1: boolean
  min1: boolean
  min5: boolean
  bigtrade: boolean
}

export interface ScalpingImpulseSettings {
  sec1_enabled: boolean
  sec1_min_percent: number
  sec1_min_volume_usd: number
  sec1_min_buy_volume_usd: number
  sec1_min_sell_volume_usd: number
  sec1_min_trades: number
  min1_enabled: boolean
  min1_min_percent: number
  min5_enabled: boolean
  min5_min_percent: number
  bigtrade_enabled: boolean
  bigtrade_min_percent: number
  bigtrade_min_volume_usd_futures: number
  bigtrade_min_volume_usd_spot: number
  exchanges: ScalpingImpulseExchanges
  only_assets: string[]
  ignored_assets: string[]
  merge: EventMergeSettings
  sound_enabled: boolean
  sound_id: string
  voice_enabled: boolean
  voice_uri: string
  voice_rate: number
  voice_volume: number
  voice_template: string
  auto_open: ScalpingImpulseAutoOpen
  open_tigertrade: boolean
  open_vataga: boolean
  tigertrade_link_group: string
  open_cooldown_sec: number
}

const STORAGE_KEY = 'ScalpingImpulseSettings'

const EXCHANGES = ['binance_futures', 'bybit_linear', 'okx_swap', 'binance_spot', 'bybit_spot', 'okx_spot', 'gate_futures', 'gate_spot', 'aster_futures', 'aster_spot', 'bitget_futures', 'bitget_spot', 'kucoin_futures', 'kucoin_spot', 'hyperliquid_futures'] as const

const AUTO_OPEN_KINDS = ['sec1', 'min1', 'min5', 'bigtrade'] as const

const DEFAULT_SEC1_MIN_PERCENT = 3
const DEFAULT_MIN1_MIN_PERCENT = 5
const DEFAULT_MIN5_MIN_PERCENT = 10
const DEFAULT_BIGTRADE_MIN_PERCENT = 2
const DEFAULT_SEC1_MIN_VOLUME_USD = 0
const DEFAULT_BIGTRADE_MIN_VOLUME_USD = BIG_TRADE_MIN_NOTIONAL_USD
const DEFAULT_SOUND_ID = 'sound-5'
const DEFAULT_VOICE_RATE = 1
const DEFAULT_VOICE_VOLUME = 100
const DEFAULT_VOICE_TEMPLATE = '{coin} {exchange} {percent} {direction}'
const DEFAULT_TIGERTRADE_LINK_GROUP = '0'
const DEFAULT_OPEN_COOLDOWN_SEC = 10

const createDefaults = (): ScalpingImpulseSettings => ({
  sec1_enabled: true,
  sec1_min_percent: DEFAULT_SEC1_MIN_PERCENT,
  sec1_min_volume_usd: DEFAULT_SEC1_MIN_VOLUME_USD,
  sec1_min_buy_volume_usd: 0,
  sec1_min_sell_volume_usd: 0,
  sec1_min_trades: 0,
  min1_enabled: true,
  min1_min_percent: DEFAULT_MIN1_MIN_PERCENT,
  min5_enabled: true,
  min5_min_percent: DEFAULT_MIN5_MIN_PERCENT,
  bigtrade_enabled: true,
  bigtrade_min_percent: DEFAULT_BIGTRADE_MIN_PERCENT,
  bigtrade_min_volume_usd_futures: DEFAULT_BIGTRADE_MIN_VOLUME_USD,
  bigtrade_min_volume_usd_spot: DEFAULT_BIGTRADE_MIN_VOLUME_USD,
  exchanges: { binance_futures: true, bybit_linear: true, okx_swap: true, binance_spot: true, bybit_spot: true, okx_spot: true, gate_futures: true, gate_spot: true, aster_futures: true, aster_spot: true, bitget_futures: true, bitget_spot: true, kucoin_futures: true, kucoin_spot: true, hyperliquid_futures: true },
  only_assets: [],
  ignored_assets: [],
  merge: { ...useEventMergeSettings().settings },
  sound_enabled: true,
  sound_id: DEFAULT_SOUND_ID,
  voice_enabled: true,
  voice_uri: '',
  voice_rate: DEFAULT_VOICE_RATE,
  voice_volume: DEFAULT_VOICE_VOLUME,
  voice_template: DEFAULT_VOICE_TEMPLATE,
  auto_open: { sec1: false, min1: false, min5: false, bigtrade: false },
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

const parse = (raw: unknown): ScalpingImpulseSettings => {
  const defaults = createDefaults()
  try {
    if (!raw || typeof raw !== 'object') return defaults
    const parsed = raw as Partial<ScalpingImpulseSettings>
    const exchanges = { ...defaults.exchanges }
    if (parsed.exchanges && typeof parsed.exchanges === 'object') {
      for (const key of EXCHANGES) {
        exchanges[key] = sanitizeBool(parsed.exchanges[key], defaults.exchanges[key])
      }
    }
    const autoOpen = { ...defaults.auto_open }
    if (parsed.auto_open && typeof parsed.auto_open === 'object') {
      for (const key of AUTO_OPEN_KINDS) {
        autoOpen[key] = sanitizeBool(parsed.auto_open[key], defaults.auto_open[key])
      }
    }
    return {
      sec1_enabled: sanitizeBool(parsed.sec1_enabled, defaults.sec1_enabled),
      sec1_min_percent: sanitizeNumber(parsed.sec1_min_percent, defaults.sec1_min_percent),
      sec1_min_volume_usd: sanitizeNumber(parsed.sec1_min_volume_usd, defaults.sec1_min_volume_usd),
      sec1_min_buy_volume_usd: sanitizeNumber(parsed.sec1_min_buy_volume_usd, defaults.sec1_min_buy_volume_usd),
      sec1_min_sell_volume_usd: sanitizeNumber(parsed.sec1_min_sell_volume_usd, defaults.sec1_min_sell_volume_usd),
      sec1_min_trades: Math.floor(sanitizeNumber(parsed.sec1_min_trades, defaults.sec1_min_trades)),
      min1_enabled: sanitizeBool(parsed.min1_enabled, defaults.min1_enabled),
      min1_min_percent: sanitizeNumber(parsed.min1_min_percent, defaults.min1_min_percent),
      min5_enabled: sanitizeBool(parsed.min5_enabled, defaults.min5_enabled),
      min5_min_percent: sanitizeNumber(parsed.min5_min_percent, defaults.min5_min_percent),
      bigtrade_enabled: sanitizeBool(parsed.bigtrade_enabled, defaults.bigtrade_enabled),
      bigtrade_min_percent: sanitizeNumber(parsed.bigtrade_min_percent, defaults.bigtrade_min_percent),
      bigtrade_min_volume_usd_futures: Math.max(
        BIG_TRADE_MIN_NOTIONAL_USD,
        sanitizeNumber(
          parsed.bigtrade_min_volume_usd_futures ?? (parsed as { bigtrade_min_volume_usd?: unknown }).bigtrade_min_volume_usd,
          defaults.bigtrade_min_volume_usd_futures,
        ),
      ),
      bigtrade_min_volume_usd_spot: Math.max(
        BIG_TRADE_MIN_NOTIONAL_USD,
        sanitizeNumber(
          parsed.bigtrade_min_volume_usd_spot ?? (parsed as { bigtrade_min_volume_usd?: unknown }).bigtrade_min_volume_usd,
          defaults.bigtrade_min_volume_usd_spot,
        ),
      ),
      exchanges,
      only_assets: sanitizeAssets(parsed.only_assets),
      ignored_assets: sanitizeAssets(parsed.ignored_assets),
      merge: readMergeSettings({
        mergeEnabled: parsed.merge?.enabled,
        mergeWindowSec: parsed.merge?.window_sec,
        mergePrimaryExchange: parsed.merge?.primary_exchange,
      }, defaults.merge),
      sound_enabled: sanitizeBool(parsed.sound_enabled, defaults.sound_enabled),
      sound_id: typeof parsed.sound_id === 'string' ? parsed.sound_id : defaults.sound_id,
      voice_enabled: sanitizeBool(parsed.voice_enabled, defaults.voice_enabled),
      voice_uri: typeof parsed.voice_uri === 'string' ? parsed.voice_uri : defaults.voice_uri,
      voice_rate: sanitizeNumber(parsed.voice_rate, defaults.voice_rate),
      voice_volume: sanitizeNumber(parsed.voice_volume, defaults.voice_volume),
      voice_template: typeof parsed.voice_template === 'string' ? parsed.voice_template : defaults.voice_template,
      auto_open: autoOpen,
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

const state = syncedReactive<ScalpingImpulseSettings>({ name: 'scalpingImpulse', legacyKey: STORAGE_KEY, parse })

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

const createDraft = (): ScalpingImpulseSettings => recordDraftOrigin('scalpingImpulse', {
  ...state,
  exchanges: { ...state.exchanges },
  only_assets: [...state.only_assets],
  ignored_assets: [...state.ignored_assets],
  merge: { ...state.merge },
  auto_open: { ...state.auto_open },
})

const commitDraft = (draft: ScalpingImpulseSettings): void => commitSectionDraft('scalpingImpulse', draft, () => {
  Object.assign(state, {
    ...draft,
    exchanges: { ...draft.exchanges },
    only_assets: sanitizeAssets(draft.only_assets),
    ignored_assets: sanitizeAssets(draft.ignored_assets),
    merge: { ...draft.merge },
    auto_open: { ...draft.auto_open },
  })
})

const resetDraft = (draft: ScalpingImpulseSettings): void => {
  Object.assign(draft, createDefaults())
}

export const useScalpingImpulseSettings = () => ({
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
