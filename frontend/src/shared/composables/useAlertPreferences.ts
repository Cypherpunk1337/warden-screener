import { computed, reactive, ref } from 'vue'
import type { AlertPreferences, ImpulseGroupPreferences, TgChartInterval, TgChartPreference, TgChartSection } from '@/shared/api/types'
import { commitSectionDraft, type Json, type JsonObject, onServerDocument, readLegacyJson, recordDraftOrigin, syncedReactive } from '@/shared/settings'
import { UPTICK_VENUES } from '@/shared/ws'
import { mirrorImpulseLegacyFields } from './useImpulseNotificationSettings'
import { mirrorUptickLegacyFields, useUptickNotificationSettings } from './useUptickNotificationSettings'

const DEFAULT_AGGTRADE_MIN_PERCENT = 1
const DEFAULT_AGGTRADE_MIN_VOLUME_USD = 50_000
const ALL_UPTICK_VENUES = UPTICK_VENUES.map((venue) => venue.key)
const IMPULSE_GROUPS = ['aggtrade', 'kline_1m', 'kline_5m'] as const
const TG_CHART_INTERVALS: readonly TgChartInterval[] = ['1m', '5m', '15m', '1h', '4h']

type RawRecord = Record<string, unknown>

const asRecord = (raw: unknown): RawRecord =>
  typeof raw === 'object' && raw !== null && !Array.isArray(raw) ? (raw as RawRecord) : {}

const bool = (value: unknown): boolean => value === true

const num = (value: unknown, fallback: number): number =>
  typeof value === 'number' && Number.isFinite(value) ? value : fallback

const count = (value: unknown): number => Math.max(0, Math.floor(num(value, 0)))

const assetList = (value: unknown): string[] => {
  if (!Array.isArray(value)) return []
  const out = new Set<string>()
  for (const item of value) {
    if (typeof item !== 'string') continue
    const asset = item.trim().toUpperCase()
    if (asset) out.add(asset)
  }
  return [...out]
}

const parseTgChart = (raw: unknown, fallback: TgChartInterval): TgChartPreference => {
  const r = asRecord(raw)
  return {
    enabled: bool(r.enabled),
    interval: TG_CHART_INTERVALS.find((interval) => interval === r.interval) ?? fallback,
  }
}

const parseTgCharts = (raw: unknown): Record<TgChartSection, TgChartPreference> => {
  const r = asRecord(raw)
  return {
    price: parseTgChart(r.price, '1m'),
    trend: parseTgChart(r.trend, '1m'),
    aggtrade: parseTgChart(r.aggtrade, '1m'),
    kline_1m: parseTgChart(r.kline_1m, '1m'),
    kline_5m: parseTgChart(r.kline_5m, '5m'),
    uptick: parseTgChart(r.uptick, '1m'),
    density: parseTgChart(r.density, '1m'),
  }
}

const venueList = (value: unknown): string[] =>
  Array.isArray(value) ? ALL_UPTICK_VENUES.filter((key) => value.includes(key)) : [...ALL_UPTICK_VENUES]

export const parseImpulseGroup = (raw: unknown): ImpulseGroupPreferences => {
  const r = asRecord(raw)
  return {
    tg_enabled: bool(r.tg_enabled),
    binance_futures: bool(r.binance_futures),
    bybit_linear: bool(r.bybit_linear),
    okx_swap: bool(r.okx_swap),
    binance_spot: bool(r.binance_spot),
    bybit_spot: bool(r.bybit_spot),
    okx_spot: bool(r.okx_spot),
    gate_futures: bool(r.gate_futures),
    gate_spot: bool(r.gate_spot),
    aster_futures: bool(r.aster_futures),
    aster_spot: bool(r.aster_spot),
    bitget_futures: bool(r.bitget_futures),
    bitget_spot: bool(r.bitget_spot),
    kucoin_futures: bool(r.kucoin_futures),
    kucoin_spot: bool(r.kucoin_spot),
    hyperliquid_futures: bool(r.hyperliquid_futures),
  }
}

const parseAlertPreferences = (raw: unknown): AlertPreferences => {
  const r = asRecord(raw)
  return {
    tg_enabled: bool(r.tg_enabled),
    trend_tg_enabled: bool(r.trend_tg_enabled),
    twap_enabled: bool(r.twap_enabled),
    twap_min_ntl_usd: num(r.twap_min_ntl_usd, 0),
    twap_tg_enabled: bool(r.twap_tg_enabled),
    uptick_tg_enabled: bool(r.uptick_tg_enabled),
    uptick_ignored_assets: assetList(r.uptick_ignored_assets),
    uptick_venues: venueList(r.uptick_venues),
    aggtrade: parseImpulseGroup(r.aggtrade),
    aggtrade_min_volume_usd: num(r.aggtrade_min_volume_usd, 0),
    aggtrade_min_buy_volume_usd: count(r.aggtrade_min_buy_volume_usd),
    aggtrade_min_sell_volume_usd: count(r.aggtrade_min_sell_volume_usd),
    aggtrade_min_trades: count(r.aggtrade_min_trades),
    aggtrade_min_percent: num(r.aggtrade_min_percent, DEFAULT_AGGTRADE_MIN_PERCENT),
    aggtrade_assets: Array.isArray(r.aggtrade_assets) ? r.aggtrade_assets.filter((a): a is string => typeof a === 'string') : [],
    aggtrade_ignored_assets: assetList(r.aggtrade_ignored_assets),
    kline_1m: parseImpulseGroup(r.kline_1m),
    kline_5m: parseImpulseGroup(r.kline_5m),
    kline_ignored_assets: assetList(r.kline_ignored_assets),
    tg_charts: parseTgCharts(r.tg_charts),
  }
}

const TWAP_LEGACY_KEY = 'TwapNotificationSettings'

const readTwapLegacy = (): Json | undefined => {
  const raw = asRecord(readLegacyJson(TWAP_LEGACY_KEY))
  const enabled = raw.enabled === true
  const min = Number(raw.min_total_ntl_usd)
  const threshold = Number.isFinite(min) && min >= 0 ? Math.floor(min) : 0
  if (!enabled && threshold === 0) return undefined
  return { twap_enabled: enabled, twap_min_ntl_usd: threshold }
}

const state = syncedReactive<AlertPreferences>({ name: 'alerts', typed: true, parse: parseAlertPreferences, readLegacy: readTwapLegacy })

const createDraft = (): AlertPreferences => recordDraftOrigin('alerts', reactive(parseAlertPreferences(JSON.parse(JSON.stringify(state)))))

const commitDraft = (draft: AlertPreferences): void => {
  commitSectionDraft('alerts', draft, () => {
    const next = parseAlertPreferences(JSON.parse(JSON.stringify(draft)))
    state.tg_enabled = next.tg_enabled
    state.trend_tg_enabled = next.trend_tg_enabled
    state.twap_enabled = next.twap_enabled
    state.twap_min_ntl_usd = next.twap_min_ntl_usd
    state.twap_tg_enabled = next.twap_tg_enabled
    state.uptick_tg_enabled = next.uptick_tg_enabled
    state.uptick_ignored_assets = [...next.uptick_ignored_assets]
    state.uptick_venues = [...next.uptick_venues]
    Object.assign(state.aggtrade, parseImpulseGroup(next.aggtrade))
    state.aggtrade_min_volume_usd = next.aggtrade_min_volume_usd
    state.aggtrade_min_buy_volume_usd = next.aggtrade_min_buy_volume_usd
    state.aggtrade_min_sell_volume_usd = next.aggtrade_min_sell_volume_usd
    state.aggtrade_min_trades = next.aggtrade_min_trades
    state.aggtrade_min_percent = next.aggtrade_min_percent
    state.aggtrade_assets = [...next.aggtrade_assets]
    state.aggtrade_ignored_assets = [...next.aggtrade_ignored_assets]
    Object.assign(state.kline_1m, parseImpulseGroup(next.kline_1m))
    Object.assign(state.kline_5m, parseImpulseGroup(next.kline_5m))
    state.kline_ignored_assets = [...next.kline_ignored_assets]
    state.tg_charts = next.tg_charts
  })
  mirrorLegacySections()
}

const MOVED_THRESHOLDS = ['aggtrade_min_buy_volume_usd', 'aggtrade_min_sell_volume_usd', 'aggtrade_min_trades'] as const

const legacyUptickVenues = (uptick: RawRecord, tgEnabled: boolean): string[] => {
  const stored = asRecord(uptick.venues)
  const selected = 'venues' in uptick
    ? ALL_UPTICK_VENUES.filter((key) => stored[key] === true)
    : uptick.enabled === true ? [...ALL_UPTICK_VENUES] : []
  return selected.length === 0 && tgEnabled ? [...ALL_UPTICK_VENUES] : selected
}

const groupToggles = (group: ImpulseGroupPreferences): JsonObject =>
  Object.fromEntries(Object.entries(group).filter(([key]) => key !== 'tg_enabled'))

const mirrorLegacySections = (): void => {
  mirrorUptickLegacyFields({
    venues: Object.fromEntries(ALL_UPTICK_VENUES.map((key) => [key, state.uptick_venues.includes(key)])),
    ignoredAssets: [...state.uptick_ignored_assets],
  })
  mirrorImpulseLegacyFields({
    aggtrade: groupToggles(state.aggtrade),
    kline_1m: groupToggles(state.kline_1m),
    kline_5m: groupToggles(state.kline_5m),
    aggtrade_min_volume_usd: state.aggtrade_min_volume_usd,
    aggtrade_min_percent: state.aggtrade_min_percent,
    aggtrade_subscribed_assets: [...state.aggtrade_assets],
    aggtrade_ignored_assets: [...state.aggtrade_ignored_assets],
    aggtrade_min_buy_volume_usd: state.aggtrade_min_buy_volume_usd,
    aggtrade_min_sell_volume_usd: state.aggtrade_min_sell_volume_usd,
    aggtrade_min_trades: state.aggtrade_min_trades,
  })
}

const migrated = ref(false)
const attemptedKeys = new Set<keyof AlertPreferences>()

const adoptMovedFields = (data: JsonObject): void => {
  const alerts = asRecord(data.alerts)
  const uptick = asRecord(data.uptickNotifications)
  const impulse = asRecord(data.impulseNotifications)
  const server = parseAlertPreferences(data.alerts)
  const adoptable = (key: keyof AlertPreferences): boolean => {
    if (key in alerts || attemptedKeys.has(key) || JSON.stringify(state[key]) !== JSON.stringify(server[key])) return false
    attemptedKeys.add(key)
    return true
  }
  if (adoptable('uptick_venues')) state.uptick_venues = legacyUptickVenues(uptick, bool(alerts.uptick_tg_enabled))
  if (adoptable('uptick_ignored_assets')) state.uptick_ignored_assets = assetList(uptick.ignoredAssets)
  for (const group of IMPULSE_GROUPS) {
    if (adoptable(group)) Object.assign(state[group], parseImpulseGroup(impulse[group]))
  }
  if (adoptable('aggtrade_min_volume_usd')) state.aggtrade_min_volume_usd = count(num(impulse.aggtrade_min_volume_usd, DEFAULT_AGGTRADE_MIN_VOLUME_USD))
  if (adoptable('aggtrade_min_percent')) state.aggtrade_min_percent = Math.max(DEFAULT_AGGTRADE_MIN_PERCENT, num(impulse.aggtrade_min_percent, DEFAULT_AGGTRADE_MIN_PERCENT))
  if (adoptable('aggtrade_assets')) state.aggtrade_assets = assetList(impulse.aggtrade_subscribed_assets)
  if (adoptable('aggtrade_ignored_assets')) state.aggtrade_ignored_assets = assetList(impulse.aggtrade_ignored_assets)
  for (const key of MOVED_THRESHOLDS) {
    if (adoptable(key)) state[key] = count(impulse[key])
  }
  mirrorLegacySections()
  migrated.value = true
}

onServerDocument(adoptMovedFields)

const { settings: uptickSettings } = useUptickNotificationSettings()

const uptickVenues = computed<string[]>(() =>
  migrated.value ? state.uptick_venues : legacyUptickVenues(asRecord(uptickSettings), state.uptick_tg_enabled))

const setTgChart = (section: TgChartSection, preference: TgChartPreference): void => {
  state.tg_charts[section] = { ...preference }
}

export const useAlertPreferences = () => ({
  settings: state,
  uptickVenues,
  createDraft,
  commitDraft,
  setTgChart,
})
