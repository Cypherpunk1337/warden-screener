import { reactive, watch } from 'vue'

export interface ChartLayoutSettings {
  scaleMarginTopPercent: number
  scaleMarginBottomPercent: number
  rightOffsetBars: number
  barSpacingPx: number
}

export const DEFAULT_CHART_LAYOUT: ChartLayoutSettings = {
  scaleMarginTopPercent: 20,
  scaleMarginBottomPercent: 20,
  rightOffsetBars: 5,
  barSpacingPx: 4,
}

export const CHART_LAYOUT_LIMITS: Record<keyof ChartLayoutSettings, { min: number; max: number }> = {
  scaleMarginTopPercent: { min: 0, max: 80 },
  scaleMarginBottomPercent: { min: 0, max: 80 },
  rightOffsetBars: { min: 0, max: 100 },
  barSpacingPx: { min: 1, max: 50 },
}

export const CHART_LAYOUT_KEYS = Object.keys(DEFAULT_CHART_LAYOUT) as (keyof ChartLayoutSettings)[]

const STORAGE_KEY = 'chart_layout'

export const clampChartLayoutValue = (key: keyof ChartLayoutSettings, value: number): number => {
  const limits = CHART_LAYOUT_LIMITS[key]
  if (!Number.isFinite(value)) return DEFAULT_CHART_LAYOUT[key]
  return Math.min(limits.max, Math.max(limits.min, Math.round(value)))
}

const readStored = (): ChartLayoutSettings => {
  const result = { ...DEFAULT_CHART_LAYOUT }
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return result
    const parsed: unknown = JSON.parse(raw)
    if (typeof parsed !== 'object' || parsed === null) return result
    for (const key of CHART_LAYOUT_KEYS) {
      const value = (parsed as Record<string, unknown>)[key]
      if (typeof value === 'number') result[key] = clampChartLayoutValue(key, value)
    }
  } catch {
    return result
  }
  if (result.scaleMarginTopPercent + result.scaleMarginBottomPercent > 90) {
    result.scaleMarginTopPercent = DEFAULT_CHART_LAYOUT.scaleMarginTopPercent
    result.scaleMarginBottomPercent = DEFAULT_CHART_LAYOUT.scaleMarginBottomPercent
  }
  return result
}

const writeStored = (state: ChartLayoutSettings): void => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state))
  } catch {
    return
  }
}

const layout = reactive<ChartLayoutSettings>(readStored())

watch(layout, (next) => writeStored(next))

export const useChartLayout = () => {
  const setLayout = (next: ChartLayoutSettings): void => {
    const normalized: ChartLayoutSettings = {
      scaleMarginTopPercent: clampChartLayoutValue('scaleMarginTopPercent', next.scaleMarginTopPercent),
      scaleMarginBottomPercent: clampChartLayoutValue('scaleMarginBottomPercent', next.scaleMarginBottomPercent),
      rightOffsetBars: clampChartLayoutValue('rightOffsetBars', next.rightOffsetBars),
      barSpacingPx: clampChartLayoutValue('barSpacingPx', next.barSpacingPx),
    }
    if (normalized.scaleMarginTopPercent + normalized.scaleMarginBottomPercent > 90) {
      normalized.scaleMarginBottomPercent = Math.max(0, 90 - normalized.scaleMarginTopPercent)
    }
    Object.assign(layout, normalized)
  }

  return { layout, setLayout }
}
