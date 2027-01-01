import { reactive, watch } from 'vue'

export interface DensityNotificationSettings {
  base_tier: boolean
  tier_1: boolean
  tier_2: boolean
}

const STORAGE_KEY = 'DensityNotificationSettings'

const KEYS = ['base_tier', 'tier_1', 'tier_2'] as const

const createDefaults = (): DensityNotificationSettings => ({
  base_tier: false,
  tier_1: false,
  tier_2: false,
})

const clone = (src: DensityNotificationSettings): DensityNotificationSettings => ({ ...src })

const load = (): DensityNotificationSettings => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return createDefaults()
    const parsed = JSON.parse(raw) as DensityNotificationSettings
    const defaults = createDefaults()
    for (const key of KEYS) {
      if (typeof parsed[key] !== 'boolean') {
        parsed[key] = defaults[key]
      }
    }
    return parsed
  } catch {
    return createDefaults()
  }
}

const state = reactive<DensityNotificationSettings>(load())

watch(state, (val) => {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(val))
}, { deep: true })

const createDraft = (): DensityNotificationSettings => reactive(clone(state))

const commitDraft = (draft: DensityNotificationSettings): void => {
  for (const key of KEYS) {
    state[key] = draft[key]
  }
}

export const useDensityNotificationSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
