import { reactive } from 'vue'
import { commitSectionDraft, recordDraftOrigin, syncedReactive } from '@/shared/settings'

export type NotificationSoundType =
  | 'impulse_aggtrade_long'
  | 'impulse_aggtrade_short'
  | 'impulse_kline_1m_long'
  | 'impulse_kline_1m_short'
  | 'impulse_kline_5m_long'
  | 'impulse_kline_5m_short'
  | 'density_appeared'
  | 'density_approach'
  | 'density_erosion'
  | 'alert'
  | 'twap'
  | 'uptick'

export const NONE_SOUND_ID = 'none'

export type NotificationSoundSelection = typeof NONE_SOUND_ID | string

export interface NotificationSoundSettings {
  enabled: boolean
  volume: number
  sounds: Record<NotificationSoundType, NotificationSoundSelection>
}

const STORAGE_KEY = 'NotificationSoundSettings'

export const NOTIFICATION_SOUND_TYPES: readonly NotificationSoundType[] = [
  'impulse_aggtrade_long',
  'impulse_aggtrade_short',
  'impulse_kline_1m_long',
  'impulse_kline_1m_short',
  'impulse_kline_5m_long',
  'impulse_kline_5m_short',
  'density_appeared',
  'density_approach',
  'density_erosion',
  'alert',
  'twap',
  'uptick',
]

const INITIAL_ENABLED = true
const INITIAL_VOLUME = 50

const createDefaults = (): NotificationSoundSettings => ({
  enabled: INITIAL_ENABLED,
  volume: INITIAL_VOLUME,
  sounds: {
    impulse_aggtrade_long: 'sound-1',
    impulse_aggtrade_short: 'sound-1',
    impulse_kline_1m_long: 'impulse-long',
    impulse_kline_1m_short: 'impulse-short',
    impulse_kline_5m_long: 'impulse-long',
    impulse_kline_5m_short: 'impulse-short',
    density_appeared: 'density-appeared',
    density_approach: 'density-close-to-price',
    density_erosion: 'density-decreasing-by-market-trades',
    alert: 'sound-7',
    twap: 'sound-2',
    uptick: 'uptick',
  },
})

const clampVolume = (value: unknown): number => {
  const num = Number(value)
  if (!Number.isFinite(num)) return INITIAL_VOLUME
  return Math.max(0, Math.min(100, Math.round(num)))
}

const clone = (src: NotificationSoundSettings): NotificationSoundSettings => ({
  enabled: src.enabled,
  volume: src.volume,
  sounds: { ...src.sounds },
})

const parse = (raw: unknown): NotificationSoundSettings => {
  try {
    if (!raw || typeof raw !== 'object') return createDefaults()
    const parsed = raw as Partial<NotificationSoundSettings>
    const defaults = createDefaults()
    const nextSounds: Record<NotificationSoundType, NotificationSoundSelection> = { ...defaults.sounds }
    if (parsed.sounds && typeof parsed.sounds === 'object') {
      for (const type of NOTIFICATION_SOUND_TYPES) {
        const value = (parsed.sounds as Record<string, unknown>)[type]
        if (typeof value === 'string' && value.length > 0) {
          nextSounds[type] = value
        }
      }
    }
    return {
      enabled: typeof parsed.enabled === 'boolean' ? parsed.enabled : defaults.enabled,
      volume: clampVolume(parsed.volume),
      sounds: nextSounds,
    }
  } catch {
    return createDefaults()
  }
}

const state = syncedReactive<NotificationSoundSettings>({ name: 'notificationSound', legacyKey: STORAGE_KEY, parse })

const createDraft = (): NotificationSoundSettings => recordDraftOrigin('notificationSound', reactive(clone(state)))

const commitDraft = (draft: NotificationSoundSettings): void => commitSectionDraft('notificationSound', draft, () => {
  state.enabled = draft.enabled
  state.volume = clampVolume(draft.volume)
  for (const type of NOTIFICATION_SOUND_TYPES) {
    state.sounds[type] = draft.sounds[type]
  }
})

export const useNotificationSoundSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
