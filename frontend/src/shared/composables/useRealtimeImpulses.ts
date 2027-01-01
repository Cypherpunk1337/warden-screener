import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { AlertPreferences, DensityFilter } from '@/shared/api/types'
import type { Direction } from '@/shared/api/types'
import {
  matchesSubscription,
  realtimeWsClient,
  type AggtadeImpulsePayload,
  type KlineImpulsePayload,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'
import {
  useImpulseNotificationSettings,
  type ExchangeToggles,
} from './useImpulseNotificationSettings'
import { useAlertPreferences } from './useAlertPreferences'
import { useNotificationSound } from './useNotificationSound'

export interface ImpulseNotification {
  id: string
  kind: 'aggtrade' | 'kline'
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  direction: Direction
  distance: number
  timestamp: number
  receivedAt: number
  netVolume: number | null
  tradesCount: number | null
  interval: string | null
  basePrice: number | null
  price: number | null
}

const isAggtadeImpulse = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'impulse.aggtrade'; payload: AggtadeImpulsePayload } =>
  msg.type === 'impulse.aggtrade' && typeof (msg as Record<string, unknown>).payload === 'object'

const isKlineImpulse = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'impulse.kline'; payload: KlineImpulsePayload } =>
  msg.type === 'impulse.kline' && typeof (msg as Record<string, unknown>).payload === 'object'

const MAX_NOTIFICATIONS = 50

const GLOBAL_AGGTRADE_SUB_ID = 'global-aggtrade'

const GLOBAL_KLINE_SUB_ID = 'global-kline'

const EXCHANGE_FILTERS: Record<keyof ExchangeToggles, DensityFilter> = {
  binance_futures: { exchange: 'binance', market_type: 'futures' },
  bybit_linear: { exchange: 'bybit', market_type: 'linear' },
  okx_swap: { exchange: 'okx', market_type: 'swap' },
  binance_spot: { exchange: 'binance', market_type: 'spot' },
  bybit_spot: { exchange: 'bybit', market_type: 'spot' },
  okx_spot: { exchange: 'okx', market_type: 'spot' },
  gate_futures: { exchange: 'gate', market_type: 'futures' },
  gate_spot: { exchange: 'gate', market_type: 'spot' },
  aster_futures: { exchange: 'aster', market_type: 'futures' },
  aster_spot: { exchange: 'aster', market_type: 'spot' },
  bitget_futures: { exchange: 'bitget', market_type: 'futures' },
  bitget_spot: { exchange: 'bitget', market_type: 'spot' },
  kucoin_futures: { exchange: 'kucoin', market_type: 'futures' },
  kucoin_spot: { exchange: 'kucoin', market_type: 'spot' },
  hyperliquid_futures: { exchange: 'hyperliquid', market_type: 'futures' },
}

const EXCHANGE_KEYS = Object.keys(EXCHANGE_FILTERS) as (keyof ExchangeToggles)[]

const buildFilters = (toggles: ExchangeToggles): DensityFilter[] =>
  EXCHANGE_KEYS.filter((key) => toggles[key]).map((key) => EXCHANGE_FILTERS[key])

const isExchangeOn = (toggles: ExchangeToggles, exchange: string, marketType: string): boolean =>
  EXCHANGE_KEYS.some((key) => toggles[key] && EXCHANGE_FILTERS[key].exchange === exchange && EXCHANGE_FILTERS[key].market_type === marketType)

const mergeToggles = (a: ExchangeToggles, b: ExchangeToggles): ExchangeToggles => ({
  binance_futures: a.binance_futures || b.binance_futures,
  bybit_linear: a.bybit_linear || b.bybit_linear,
  okx_swap: a.okx_swap || b.okx_swap,
  binance_spot: a.binance_spot || b.binance_spot,
  bybit_spot: a.bybit_spot || b.bybit_spot,
  okx_spot: a.okx_spot || b.okx_spot,
  gate_futures: a.gate_futures || b.gate_futures,
  gate_spot: a.gate_spot || b.gate_spot,
  aster_futures: a.aster_futures || b.aster_futures,
  aster_spot: a.aster_spot || b.aster_spot,
  bitget_futures: a.bitget_futures || b.bitget_futures,
  bitget_spot: a.bitget_spot || b.bitget_spot,
  kucoin_futures: a.kucoin_futures || b.kucoin_futures,
  kucoin_spot: a.kucoin_spot || b.kucoin_spot,
  hyperliquid_futures: a.hyperliquid_futures || b.hyperliquid_futures,
})

const isAggradeAllowed = (prefs: AlertPreferences, exchange: string, marketType: string, baseAsset: string): boolean => {
  if (!isExchangeOn(prefs.aggtrade, exchange, marketType)) return false
  const upperAsset = baseAsset.toUpperCase()
  if (prefs.aggtrade_ignored_assets.includes(upperAsset)) return false
  const allowList = prefs.aggtrade_assets
  if (allowList.length === 0) return true
  return allowList.some((a) => a.toUpperCase() === upperAsset)
}

const isKlineAllowed = (prefs: AlertPreferences, exchange: string, marketType: string, interval: string, baseAsset: string): boolean =>
  isExchangeOn(interval === '1m' ? prefs.kline_1m : prefs.kline_5m, exchange, marketType)
  && !prefs.kline_ignored_assets.includes(baseAsset.toUpperCase())

export const useRealtimeImpulses = (options?: {
  autoConnect?: boolean
  onAutoOpen?: (n: ImpulseNotification) => void
}) => {
  const autoConnect = options?.autoConnect ?? true
  const { settings } = useImpulseNotificationSettings()
  const { settings: alertPreferences } = useAlertPreferences()
  const { play } = useNotificationSound()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const notifications = shallowRef<ImpulseNotification[]>([])

  let aggtradeSent = false
  let klineSent = false
  let lastAggtadeFilterKey = ''
  let lastKlineFilterKey = ''
  let lastAutoOpenAt = 0

  const filtersKey = (filters: DensityFilter[]): string =>
    filters.map((f) => `${f.exchange}:${f.market_type}`).sort().join(',')

  const assetsKey = (assets: string[]): string =>
    assets.map((a) => a.toUpperCase()).sort().join(',')


  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isAggtadeImpulse(message)) {
      if (!matchesSubscription(message, GLOBAL_AGGTRADE_SUB_ID)) return
      const p = message.payload
      if (!isAggradeAllowed(alertPreferences, p.exchange, p.market_type, p.base_asset)) return
      if (p.net_volume < alertPreferences.aggtrade_min_volume_usd) return
      if (p.total_buy_volume < alertPreferences.aggtrade_min_buy_volume_usd) return
      if (p.total_sell_volume < alertPreferences.aggtrade_min_sell_volume_usd) return
      if (p.trades_count < alertPreferences.aggtrade_min_trades) return
      if (Math.abs(p.distance) < alertPreferences.aggtrade_min_percent) return
      const now = Date.now()
      const item: ImpulseNotification = {
        id: `${p.exchange}:${p.market_type}:${p.symbol}:aggtrade:${p.timestamp}`,
        kind: 'aggtrade',
        symbol: p.symbol,
        baseAsset: p.base_asset,
        exchange: p.exchange,
        marketType: p.market_type,
        direction: p.direction,
        distance: p.distance,
        timestamp: p.timestamp,
        receivedAt: now,
        netVolume: p.net_volume,
        tradesCount: p.trades_count,
        interval: null,
        basePrice: p.base_price,
        price: p.price,
      }
      const next = [item, ...notifications.value]
      if (next.length > MAX_NOTIFICATIONS) {
        next.length = MAX_NOTIFICATIONS
      }
      notifications.value = next
      play(p.direction === 'short' ? 'impulse_aggtrade_short' : 'impulse_aggtrade_long')
      if (
        (settings.aggtrade_open_tigertrade || settings.aggtrade_open_vataga)
        && now - lastAutoOpenAt >= settings.aggtrade_open_cooldown_sec * 1000
      ) {
        lastAutoOpenAt = now
        options?.onAutoOpen?.(item)
      }
      return
    }

    if (isKlineImpulse(message)) {
      if (!matchesSubscription(message, GLOBAL_KLINE_SUB_ID)) return
      const p = message.payload
      if (!isKlineAllowed(alertPreferences, p.exchange, p.market_type, p.interval, p.base_asset)) return
      const now = Date.now()
      const item: ImpulseNotification = {
        id: `${p.exchange}:${p.market_type}:${p.symbol}:kline:${p.interval}:${p.timestamp}`,
        kind: 'kline',
        symbol: p.symbol,
        baseAsset: p.base_asset,
        exchange: p.exchange,
        marketType: p.market_type,
        direction: p.direction,
        distance: p.percent,
        timestamp: p.timestamp,
        receivedAt: now,
        netVolume: null,
        tradesCount: null,
        interval: p.interval,
        basePrice: null,
        price: null,
      }
      const next = [item, ...notifications.value]
      if (next.length > MAX_NOTIFICATIONS) {
        next.length = MAX_NOTIFICATIONS
      }
      notifications.value = next
      if (p.interval === '1m') {
        play(p.direction === 'short' ? 'impulse_kline_1m_short' : 'impulse_kline_1m_long')
      } else {
        play(p.direction === 'short' ? 'impulse_kline_5m_short' : 'impulse_kline_5m_long')
      }
    }
  })


  const syncSubscriptions = (): void => {
    if (status.value !== 'open') return

    const aggtadeFilters = buildFilters(alertPreferences.aggtrade)
    if (aggtadeFilters.length > 0) {
      const allowList = alertPreferences.aggtrade_assets.map((a) => a.toUpperCase())
      const key = `${filtersKey(aggtadeFilters)}|${assetsKey(allowList)}`
      if (!aggtradeSent || key !== lastAggtadeFilterKey) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel: 'impulse.aggtrade',
          subscription_id: GLOBAL_AGGTRADE_SUB_ID,
          filters: aggtadeFilters,
          ...(allowList.length > 0 ? { base_assets: allowList } : {}),
        })
        aggtradeSent = true
        lastAggtadeFilterKey = key
      }
    } else if (aggtradeSent) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.aggtrade', subscription_id: GLOBAL_AGGTRADE_SUB_ID })
      aggtradeSent = false
      lastAggtadeFilterKey = ''
    }

    const klineToggles = mergeToggles(alertPreferences.kline_1m, alertPreferences.kline_5m)
    const klineFilters = buildFilters(klineToggles)
    if (klineFilters.length > 0) {
      const key = filtersKey(klineFilters)
      if (!klineSent || key !== lastKlineFilterKey) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel: 'impulse.kline',
          subscription_id: GLOBAL_KLINE_SUB_ID,
          filters: klineFilters,
        })
        klineSent = true
        lastKlineFilterKey = key
      }
    } else if (klineSent) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'impulse.kline', subscription_id: GLOBAL_KLINE_SUB_ID })
      klineSent = false
      lastKlineFilterKey = ''
    }
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    aggtradeSent = false
    klineSent = false
    lastAggtadeFilterKey = ''
    lastKlineFilterKey = ''
    syncSubscriptions()
  })

  const stopWatch = watch(alertPreferences, () => {
    syncSubscriptions()
  }, { deep: true })

  if (autoConnect) {
    realtimeWsClient.connect()
  }

  syncSubscriptions()

  onBeforeUnmount(() => {
    offStatus()
    offMessage()
    offOpen()
    stopWatch()
  })

  const dismiss = (id: string): void => {
    notifications.value = notifications.value.filter((n) => n.id !== id)
  }

  const clear = (): void => {
    notifications.value = []
  }

  return {
    status,
    notifications,
    dismiss,
    clear,
  }
}
