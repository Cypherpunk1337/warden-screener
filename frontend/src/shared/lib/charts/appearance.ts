import { syncedReactive } from '@/shared/settings'

export interface ChartAppearance {
  upColor: string
  downColor: string
  wickUpColor: string
  wickDownColor: string
  borderUpColor: string
  borderDownColor: string
  priceLineUpColor: string
  priceLineDownColor: string
  backgroundColor: string
  levelColor: string
}

export const DEFAULT_CHART_APPEARANCE: ChartAppearance = {
  upColor: '#2fae6b',
  downColor: '#d95555',
  wickUpColor: '#2fae6b',
  wickDownColor: '#d95555',
  borderUpColor: '#2fae6b',
  borderDownColor: '#d95555',
  priceLineUpColor: '#22c55e',
  priceLineDownColor: '#ef4444',
  backgroundColor: '#16181c',
  levelColor: '#b3b3b3',
}

export const CHART_APPEARANCE_KEYS = Object.keys(DEFAULT_CHART_APPEARANCE) as (keyof ChartAppearance)[]

const STORAGE_KEY = 'chart_appearance'

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/

const parseStored = (raw: unknown): ChartAppearance => {
  const result = { ...DEFAULT_CHART_APPEARANCE }
  try {
    const parsed = raw
    if (typeof parsed !== 'object' || parsed === null) return result
    for (const key of CHART_APPEARANCE_KEYS) {
      const value = (parsed as Record<string, unknown>)[key]
      if (typeof value === 'string' && HEX_COLOR_RE.test(value)) result[key] = value
    }
  } catch {
    return result
  }
  return result
}

const appearance = syncedReactive<ChartAppearance>({ name: 'chartAppearance', legacyKey: STORAGE_KEY, parse: parseStored })

export const useChartAppearance = () => {
  const setAppearance = (next: ChartAppearance): void => {
    Object.assign(appearance, next)
  }

  return { appearance, setAppearance }
}
