import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useTwapNotificationSettings } from '@/shared/composables/useTwapNotificationSettings'
import { useNotificationSound } from '@/shared/composables/useNotificationSound'
import {
  matchesSubscription,
  realtimeWsClient,
  type RealtimeIncomingMessage,
  type TwapEventPayload,
  type WsConnectionStatus,
} from '@/shared/ws'

export type TwapNotificationKind = 'started' | 'milestone' | 'finished' | 'terminated'

export interface TwapNotification {
  id: string
  kind: TwapNotificationKind
  exchange: string
  marketType: string
  baseAsset: string
  symbol: string
  side: 'buy' | 'sell'
  sz: number
  executedSz: number
  totalNtl: number
  executedNtl: number
  minutes: number
  milestone: number | null
  receivedAt: number
}

const TWAP_CHANNELS = ['twap.started', 'twap.milestone', 'twap.finished', 'twap.terminated'] as const

type TwapChannel = (typeof TWAP_CHANNELS)[number]

const isTwapMessage = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: TwapChannel; payload: TwapEventPayload } => {
  if (typeof msg.type !== 'string') return false
  if (!TWAP_CHANNELS.includes(msg.type as TwapChannel)) return false
  return typeof (msg as Record<string, unknown>).payload === 'object'
}

const normalizeSide = (raw: string): 'buy' | 'sell' => (raw === 'sell' || raw === 'A' ? 'sell' : 'buy')

const MAX_NOTIFICATIONS = 50

const NOTIFICATIONS_SUBSCRIPTION_ID = 'twap-notifications'

export const useRealtimeTwapNotifications = () => {
  const { settings } = useTwapNotificationSettings()
  const { play } = useNotificationSound()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const notifications = shallowRef<TwapNotification[]>([])

  let subscribed = false

  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (!isTwapMessage(message)) return
    if (!matchesSubscription(message, NOTIFICATIONS_SUBSCRIPTION_ID)) return
    if (!settings.enabled) return

    const p = message.payload
    const now = Date.now()
    const kind: TwapNotificationKind =
      message.type === 'twap.started'
        ? 'started'
        : message.type === 'twap.milestone'
          ? 'milestone'
          : message.type === 'twap.finished'
            ? 'finished'
            : 'terminated'
    const milestone = typeof p.milestone === 'number' ? p.milestone : null

    if (kind === 'milestone' && milestone !== null && milestone >= 100) return

    const item: TwapNotification = {
      id: `${kind}:${p.twap_id}:${milestone ?? ''}:${now}`,
      kind,
      exchange: p.exchange,
      marketType: p.market_type,
      baseAsset: p.coin,
      symbol: `${p.coin}USD`,
      side: normalizeSide(p.side),
      sz: p.sz,
      executedSz: p.executed_sz,
      totalNtl: p.total_ntl,
      executedNtl: p.executed_ntl,
      minutes: p.minutes,
      milestone,
      receivedAt: now,
    }

    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) next.length = MAX_NOTIFICATIONS
    notifications.value = next
    play('twap')
  })

  let lastMinAmount = -1

  const syncSubscription = (): void => {
    if (status.value !== 'open') return
    if (settings.enabled) {
      const minAmount = settings.min_total_ntl_usd
      if (subscribed && minAmount === lastMinAmount) return
      for (const channel of TWAP_CHANNELS) {
        realtimeWsClient.send({
          type: 'subscribe',
          channel,
          subscription_id: NOTIFICATIONS_SUBSCRIPTION_ID,
          min_amount: minAmount,
        })
      }
      subscribed = true
      lastMinAmount = minAmount
    } else if (subscribed) {
      for (const channel of TWAP_CHANNELS) {
        realtimeWsClient.send({
          type: 'unsubscribe',
          channel,
          subscription_id: NOTIFICATIONS_SUBSCRIPTION_ID,
        })
      }
      subscribed = false
      lastMinAmount = -1
    }
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribed = false
    lastMinAmount = -1
    syncSubscription()
  })

  const stopMinAmountWatch = watch(
    () => settings.min_total_ntl_usd,
    () => syncSubscription(),
  )

  const stopEnabledWatch = watch(
    () => settings.enabled,
    () => syncSubscription(),
  )

  realtimeWsClient.connect()
  syncSubscription()

  onBeforeUnmount(() => {
    offStatus()
    offMessage()
    offOpen()
    stopMinAmountWatch()
    stopEnabledWatch()
  })

  const dismiss = (id: string): void => {
    notifications.value = notifications.value.filter((n) => n.id !== id)
  }

  const clear = (): void => {
    notifications.value = []
  }

  return {
    notifications,
    dismiss,
    clear,
  }
}
