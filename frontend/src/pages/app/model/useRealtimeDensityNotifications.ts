import { onBeforeUnmount, shallowRef, type Ref } from 'vue'
import { useNotificationSound } from '@/shared/composables/useNotificationSound'
import { getDensityMarketTypeLabel } from '@/shared/density'
import {
  realtimeWsClient,
  type DensityNotificationPayload,
  type RealtimeIncomingMessage,
} from '@/shared/ws'
import { DENSITY_EXCHANGES } from './density/exchanges'
import type { DensityMode } from '@/shared/api/types'
import type { DensityView } from './density/view'

export interface DensityNotification {
  id: string
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  exchangeLogo: string
  marketTypeLabel: string
  side: 'bid' | 'ask'
  price: number
  volumeUsdt: number
  distancePercent: number
  tier: 'base_tier' | 'tier_1' | 'tier_2'
  tierColor: string
  multiplier: number
  cluster: boolean
  mode: DensityMode
  receivedAt: number
}

export interface DensitySignalNotification {
  id: string
  kind: 'approach' | 'erosion'
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  exchangeLogo: string
  marketTypeLabel: string
  side: 'bid' | 'ask'
  price: number
  volumeUsdt: number
  distancePercent: number
  tier: 'base_tier' | 'tier_1' | 'tier_2'
  color: string
  cluster: boolean
  mode: DensityMode
  receivedAt: number
}

const exchangeLogoIndex = new Map<string, string>()
for (const ex of DENSITY_EXCHANGES) {
  exchangeLogoIndex.set(ex.id, ex.logo)
}

const isDensityNotification = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'density.notification'; payload: DensityNotificationPayload } =>
  msg.type === 'density.notification' &&
  typeof (msg as Record<string, unknown>).payload === 'object'

const MAX_NOTIFICATIONS = 50

export const useRealtimeDensityNotifications = (densityView: Ref<DensityView>) => {
  const { play } = useNotificationSound()
  const notifications = shallowRef<DensityNotification[]>([])
  const signals = shallowRef<DensitySignalNotification[]>([])

  const tierColor = (tier: 'base_tier' | 'tier_1' | 'tier_2'): string => densityView.value.tierColor(tier)

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isDensityNotification(message)) return

    const p = message.payload
    const now = Date.now()
    const exchangeLogo = exchangeLogoIndex.get(p.exchange) ?? ''
    const marketTypeLabel = getDensityMarketTypeLabel(p.market_type)
    const mode: DensityMode = p.mode ?? 'v2'

    if (p.kind === 'approach' || p.kind === 'erosion') {
      const item: DensitySignalNotification = {
        id: `${p.exchange}:${p.market_type}:${p.symbol}:${p.side}:${p.price}:${p.kind}:${now}`,
        kind: p.kind,
        symbol: p.symbol,
        baseAsset: p.base_asset,
        exchange: p.exchange,
        marketType: p.market_type,
        exchangeLogo,
        marketTypeLabel,
        side: p.side,
        price: p.price,
        volumeUsdt: p.volume_usdt,
        distancePercent: p.distance_percent,
        tier: p.tier ?? 'base_tier',
        color: tierColor(p.tier ?? 'base_tier'),
        cluster: p.cluster === true,
        mode,
        receivedAt: now,
      }
      const next = [item, ...signals.value]
      if (next.length > MAX_NOTIFICATIONS) next.length = MAX_NOTIFICATIONS
      signals.value = next
      play(p.kind === 'approach' ? 'density_approach' : 'density_erosion')
      return
    }

    const tier = p.tier ?? 'base_tier'
    const item: DensityNotification = {
      id: `${p.exchange}:${p.market_type}:${p.symbol}:${p.side}:${p.price}:${now}`,
      symbol: p.symbol,
      baseAsset: p.base_asset,
      exchange: p.exchange,
      marketType: p.market_type,
      exchangeLogo,
      marketTypeLabel,
      side: p.side,
      price: p.price,
      volumeUsdt: p.volume_usdt,
      distancePercent: p.distance_percent,
      tier,
      tierColor: tierColor(tier),
      multiplier: p.multiplier ?? 0,
      cluster: p.cluster === true,
      mode,
      receivedAt: now,
    }
    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) next.length = MAX_NOTIFICATIONS
    notifications.value = next
    play('density_appeared')
  })

  realtimeWsClient.connect()

  onBeforeUnmount(() => {
    offMessage()
  })

  const dismiss = (id: string): void => {
    notifications.value = notifications.value.filter((n) => n.id !== id)
  }

  const clear = (): void => {
    notifications.value = []
  }

  const dismissSignal = (id: string): void => {
    signals.value = signals.value.filter((n) => n.id !== id)
  }

  const clearSignals = (): void => {
    signals.value = []
  }

  const resyncSubscription = (): void => {}

  return {
    notifications,
    signals,
    dismiss,
    clear,
    dismissSignal,
    clearSignals,
    resyncSubscription,
  }
}
