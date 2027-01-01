import type { EventMergeSettings } from '@/shared/composables/useEventMergeSettings'
import type { ScalpingEventRow } from './mock'

export const mergeScalpingImpulseRows = (
  rows: ScalpingEventRow[],
  settings: EventMergeSettings,
): ScalpingEventRow[] => {
  if (!settings.enabled) return rows
  const result: ScalpingEventRow[] = []
  const primary = settings.primary_exchange === 'bybit_linear' ? 'bybit_futures' : settings.primary_exchange
  const windowMs = settings.window_sec * 1000

  for (const row of rows) {
    let twin: ScalpingEventRow | undefined
    for (let index = result.length - 1; index >= 0; index -= 1) {
      const existing = result[index]
      if (existing.ts === undefined || row.ts === undefined) continue
      if (existing.ts - row.ts > windowMs) break
      if (
        existing.symbol.toUpperCase() === row.symbol.toUpperCase()
        && existing.market === row.market
        && existing.type === row.type
        && existing.accent === row.accent
        && Math.abs(existing.ts - row.ts) <= windowMs
        && !(existing.mergedExchanges ?? [existing.exchange]).includes(row.exchange)
      ) {
        twin = existing
        break
      }
    }
    if (!twin) {
      result.push({ ...row, mergedExchanges: [row.exchange] })
      continue
    }
    const mergedExchanges = [...(twin.mergedExchanges ?? [twin.exchange]), row.exchange]
    if (row.chartExchange === primary && twin.chartExchange !== primary) {
      const { id } = twin
      Object.assign(twin, row, { id })
    }
    twin.mergedExchanges = mergedExchanges
  }

  return result
}
