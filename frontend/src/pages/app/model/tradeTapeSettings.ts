import { syncedReactive } from '@/shared/settings'

export interface TradeTapeSettings {
  volumeInUsd: boolean
}

const parse = (raw: unknown): TradeTapeSettings => ({
  volumeInUsd: typeof raw === 'object' && raw !== null && (raw as { volumeInUsd?: unknown }).volumeInUsd === true,
})

export const tradeTapeSettings = syncedReactive<TradeTapeSettings>({ name: 'tradeTape', legacyKey: 'trade_tape_settings_v1', parse })
