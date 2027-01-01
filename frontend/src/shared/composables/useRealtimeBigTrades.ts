import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import type { DensityFilter } from '@/shared/api/types'
import {
  matchesSubscription,
  realtimeWsClient,
  type BigTradePayload,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'
import {
  useBigTradeNotificationSettings,
  type BigTradeNotificationSettings,
} from './useBigTradeNotificationSettings'
import type { ExchangeToggles } from './useImpulseNotificationSettings'
import { useNotificationSound } from './useNotificationSound'

export interface BigTradeNotification {
  id: string
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  side: 'buy' | 'sell'
  notional: number
  movePct: number
  levels: number
  trades: number
  firstPrice: number
  lastPrice: number
  timestamp: number
  receivedAt: number
}

const MAX_NOTIFICATIONS = 50
const GLOBAL_SUB_ID = 'global-bigtrade'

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

const buildFilters = (toggles: ExchangeToggles): DensityFilter[] => {
  const filters: DensityFilter[] = []
  for (const key of Object.keys(EXCHANGE_FILTERS) as (keyof ExchangeToggles)[]) {
    if (toggles[key]) filters.push(EXCHANGE_FILTERS[key])
  }
  return filters
}

const isBigTradeMessage = (message: RealtimeIncomingMessage): message is RealtimeIncomingMessage & { type: 'bigtrade.detected'; payload: BigTradePayload } =>
  message.type === 'bigtrade.detected' && typeof (message as Record<string, unknown>).payload === 'object'

const isAllowed = (settings: BigTradeNotificationSettings, exchange: string, marketType: string, baseAsset: string): boolean => {
  const key = (Object.keys(EXCHANGE_FILTERS) as (keyof ExchangeToggles)[]).find((k) => {
    const filter = EXCHANGE_FILTERS[k]
    return filter.exchange === exchange && filter.market_type === marketType
  })
  if (!key || !settings.exchanges[key]) return false
  const asset = baseAsset.toUpperCase()
  if (settings.ignored_assets.includes(asset)) return false
  const allowList = settings.subscribed_assets
  if (allowList.length === 0) return true
  return allowList.includes(asset)
}

export const useRealtimeBigTrades = (options?: {
  autoConnect?: boolean
  onAutoOpen?: (n: BigTradeNotification) => void
}) => {
  const autoConnect = options?.autoConnect ?? true
  const { settings } = useBigTradeNotificationSettings()
  const { play } = useNotificationSound()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const notifications = shallowRef<BigTradeNotification[]>([])

  let subscribed = false
  let lastKey = ''
  let lastAutoOpenAt = 0

  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isBigTradeMessage(message)) return
    if (!matchesSubscription(message, GLOBAL_SUB_ID)) return
    const p = message.payload
    if (!isAllowed(settings, p.exchange, p.market_type, p.base_asset)) return
    if (p.notional < settings.min_notional_usd) return
    if (Math.abs(p.move_pct) < settings.min_move_percent) return

    const now = Date.now()
    const item: BigTradeNotification = {
      id: `${p.exchange}:${p.market_type}:${p.symbol}:bigtrade:${p.timestamp}:${p.first_price}`,
      symbol: p.symbol,
      baseAsset: p.base_asset,
      exchange: p.exchange,
      marketType: p.market_type,
      side: p.side,
      notional: p.notional,
      movePct: p.move_pct,
      levels: p.levels,
      trades: p.trades,
      firstPrice: p.first_price,
      lastPrice: p.last_price,
      timestamp: p.timestamp,
      receivedAt: now,
    }
    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) {
      next.length = MAX_NOTIFICATIONS
    }
    notifications.value = next
    play(p.side === 'sell' ? 'impulse_aggtrade_short' : 'impulse_aggtrade_long')

    if (
      (settings.open_tigertrade || settings.open_vataga)
      && now - lastAutoOpenAt >= settings.open_cooldown_sec * 1000
    ) {
      lastAutoOpenAt = now
      options?.onAutoOpen?.(item)
    }
  })

  const syncSubscriptions = (): void => {
    if (status.value !== 'open') return

    const filters = buildFilters(settings.exchanges)
    if (filters.length === 0) {
      if (subscribed) {
        realtimeWsClient.send({ type: 'unsubscribe', channel: 'bigtrade.detected', subscription_id: GLOBAL_SUB_ID })
        subscribed = false
        lastKey = ''
      }
      return
    }

    const allowList = settings.subscribed_assets.map((a) => a.toUpperCase())
    const key = `${filters.map((f) => `${f.exchange}:${f.market_type}`).sort().join(',')}|${allowList.sort().join(',')}|${settings.min_notional_usd}`
    if (subscribed && key === lastKey) return

    realtimeWsClient.send({
      type: 'subscribe',
      channel: 'bigtrade.detected',
      subscription_id: GLOBAL_SUB_ID,
      filters,
      min_amount: settings.min_notional_usd,
      ...(allowList.length > 0 ? { base_assets: allowList } : {}),
    })
    subscribed = true
    lastKey = key
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribed = false
    lastKey = ''
    syncSubscriptions()
  })

  const stopWatch = watch(settings, () => {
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
