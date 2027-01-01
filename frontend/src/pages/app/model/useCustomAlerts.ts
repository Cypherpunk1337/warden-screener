import { ref } from 'vue'
import { apiClient } from '@/shared/api'
import type {
  CustomAlert,
  CustomAlertCatalog,
  CustomAlertPayload,
  CustomAlertPreset,
} from '@/shared/api/types'

const emptyCatalog: CustomAlertCatalog = {
  metrics: [],
  windows: [],
  markets: [],
  ops: {},
  op_descriptions: {},
  directions: [],
  symbol_level_metrics: [],
  direction_metrics: [],
  presets: [],
  conditions_limit: 1,
  cooldown_min_sec: 60,
  max_per_hour: 0,
  incomplete_windows: {},
  base_assets_max: 0,
  name_max_len: 60,
}

export const DEFAULT_CUSTOM_ALERT_SOUND_ID = 'sound-10'

export const useCustomAlerts = () => {
  const catalog = ref<CustomAlertCatalog>(emptyCatalog)
  const alerts = ref<CustomAlert[]>([])
  const loading = ref(false)
  const saving = ref(false)
  const error = ref<string | null>(null)
  const loaded = ref(false)

  const load = async (): Promise<void> => {
    if (loading.value) return
    loading.value = true
    error.value = null
    try {
      const [catalogResponse, listResponse] = await Promise.all([
        apiClient.getCustomAlertCatalog(),
        apiClient.listCustomAlerts(),
      ])
      catalog.value = catalogResponse
      alerts.value = listResponse.items ?? []
      loaded.value = true
    } catch {
      error.value = 'Не удалось загрузить алерты'
    } finally {
      loading.value = false
    }
  }

  const create = async (payload: CustomAlertPayload): Promise<boolean> => {
    saving.value = true
    error.value = null
    try {
      const created = await apiClient.createCustomAlert(payload)
      alerts.value = [created, ...alerts.value]
      return true
    } catch (e) {
      error.value = e instanceof Error ? e.message : 'Не удалось создать алерт'
      return false
    } finally {
      saving.value = false
    }
  }

  const update = async (id: string, payload: CustomAlertPayload): Promise<boolean> => {
    saving.value = true
    error.value = null
    try {
      const updated = await apiClient.updateCustomAlert(id, payload)
      alerts.value = alerts.value.map((a) => (a.id === id ? updated : a))
      return true
    } catch (e) {
      error.value = e instanceof Error ? e.message : 'Не удалось сохранить алерт'
      return false
    } finally {
      saving.value = false
    }
  }

  const remove = async (id: string): Promise<void> => {
    error.value = null
    try {
      await apiClient.deleteCustomAlert(id)
      alerts.value = alerts.value.filter((a) => a.id !== id)
    } catch {
      error.value = 'Не удалось удалить алерт'
    }
  }

  const toggleEnabled = async (alert: CustomAlert): Promise<void> => {
    await update(alert.id, {
      name: alert.name,
      markets: alert.markets,
      base_assets: alert.base_assets,
      excluded_base_assets: alert.excluded_base_assets,
      logic: alert.logic,
      conditions: alert.conditions,
      min_volume24h_usd: alert.min_volume24h_usd,
      cooldown_sec: alert.cooldown_sec,
      telegram_enabled: alert.telegram_enabled,
      tg_chart_enabled: alert.tg_chart_enabled,
      tg_chart_interval: alert.tg_chart_interval,
      sound_id: alert.sound_id,
      repeat_while_active: alert.repeat_while_active,
      open_tigertrade: alert.open_tigertrade,
      open_vataga: alert.open_vataga,
      tigertrade_link_group: alert.tigertrade_link_group,
      enabled: !alert.enabled,
    })
  }

  const fromPreset = (preset: CustomAlertPreset): CustomAlertPayload => ({
    name: preset.name,
    markets: catalog.value.markets.map((m) => m.market),
    base_assets: [],
    excluded_base_assets: [],
    logic: preset.logic,
    conditions: preset.conditions,
    min_volume24h_usd: preset.min_volume24h_usd,
    cooldown_sec: preset.cooldown_sec,
    telegram_enabled: false,
    tg_chart_enabled: false,
    tg_chart_interval: '1m',
    sound_id: DEFAULT_CUSTOM_ALERT_SOUND_ID,
    repeat_while_active: false,
    open_tigertrade: false,
    open_vataga: false,
    tigertrade_link_group: '',
    enabled: true,
  })

  return {
    catalog,
    alerts,
    loading,
    saving,
    error,
    loaded,
    load,
    create,
    update,
    remove,
    toggleEnabled,
    fromPreset,
  }
}
