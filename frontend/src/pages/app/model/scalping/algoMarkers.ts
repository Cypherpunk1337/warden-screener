import type { AlgoSeriesEntry } from '@/shared/ui/candles-chart/model/algoSeriesMarker'
import { formatVolumeShort } from '../format'
import { algoTypeLabel, type ScalpingAlgoPrint } from './useScalpingAlgo'

export const buildAlgoSeriesEntry = (
  id: string,
  side: 'buy' | 'sell',
  pattern: string,
  prints: ScalpingAlgoPrint[],
): AlgoSeriesEntry | null => {
  if (prints.length === 0) return null

  const points = prints
    .map((print) => ({ timeMs: print.timeMs, price: print.price }))
    .sort((left, right) => left.timeMs - right.timeMs)

  const median = prints.map((print) => print.notional).sort((left, right) => left - right)
  const mid = Math.floor(median.length / 2)
  const avgNotional = median.length % 2 === 1
    ? median[mid]
    : (median[mid - 1] + median[mid]) / 2

  return {
    id,
    side,
    labelLines: [
      algoTypeLabel(side, pattern),
      `${prints.length} сд.`,
      `$${formatVolumeShort(avgNotional)}`,
    ],
    points,
  }
}

export const sameAlgoSeriesEntries = (left: AlgoSeriesEntry[], right: AlgoSeriesEntry[]): boolean =>
  left.length === right.length
  && left.every((entry, index) => entry.id === right[index].id
    && entry.side === right[index].side
    && entry.points.length === right[index].points.length
    && entry.labelLines.join() === right[index].labelLines.join())
