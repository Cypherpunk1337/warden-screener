import { shallowRef } from 'vue'
import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'

const entriesByKey = shallowRef<Record<string, AlgoSeriesEntry[]>>({})

export const chartAlgoSeriesKey = (exchange: string, symbol: string): string =>
  `${exchange}:${symbol.toUpperCase()}`

export const setChartAlgoSeries = (key: string, entries: AlgoSeriesEntry[]): void => {
  const current = entriesByKey.value[key]
  if (entries.length === 0) {
    if (current === undefined) return
    const next = { ...entriesByKey.value }
    delete next[key]
    entriesByKey.value = next
    return
  }
  entriesByKey.value = { ...entriesByKey.value, [key]: entries }
}

export const readChartAlgoSeries = (key: string): AlgoSeriesEntry[] =>
  entriesByKey.value[key] ?? []
