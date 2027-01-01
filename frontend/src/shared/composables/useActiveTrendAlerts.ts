import { onBeforeUnmount, onMounted, ref, type InjectionKey, type Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { TrendAlert } from '@/shared/api/types'
import { realtimeWsClient } from '@/shared/ws'

export interface ActiveTrendAlertsAPI {
  alerts: Ref<TrendAlert[]>
  isLoaded: Ref<boolean>
  refresh: () => Promise<void>
  add: (alert: TrendAlert) => void
  remove: (id: string) => void
}

export const ACTIVE_TREND_ALERTS_KEY: InjectionKey<ActiveTrendAlertsAPI> = Symbol('activeTrendAlerts')

export const useActiveTrendAlerts = (): ActiveTrendAlertsAPI => {
  const alerts = ref<TrendAlert[]>([])
  const isLoaded = ref(false)

  const refresh = async (): Promise<void> => {
    try {
      const resp = await apiClient.listTrendAlerts({ limit: 100, status: 'active' })
      alerts.value = resp.items
    } catch (e) {
      console.error('load active trend alerts failed', e)
    } finally {
      isLoaded.value = true
    }
  }

  const add = (alert: TrendAlert): void => {
    const idx = alerts.value.findIndex((a) => a.id === alert.id)
    if (idx === -1) {
      alerts.value = [...alerts.value, alert]
    } else {
      const next = [...alerts.value]
      next[idx] = alert
      alerts.value = next
    }
  }

  const remove = (id: string): void => {
    alerts.value = alerts.value.filter((a) => a.id !== id)
  }

  onMounted(() => {
    void refresh()
  })

  const offWsMessage = realtimeWsClient.onMessage((message) => {
    if (message.type !== 'trend_alert.triggered') return
    const payload = (message as { payload?: { alert_id?: string } }).payload
    const alertId = payload?.alert_id
    if (!alertId) return
    remove(alertId)
  }, ['trend_alert.triggered'])

  onBeforeUnmount(() => {
    offWsMessage()
  })

  return { alerts, isLoaded, refresh, add, remove }
}
