import { onSectionApplied, readLegacyJson, syncedRef, toJson } from '@/shared/settings'

const SETTINGS_STORAGE_KEY = 'Settings'
const DEVICE_KEYS: readonly string[] = ['home_exchange', 'grid']

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const readLocal = (): Record<string, unknown> => {
  const parsed = readLegacyJson(SETTINGS_STORAGE_KEY)
  return isRecord(parsed) ? parsed : {}
}

const writeLocal = (settings: Record<string, unknown>): void => {
  try {
    localStorage.setItem(SETTINGS_STORAGE_KEY, JSON.stringify(settings))
  } catch {
    return
  }
}

const accountPart = (settings: Record<string, unknown>): Record<string, unknown> => {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(settings)) {
    if (!DEVICE_KEYS.includes(key)) out[key] = value
  }
  return out
}

const devicePart = (settings: Record<string, unknown>): Record<string, unknown> => {
  const out: Record<string, unknown> = {}
  for (const key of DEVICE_KEYS) {
    if (key in settings) out[key] = settings[key]
  }
  return out
}

const appSettings = syncedRef<Record<string, unknown>>({
  name: 'app',
  parse: (raw) => (isRecord(raw) ? accountPart(raw) : {}),
  readLegacy: () => {
    const account = accountPart(readLocal())
    return Object.keys(account).length > 0 ? toJson(account) : undefined
  },
  writeLegacy: (value) => writeLocal({ ...devicePart(readLocal()), ...value }),
})

export const loadSettingsRecord = (): Record<string, unknown> => ({ ...devicePart(readLocal()), ...appSettings.value })

export const persistSettingsRecord = (settings: Record<string, unknown>): void => {
  writeLocal({ ...accountPart(readLocal()), ...devicePart(settings) })
  appSettings.value = accountPart(settings)
}

export const onAppSettingsApplied = (handler: () => void): (() => void) => onSectionApplied('app', handler)
