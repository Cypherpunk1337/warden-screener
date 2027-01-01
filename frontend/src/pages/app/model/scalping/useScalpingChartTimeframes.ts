import { syncedReactive } from '@/shared/settings'
import type { Timeframe } from '../state'
import { isScalpingTimeframe } from './timeframes'

const STORAGE_KEY = 'ScalpingChartTimeframes'

const parse = (parsed: unknown): Record<string, Timeframe> => {
  try {
    if (typeof parsed !== 'object' || parsed === null) return {}
    const out: Record<string, Timeframe> = {}
    for (const [slotId, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (isScalpingTimeframe(value)) out[slotId] = value
    }
    return out
  } catch {
    return {}
  }
}

const state = syncedReactive<Record<string, Timeframe>>({ name: 'scalpingChartTimeframes', legacyKey: STORAGE_KEY, parse })

export const useScalpingChartTimeframes = () => ({
  read: (slotId: string, fallback: Timeframe): Timeframe => state[slotId] ?? fallback,
  write: (slotId: string, timeframe: Timeframe): void => {
    state[slotId] = timeframe
  },
})
