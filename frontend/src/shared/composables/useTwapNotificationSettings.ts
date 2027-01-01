import { reactive } from 'vue'
import { commitSectionDraft, recordDraftOrigin } from '@/shared/settings'
import { useAlertPreferences } from './useAlertPreferences'

export interface TwapNotificationSettings {
  enabled: boolean
  min_total_ntl_usd: number
}

const { settings: alertPreferences } = useAlertPreferences()

const state = reactive<TwapNotificationSettings>({
  get enabled() {
    return alertPreferences.twap_enabled
  },
  set enabled(value: boolean) {
    alertPreferences.twap_enabled = value
  },
  get min_total_ntl_usd() {
    return alertPreferences.twap_min_ntl_usd
  },
  set min_total_ntl_usd(value: number) {
    alertPreferences.twap_min_ntl_usd = value
  },
})

const createDraft = (): TwapNotificationSettings => recordDraftOrigin('alerts', reactive({
  enabled: state.enabled,
  min_total_ntl_usd: state.min_total_ntl_usd,
}))

const commitDraft = (draft: TwapNotificationSettings): void => commitSectionDraft('alerts', draft, () => {
  state.enabled = draft.enabled
  state.min_total_ntl_usd = draft.min_total_ntl_usd
})

export const useTwapNotificationSettings = () => ({
  settings: state,
  createDraft,
  commitDraft,
})
