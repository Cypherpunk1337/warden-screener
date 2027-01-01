import { reactive } from 'vue'
import { commitSectionDraft, type Json, recordDraftOrigin, syncedReactive, toJson } from '@/shared/settings'

export interface ExchangeToggles {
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

export interface ImpulseNotificationSettings {
  aggtrade_open_tigertrade: boolean
  aggtrade_open_vataga: boolean
  aggtrade_tigertrade_link_group: string
  aggtrade_open_cooldown_sec: number
}

const IMPULSE_LEGACY_KEYS = [
  'aggtrade',
  'kline_1m',
  'kline_5m',
  'aggtrade_min_volume_usd',
  'aggtrade_min_percent',
  'aggtrade_subscribed_assets',
  'aggtrade_ignored_assets',
  'aggtrade_min_buy_volume_usd',
  'aggtrade_min_sell_volume_usd',
  'aggtrade_min_trades',
] as const

export type ImpulseLegacyFields = Partial<Record<typeof IMPULSE_LEGACY_KEYS[number], Json>>

type StoredImpulseSettings = ImpulseNotificationSettings & ImpulseLegacyFields

const STORAGE_KEY = 'ImpulseNotificationSettings'

const DEFAULT_AGGTRADE_OPEN_COOLDOWN_SEC = 10
const DEFAULT_TIGERTRADE_LINK_GROUP = '0'

const createDefaults = (): ImpulseNotificationSettings => ({
  aggtrade_open_tigertrade: false,
  aggtrade_open_vataga: false,
  aggtrade_tigertrade_link_group: DEFAULT_TIGERTRADE_LINK_GROUP,
  aggtrade_open_cooldown_sec: DEFAULT_AGGTRADE_OPEN_COOLDOWN_SEC,
})

const clone = (src: ImpulseNotificationSettings): ImpulseNotificationSettings => ({ ...src })

const pickLegacy = (raw: Record<string, unknown>): ImpulseLegacyFields => {
  const out: ImpulseLegacyFields = {}
  for (const key of IMPULSE_LEGACY_KEYS) {
    if (key in raw) out[key] = toJson(raw[key])
  }
  return out
}

const parse = (raw: unknown): StoredImpulseSettings => {
  const defaults = createDefaults()
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return defaults
  const parsed = raw as Partial<Record<keyof ImpulseNotificationSettings, unknown>>
  const rawCooldown = Number(parsed.aggtrade_open_cooldown_sec)
  return {
    ...pickLegacy(raw as Record<string, unknown>),
    aggtrade_open_tigertrade: typeof parsed.aggtrade_open_tigertrade === 'boolean'
      ? parsed.aggtrade_open_tigertrade
      : defaults.aggtrade_open_tigertrade,
    aggtrade_open_vataga: typeof parsed.aggtrade_open_vataga === 'boolean'
      ? parsed.aggtrade_open_vataga
      : defaults.aggtrade_open_vataga,
    aggtrade_tigertrade_link_group: typeof parsed.aggtrade_tigertrade_link_group === 'string'
      ? parsed.aggtrade_tigertrade_link_group
      : defaults.aggtrade_tigertrade_link_group,
    aggtrade_open_cooldown_sec: Number.isFinite(rawCooldown) && rawCooldown >= 0
      ? Math.floor(rawCooldown)
      : defaults.aggtrade_open_cooldown_sec,
  }
}

const state = syncedReactive<StoredImpulseSettings>({ name: 'impulseNotifications', legacyKey: STORAGE_KEY, parse })

const createDraft = (): ImpulseNotificationSettings => recordDraftOrigin('impulseNotifications', reactive(clone(state)))

const commitDraft = (draft: ImpulseNotificationSettings): void => commitSectionDraft('impulseNotifications', draft, () => {
  state.aggtrade_open_tigertrade = draft.aggtrade_open_tigertrade
  state.aggtrade_open_vataga = draft.aggtrade_open_vataga
  state.aggtrade_tigertrade_link_group = draft.aggtrade_tigertrade_link_group
  state.aggtrade_open_cooldown_sec = draft.aggtrade_open_cooldown_sec
})

export const mirrorImpulseLegacyFields = (fields: Required<ImpulseLegacyFields>): void => {
  Object.assign(state, fields)
}

export const useImpulseNotificationSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
