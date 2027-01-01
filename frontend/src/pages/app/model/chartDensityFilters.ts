import { shallowRef } from 'vue'
import type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'

export type ChartDensityFilter = (items: CandlesChartDensityInput[]) => CandlesChartDensityInput[]

const filtersByKey = shallowRef<Record<string, ChartDensityFilter>>({})

export const setChartDensityFilter = (key: string, filter: ChartDensityFilter | null): void => {
  if (filter === null) {
    if (filtersByKey.value[key] === undefined) return
    const next = { ...filtersByKey.value }
    delete next[key]
    filtersByKey.value = next
    return
  }
  filtersByKey.value = { ...filtersByKey.value, [key]: filter }
}

export const readChartDensityFilter = (key: string): ChartDensityFilter | null =>
  filtersByKey.value[key] ?? null
