import { onMounted, ref, type InjectionKey, type Ref } from 'vue'
import { apiClient } from '@/shared/api'
import type { Alert } from '@/shared/api/types'

export interface ActiveAlertsAPI {
  alerts: Ref<Alert[]>
  refresh: () => Promise<void>
  add: (alert: Alert) => void
  remove: (id: string) => void
}

export const ACTIVE_ALERTS_KEY: InjectionKey<ActiveAlertsAPI> = Symbol('activeAlerts')

export const useActiveAlerts = (): ActiveAlertsAPI => {
  const alerts = ref<Alert[]>([])

  const refresh = async (): Promise<void> => {
    try {
      const resp = await apiClient.listAlerts({ limit: 100, status: 'active' })
      alerts.value = resp.items
    } catch (e) {
      console.error('load active alerts failed', e)
    }
  }

  const add = (alert: Alert): void => {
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

  return { alerts, refresh, add, remove }
}
