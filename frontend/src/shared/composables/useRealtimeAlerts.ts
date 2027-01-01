import { onBeforeUnmount, ref, shallowRef } from 'vue'
import type { TrendAlertDirection } from '@/shared/api/types'
import {
  realtimeWsClient,
  type RdsAlertTriggeredPayload,
  type RdsTrendAlertTriggeredPayload,
  type RealtimeIncomingMessage,
} from '@/shared/ws'
import { useNotificationSound } from './useNotificationSound'

export interface AlertNotification {
  id: string
  alertId: string
  symbol: string
  baseAsset: string
  exchange: string
  market: string
  level: number
  price: number
  triggeredAt: number
  receivedAt: number
  direction?: TrendAlertDirection
}

const extractBaseAsset = (symbol: string): string => {
  const dashIndex = symbol.indexOf('-')
  if (dashIndex > 0) return symbol.slice(0, dashIndex)
  for (const quote of ['USDT', 'USDC', 'USD']) {
    if (symbol.endsWith(quote)) return symbol.slice(0, symbol.length - quote.length)
  }
  return symbol
}

const isAlertTriggered = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'alert.triggered'; payload: RdsAlertTriggeredPayload } =>
  msg.type === 'alert.triggered' && typeof (msg as Record<string, unknown>).payload === 'object'

const isTrendAlertTriggered = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'trend_alert.triggered'; payload: RdsTrendAlertTriggeredPayload } =>
  msg.type === 'trend_alert.triggered' && typeof (msg as Record<string, unknown>).payload === 'object'

const MAX_NOTIFICATIONS = 50

export const useRealtimeAlerts = () => {
  const notifications = shallowRef<AlertNotification[]>([])
  const triggeredAlertIds = ref<Set<string>>(new Set())
  const { play } = useNotificationSound()

  const pushNotification = (item: AlertNotification): void => {
    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) {
      next.length = MAX_NOTIFICATIONS
    }
    notifications.value = next

    const nextIds = new Set(triggeredAlertIds.value)
    nextIds.add(item.alertId)
    triggeredAlertIds.value = nextIds
    play('alert')
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isAlertTriggered(message)) {
      const p = message.payload
      pushNotification({
        id: `alert:${p.alert_id}`,
        alertId: p.alert_id,
        symbol: p.symbol,
        baseAsset: extractBaseAsset(p.symbol),
        exchange: p.exchange,
        market: p.market,
        level: p.level,
        price: p.price,
        triggeredAt: new Date(p.triggered_at).getTime(),
        receivedAt: Date.now(),
      })
      return
    }
    if (isTrendAlertTriggered(message)) {
      const p = message.payload
      pushNotification({
        id: `trend_alert:${p.alert_id}`,
        alertId: p.alert_id,
        symbol: p.symbol,
        baseAsset: extractBaseAsset(p.symbol),
        exchange: p.exchange,
        market: p.market,
        level: p.line_value,
        price: p.price,
        triggeredAt: new Date(p.triggered_at).getTime(),
        receivedAt: Date.now(),
        direction: p.direction,
      })
    }
  })

  onBeforeUnmount(() => {
    offMessage()
  })

  const dismiss = (id: string): void => {
    notifications.value = notifications.value.filter((n) => n.id !== id)
  }

  const clear = (): void => {
    notifications.value = []
  }

  const forgetTriggered = (alertId: string): void => {
    if (!triggeredAlertIds.value.has(alertId)) return
    const nextIds = new Set(triggeredAlertIds.value)
    nextIds.delete(alertId)
    triggeredAlertIds.value = nextIds
  }

  return {
    notifications,
    triggeredAlertIds,
    dismiss,
    clear,
    forgetTriggered,
  }
}
