import { computed, inject, shallowRef } from 'vue'
import type { ComputedRef } from 'vue'
import {
  CustomAlertTriggeredKey,
  type CustomAlertNotification,
} from '@/shared/composables/useRealtimeCustomAlerts'
import { toExchangeKey } from '@/shared/lib/exchange'
import { formatCustomAlertDetails } from '../notificationFormat'
import type { ScalpingEventRow } from './mock'

const marketLetter = (market: string): string => (market === 'spot' ? 'S' : 'F')

const formatEventTime = (timestamp: number): string => {
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (value: number): string => value.toString().padStart(2, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
}

const buildRow = (notification: CustomAlertNotification): ScalpingEventRow => ({
  id: notification.id,
  exchange: notification.exchange,
  market: marketLetter(notification.market),
  time: formatEventTime(notification.triggeredAt),
  symbol: notification.baseAsset,
  type: 'комбо',
  descriptor: formatCustomAlertDetails(notification.details).join(' · '),
  value: notification.name,
  accent: 'neutral',
  chartExchange: toExchangeKey(notification.exchange, notification.market) ?? undefined,
  ts: notification.triggeredAt,
  receivedAt: notification.receivedAt,
})

export const useScalpingComboAlerts = (): ComputedRef<ScalpingEventRow[]> => {
  const triggered = inject(CustomAlertTriggeredKey, shallowRef<CustomAlertNotification[]>([]))
  return computed(() => triggered.value.map(buildRow))
}
