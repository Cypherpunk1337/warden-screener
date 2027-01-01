import { syncedReactive } from '@/shared/settings'

const DEFAULT_OPEN_COOLDOWN_SEC = 10

export interface CustomAlertOpenSettings {
  openCooldownSec: number
}

const STORAGE_KEY = 'CustomAlertOpenSettings'

const createDefaults = (): CustomAlertOpenSettings => ({
  openCooldownSec: DEFAULT_OPEN_COOLDOWN_SEC,
})

const parse = (raw: unknown): CustomAlertOpenSettings => {
  try {
    if (!raw || typeof raw !== 'object') return createDefaults()
    const parsed = raw as Partial<CustomAlertOpenSettings>
    const defaults = createDefaults()
    const cooldown = Number(parsed.openCooldownSec)
    return {
      openCooldownSec: Number.isFinite(cooldown) && cooldown >= 0 ? Math.floor(cooldown) : defaults.openCooldownSec,
    }
  } catch {
    return createDefaults()
  }
}

const state = syncedReactive<CustomAlertOpenSettings>({ name: 'customAlertOpen', legacyKey: STORAGE_KEY, parse })

export const useCustomAlertOpenSettings = () => ({
  settings: state,
})
