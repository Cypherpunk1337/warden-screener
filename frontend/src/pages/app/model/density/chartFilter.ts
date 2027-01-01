import type { CandlesChartDensityInput } from '@/shared/ui/candles-chart/model/densityAnnotations'
import { DENSITY_CLASS_LABELS, DENSITY_CLUSTER_CLASS_LABELS, passesDensityLifetime, type DensitySettings } from './settings'
import { withinDensityDistance, type DensityTierMatch, type DensityView } from './view'

const matchChartDensity = (item: CandlesChartDensityInput, view: DensityView, nowSec: number): DensityTierMatch | null => {
  if (!withinDensityDistance(item.distancePercent, view)) return null
  if (!passesDensityLifetime(item.firstSeenAt, view.minLifetimeSec, nowSec)) return null
  return view.classify({
    exchange: item.exchange,
    marketType: item.marketType,
    baseAsset: item.baseAsset,
    volumeUsdt: item.notionalUsd ?? 0,
    baseSize: item.baseSize,
    sizeClass: item.sizeClass,
    isCluster: item.priceFrom !== null,
  })
}

const coveredByCluster = (item: CandlesChartDensityInput, clusters: CandlesChartDensityInput[]): boolean =>
  item.priceFrom === null && clusters.some((cluster) =>
    cluster.exchange === item.exchange
    && cluster.marketType === item.marketType
    && cluster.side === item.side
    && cluster.priceFrom !== null
    && cluster.priceTo !== null
    && item.price >= cluster.priceFrom
    && item.price <= cluster.priceTo)

const withoutCovered = (items: CandlesChartDensityInput[]): CandlesChartDensityInput[] => {
  const clusters = items.filter((item) => item.priceFrom !== null)
  return clusters.length === 0 ? items : items.filter((item) => !coveredByCluster(item, clusters))
}

export const applyDensityView = (
  items: CandlesChartDensityInput[],
  view: DensityView,
): CandlesChartDensityInput[] => {
  const nowSec = Date.now() / 1000
  const visible: CandlesChartDensityInput[] = []
  for (const item of items) {
    const match = matchChartDensity(item, view, nowSec)
    if (!match) continue
    visible.push(match.multiplier === null
      ? { ...item, color: match.color, sizeLabel: match.label.toLowerCase() }
      : { ...item, color: match.color, sizeLabel: match.label.toLowerCase(), ratio: match.multiplier, ratioBasis: 'base' })
  }
  return withoutCovered(visible)
}

export const colorDensities = (
  items: CandlesChartDensityInput[],
  settings: DensitySettings,
): CandlesChartDensityInput[] =>
  withoutCovered(items).flatMap((item) => (item.sizeClass
    ? [{ ...item, color: settings.classColors[item.sizeClass], sizeLabel: (item.priceFrom !== null ? DENSITY_CLUSTER_CLASS_LABELS : DENSITY_CLASS_LABELS)[item.sizeClass].toLowerCase() }]
    : []))
