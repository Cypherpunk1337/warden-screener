import { shallowRef } from 'vue'
import type { SeriesMarker, Time } from 'lightweight-charts'

const markersByKey = shallowRef<Record<string, SeriesMarker<Time>[]>>({})

export const chartImpulseMarkerKey = (exchange: string, symbol: string): string =>
  `${exchange}:${symbol.toUpperCase()}`

export const setChartImpulseMarkers = (key: string, markers: SeriesMarker<Time>[]): void => {
  const current = markersByKey.value[key]
  if (markers.length === 0) {
    if (current === undefined) return
    const next = { ...markersByKey.value }
    delete next[key]
    markersByKey.value = next
    return
  }
  markersByKey.value = { ...markersByKey.value, [key]: markers }
}

export const readChartImpulseMarkers = (key: string): SeriesMarker<Time>[] =>
  markersByKey.value[key] ?? []
