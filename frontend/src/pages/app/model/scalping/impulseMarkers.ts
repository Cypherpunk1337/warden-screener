import type { SeriesMarker, Time } from 'lightweight-charts'
import type { Exchange } from '@/shared/api'
import type { CandlesChartImpulseBoxInput } from '@/shared/lib/charts/controller'
import type { ScalpingEventRow } from './mock'

const toImpulseBox = (row: ScalpingEventRow): CandlesChartImpulseBoxInput | null => {
  if (row.ts === undefined) return null
  const basePrice = row.basePrice
  const impulsePrice = row.impulsePrice
  if (basePrice === undefined || impulsePrice === undefined || basePrice <= 0 || impulsePrice <= 0) return null
  return {
    time: Math.floor(row.ts / 1000),
    direction: row.direction === 'short' ? 'short' : 'long',
    basePrice,
    impulsePrice,
    percent: row.percentValue ?? 0,
    netVolume: row.netVolume ?? null,
  }
}

export const buildImpulseMarkers = (
  rows: ScalpingEventRow[],
  exchange: Exchange,
  baseAsset: string,
  colors: { upColor: string; downColor: string },
): { markers: SeriesMarker<Time>[]; boxes: CandlesChartImpulseBoxInput[] } => {
  const asset = baseAsset.toUpperCase()
  const bySecond = new Map<number, SeriesMarker<Time>>()
  const boxes: CandlesChartImpulseBoxInput[] = []
  for (const row of rows) {
    if (row.symbol.toUpperCase() !== asset || row.ts === undefined) continue
    if (row.chartExchange !== exchange) continue
    if (row.kind === 'bigtrade') {
      const box = toImpulseBox(row)
      if (box) boxes.push(box)
      continue
    }
    const eventSecond = Math.floor(row.ts / 1000)
    const isLong = row.accent !== 'down'
    bySecond.set(eventSecond, {
      time: eventSecond as Time,
      position: isLong ? 'belowBar' : 'aboveBar',
      shape: isLong ? 'arrowUp' : 'arrowDown',
      color: isLong ? colors.upColor : colors.downColor,
      text: `${row.type} ${row.value}`,
    })
  }
  return {
    markers: Array.from(bySecond.values()).sort((left, right) => Number(left.time) - Number(right.time)),
    boxes: boxes.sort((left, right) => left.time - right.time),
  }
}

export const sameImpulseMarkers = (left: SeriesMarker<Time>[], right: SeriesMarker<Time>[]): boolean =>
  left.length === right.length
  && left.every((marker, index) => marker.time === right[index].time
    && marker.text === right[index].text
    && marker.color === right[index].color)
