import { computed, toValue } from 'vue'
import type { ComputedRef, MaybeRefOrGetter } from 'vue'
import type { Exchange } from '@/shared/api'
import type { ScalpingChartSlot } from './mock'

export interface ScalpingChartQueueRow {
  id: string
  symbol: string
  chartExchange?: Exchange
}

export const useScalpingChartQueue = (
  rows: ComputedRef<ScalpingChartQueueRow[]>,
  slotsSource: MaybeRefOrGetter<ScalpingChartSlot[]>,
): ComputedRef<(ScalpingChartSlot | null)[]> => computed(() => {
  const slots = toValue(slotsSource)
  const seen = new Set<string>()
  const filled: ScalpingChartSlot[] = []
  for (const row of rows.value) {
    if (!row.chartExchange) continue
    const baseAsset = row.symbol.toUpperCase()
    const marketKey = `${row.chartExchange}:${baseAsset}`
    if (seen.has(marketKey)) continue
    seen.add(marketKey)
    const template = slots[filled.length]
    if (!template) break
    filled.push({ ...template, exchange: row.chartExchange, baseAsset, eventId: row.id })
    if (filled.length === slots.length) break
  }
  return slots.map((_, index) => filled[index] ?? null)
})
