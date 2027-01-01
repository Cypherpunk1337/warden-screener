import { onBeforeUnmount, shallowRef } from 'vue'
import type { InjectionKey, ShallowRef } from 'vue'
import {
  realtimeWsClient,
  type RdsCustomAlertDetail,
  type RdsCustomAlertMutedPayload,
  type RdsCustomAlertTriggeredPayload,
  type RealtimeIncomingMessage,
} from '@/shared/ws'
import { useCustomAlertOpenSettings } from './useCustomAlertOpenSettings'
import { useNotificationSound } from './useNotificationSound'

export interface CustomAlertNotification {
  id: string
  alertId: string
  name: string
  symbol: string
  baseAsset: string
  exchange: string
  market: string
  price: number
  values: Record<string, number>
  ratios: Record<string, number>
  sides: Record<string, string>
  details: RdsCustomAlertDetail[]
  soundId: string
  openTigerTrade: boolean
  openVataga: boolean
  linkGroup: string
  mutedLimit: number | null
  triggeredAt: number
  receivedAt: number
}

const isCustomAlertMuted = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'custom_alert.muted'; payload: RdsCustomAlertMutedPayload } =>
  msg.type === 'custom_alert.muted' && typeof (msg as Record<string, unknown>).payload === 'object'

const isCustomAlertTriggered = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'custom_alert.triggered'; payload: RdsCustomAlertTriggeredPayload } =>
  msg.type === 'custom_alert.triggered' && typeof (msg as Record<string, unknown>).payload === 'object'

const MAX_NOTIFICATIONS = 50
const MAX_TRIGGERED_ROWS = 200

export const CustomAlertTriggeredKey: InjectionKey<ShallowRef<CustomAlertNotification[]>> =
  Symbol('custom-alert-triggered')

export const useRealtimeCustomAlerts = (options?: {
  onAutoOpen?: (notification: CustomAlertNotification) => void
}) => {
  const notifications = shallowRef<CustomAlertNotification[]>([])
  const triggered = shallowRef<CustomAlertNotification[]>([])
  const { play, playSound } = useNotificationSound()
  const { settings: openSettings } = useCustomAlertOpenSettings()

  let lastAutoOpenAt = 0

  const pushNotification = (item: CustomAlertNotification): void => {
    const next = [item, ...notifications.value]
    if (next.length > MAX_NOTIFICATIONS) {
      next.length = MAX_NOTIFICATIONS
    }
    notifications.value = next
  }

  const pushTriggered = (item: CustomAlertNotification): void => {
    const next = [item, ...triggered.value]
    if (next.length > MAX_TRIGGERED_ROWS) {
      next.length = MAX_TRIGGERED_ROWS
    }
    triggered.value = next
  }

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isCustomAlertMuted(message)) {
      const m = message.payload
      pushNotification({
        id: `custom_alert_muted:${m.alert_id}:${Date.now()}`,
        alertId: m.alert_id,
        name: m.name,
        symbol: '',
        baseAsset: '',
        exchange: '',
        market: '',
        price: 0,
        values: {},
        ratios: {},
        sides: {},
        details: [],
        soundId: '',
        openTigerTrade: false,
        openVataga: false,
        linkGroup: '',
        mutedLimit: m.limit,
        triggeredAt: Date.now(),
        receivedAt: Date.now(),
      })
      return
    }
    if (!isCustomAlertTriggered(message)) return

    const p = message.payload
    const item: CustomAlertNotification = {
      id: `custom_alert:${p.event_id}`,
      alertId: p.alert_id,
      name: p.name,
      symbol: p.symbol,
      baseAsset: p.base_asset || p.symbol,
      exchange: p.exchange,
      market: p.market,
      price: p.price,
      values: p.values,
      ratios: p.ratios ?? {},
      sides: p.sides ?? {},
      details: p.details ?? [],
      soundId: p.sound_id ?? '',
      openTigerTrade: p.open_tigertrade ?? false,
      openVataga: p.open_vataga ?? false,
      linkGroup: p.tigertrade_link_group ?? '',
      mutedLimit: null,
      triggeredAt: new Date(p.triggered_at).getTime(),
      receivedAt: Date.now(),
    }

    pushNotification(item)
    pushTriggered(item)

    if (item.openTigerTrade || item.openVataga) {
      const now = Date.now()
      if (now - lastAutoOpenAt >= openSettings.openCooldownSec * 1000) {
        lastAutoOpenAt = now
        options?.onAutoOpen?.(item)
      }
    }

    if (item.soundId) {
      playSound(item.soundId)
      return
    }
    play('alert')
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

  return {
    notifications,
    triggered,
    dismiss,
    clear,
  }
}
