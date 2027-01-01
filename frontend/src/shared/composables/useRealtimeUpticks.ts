import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import {
  realtimeWsClient,
  type RealtimeIncomingMessage,
  type UptickDirection,
  UPTICK_VENUES,
  type UptickEventPayload,
  type WsConnectionStatus,
} from '@/shared/ws'
import { useAlertPreferences } from './useAlertPreferences'
import { useNotificationSound } from './useNotificationSound'
import { useUptickNotificationSettings } from './useUptickNotificationSettings'

export interface UptickNotification {
  id: string
  symbol: string
  baseAsset: string
  exchange: string
  marketType: string
  direction: UptickDirection
  price: number
  limit: number
  wallUsd: number
  imb: number
  timestamp: number
  receivedAt: number
}

const isUptickPinned = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'uptick.pinned'; payload: UptickEventPayload } =>
  msg.type === 'uptick.pinned' && typeof (msg as Record<string, unknown>).payload === 'object'

const venueKeyOf = (payload: UptickEventPayload): string | undefined =>
  UPTICK_VENUES.find((v) => v.exchange === payload.exchange && v.market_type === payload.market_type)?.key

const MAX_NOTIFICATIONS = 50

export const useRealtimeUpticks = (options?: {
  autoConnect?: boolean
  onAutoOpen?: (notification: UptickNotification) => void
}) => {
  const autoConnect = options?.autoConnect ?? true
  const { settings } = useUptickNotificationSettings()
  const { settings: alertPreferences, uptickVenues } = useAlertPreferences()
  const { play } = useNotificationSound()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const notifications = shallowRef<UptickNotification[]>([])

  let subscribedVenues = ''
  let lastAutoOpenAt = 0

  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isUptickPinned(message)) return
    const p = message.payload
    const venue = venueKeyOf(p)
    if (!venue || !uptickVenues.value.includes(venue)) return
    if (alertPreferences.uptick_ignored_assets.includes(p.base_asset.toUpperCase())) return
    const now = Date.now()
    const item: UptickNotification = {
      id: `${p.exchange}:${p.symbol}:uptick:${p.timestamp}`,
      symbol: p.symbol,
      baseAsset: p.base_asset,
      exchange: p.exchange,
      marketType: p.market_type,
      direction: p.direction,
      price: p.price,
      limit: p.limit,
      wallUsd: p.wall_usd,
      imb: p.imb,
      timestamp: p.timestamp,
      receivedAt: now,
    }
    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) {
      next.length = MAX_NOTIFICATIONS
    }
    notifications.value = next
    play('uptick')
    if (
      (settings.openTigerTrade || settings.openVataga)
      && now - lastAutoOpenAt >= settings.openCooldownSec * 1000
    ) {
      lastAutoOpenAt = now
      options?.onAutoOpen?.(item)
    }
  })

  const syncSubscriptions = (): void => {
    if (status.value !== 'open') return

    const venues = UPTICK_VENUES.filter((v) => uptickVenues.value.includes(v.key))
    const key = venues.map((v) => v.key).join(',')
    if (key === subscribedVenues) return

    if (venues.length === 0) {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'uptick.pinned' })
      subscribedVenues = ''
      return
    }

    realtimeWsClient.send({
      type: 'subscribe',
      channel: 'uptick.pinned',
      filters: venues.map(({ exchange, market_type }) => ({ exchange, market_type })),
    })
    subscribedVenues = key
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribedVenues = ''
    syncSubscriptions()
  })

  const stopWatch = watch(uptickVenues, () => {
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
