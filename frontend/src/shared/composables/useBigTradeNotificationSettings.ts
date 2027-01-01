import { reactive } from 'vue'
import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'
import type { ExchangeToggles } from './useImpulseNotificationSettings'

export interface BigTradeNotificationSettings {
  exchanges: ExchangeToggles
  min_notional_usd: number
  min_move_percent: number
  chart_min_notional_usd: number
  chart_min_move_percent: number
  subscribed_assets: string[]
  ignored_assets: string[]
  open_tigertrade: boolean
  open_vataga: boolean
  tigertrade_link_group: string
  open_cooldown_sec: number
}

const STORAGE_KEY = 'BigTradeNotificationSettings'

const EXCHANGES = ['binance_futures', 'bybit_linear', 'okx_swap', 'binance_spot', 'bybit_spot', 'okx_spot', 'gate_futures', 'gate_spot', 'aster_futures', 'aster_spot', 'bitget_futures', 'bitget_spot', 'kucoin_futures', 'kucoin_spot', 'hyperliquid_futures'] as const

export const BIG_TRADE_MIN_NOTIONAL_USD = 2_500

const DEFAULT_MIN_NOTIONAL_USD = 100_000
const DEFAULT_MIN_MOVE_PERCENT = 0
const DEFAULT_CHART_MIN_NOTIONAL_USD = 25_000
const DEFAULT_CHART_MIN_MOVE_PERCENT = 0
const DEFAULT_OPEN_COOLDOWN_SEC = 10
const DEFAULT_TIGERTRADE_LINK_GROUP = '0'

const createDefaults = (): BigTradeNotificationSettings => ({
  exchanges: { binance_futures: false, bybit_linear: false, okx_swap: false, binance_spot: false, bybit_spot: false, okx_spot: false, gate_futures: false, gate_spot: false, aster_futures: false, aster_spot: false, bitget_futures: false, bitget_spot: false, kucoin_futures: false, kucoin_spot: false, hyperliquid_futures: false },
  min_notional_usd: DEFAULT_MIN_NOTIONAL_USD,
  min_move_percent: DEFAULT_MIN_MOVE_PERCENT,
  chart_min_notional_usd: DEFAULT_CHART_MIN_NOTIONAL_USD,
  chart_min_move_percent: DEFAULT_CHART_MIN_MOVE_PERCENT,
  subscribed_assets: [],
  ignored_assets: [],
  open_tigertrade: false,
  open_vataga: false,
  tigertrade_link_group: DEFAULT_TIGERTRADE_LINK_GROUP,
  open_cooldown_sec: DEFAULT_OPEN_COOLDOWN_SEC,
})

const clone = (src: BigTradeNotificationSettings): BigTradeNotificationSettings => ({
  exchanges: { ...src.exchanges },
  min_notional_usd: src.min_notional_usd,
  min_move_percent: src.min_move_percent,
  chart_min_notional_usd: src.chart_min_notional_usd,
  chart_min_move_percent: src.chart_min_move_percent,
  subscribed_assets: [...src.subscribed_assets],
  ignored_assets: [...src.ignored_assets],
  open_tigertrade: src.open_tigertrade,
  open_vataga: src.open_vataga,
  tigertrade_link_group: src.tigertrade_link_group,
  open_cooldown_sec: src.open_cooldown_sec,
})

const sanitizeAssets = (raw: unknown): string[] => {
  if (!Array.isArray(raw)) return []
  const out: string[] = []
  const seen = new Set<string>()
  for (const v of raw) {
    if (typeof v !== 'string') continue
    const upper = v.trim().toUpperCase()
    if (!upper || seen.has(upper)) continue
    seen.add(upper)
    out.push(upper)
  }
  return out
}

const positiveNumber = (value: unknown, fallback: number): number => {
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback
}

const notionalFloor = (value: unknown, fallback: number): number =>
  Math.max(BIG_TRADE_MIN_NOTIONAL_USD, Math.floor(positiveNumber(value, fallback)))

const parse = (raw: unknown): BigTradeNotificationSettings => {
  try {
    if (!raw || typeof raw !== 'object') return createDefaults()
    const parsed = raw as Partial<BigTradeNotificationSettings>
    const defaults = createDefaults()
    const exchanges = { ...defaults.exchanges }
    if (parsed.exchanges && typeof parsed.exchanges === 'object') {
      for (const ex of EXCHANGES) {
        if (typeof parsed.exchanges[ex] === 'boolean') exchanges[ex] = parsed.exchanges[ex]
      }
    }
    return {
      exchanges,
      min_notional_usd: notionalFloor(parsed.min_notional_usd, defaults.min_notional_usd),
      min_move_percent: positiveNumber(parsed.min_move_percent, defaults.min_move_percent),
      chart_min_notional_usd: notionalFloor(parsed.chart_min_notional_usd, defaults.chart_min_notional_usd),
      chart_min_move_percent: positiveNumber(parsed.chart_min_move_percent, defaults.chart_min_move_percent),
      subscribed_assets: sanitizeAssets(parsed.subscribed_assets),
      ignored_assets: sanitizeAssets(parsed.ignored_assets),
      open_tigertrade: typeof parsed.open_tigertrade === 'boolean' ? parsed.open_tigertrade : defaults.open_tigertrade,
      open_vataga: typeof parsed.open_vataga === 'boolean' ? parsed.open_vataga : defaults.open_vataga,
      tigertrade_link_group: typeof parsed.tigertrade_link_group === 'string'
        ? parsed.tigertrade_link_group
        : defaults.tigertrade_link_group,
      open_cooldown_sec: Math.floor(positiveNumber(parsed.open_cooldown_sec, defaults.open_cooldown_sec)),
    }
  } catch {
    return createDefaults()
  }
}

const state = syncedReactive<BigTradeNotificationSettings>({ name: 'bigTradeNotifications', legacyKey: STORAGE_KEY, parse })

const createDraft = (): BigTradeNotificationSettings => recordDraftOrigin('bigTradeNotifications', reactive(clone(state)))

const commitDraft = (draft: BigTradeNotificationSettings): void => commitSectionDraft('bigTradeNotifications', draft, () => {
  for (const ex of EXCHANGES) {
    state.exchanges[ex] = draft.exchanges[ex]
  }
  state.min_notional_usd = Math.max(BIG_TRADE_MIN_NOTIONAL_USD, draft.min_notional_usd)
  state.min_move_percent = draft.min_move_percent
  state.chart_min_notional_usd = Math.max(BIG_TRADE_MIN_NOTIONAL_USD, draft.chart_min_notional_usd)
  state.chart_min_move_percent = draft.chart_min_move_percent
  state.subscribed_assets = sanitizeAssets(draft.subscribed_assets)
  state.ignored_assets = sanitizeAssets(draft.ignored_assets)
  state.open_tigertrade = draft.open_tigertrade
  state.open_vataga = draft.open_vataga
  state.tigertrade_link_group = draft.tigertrade_link_group
  state.open_cooldown_sec = draft.open_cooldown_sec
})

export const useBigTradeNotificationSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
