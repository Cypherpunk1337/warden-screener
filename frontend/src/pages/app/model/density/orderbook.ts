import type { DensitySide } from '@/shared/api/types'
import type { RealtimeDensityItem } from '@/shared/composables/useRealtimeDensities'
import { getDensityMarketTypeLabel } from '@/shared/density'
import { DENSITY_EXCHANGES } from './exchanges'
import { passesDensityLifetime } from './settings'
import type { SymbolOverride } from './legacySettings'
import { withinDensityDistance, type DensityTierMatch, type DensityView } from './view'

export interface OrderbookCardRow {
  key: string
  volumeText: string
  volumeUsdt: number
  priceText: string
  distanceText: string
  side: DensitySide
  exchange: string
  marketType: string
  symbol: string
  exchangeLogo: string
  marketTypeLabel: string
  tierColor: string
  fillPercent: number
  lifetimeStartTs: number
  isCluster: boolean
  clusterRangeText: string
  clusterLevels: OrderbookClusterLevel[]
}

export interface OrderbookClusterLevel {
  priceText: string
  volumeText: string
}

export interface OrderbookCard {
  key: string
  baseAsset: string
  primarySymbol: string
  rows: OrderbookCardRow[]
  totalVolume: number
  maxClassRank: number
  favorite: boolean
}

export interface DensityLegacyCardContext {
  overrides: SymbolOverride[]
  selectedExchanges: string[]
  globalMinSizes: Record<string, number>
  globalTier1Multiplier: number
  globalTier2Multiplier: number
  serverBaseSizes: Map<string, number>
  serverDefaultBaseSize: number
}

export interface OrderbookCardsResult {
  cards: OrderbookCard[]
  rawCount: number
}

const exchangeLogoIndex = new Map<string, string>()
for (const ex of DENSITY_EXCHANGES) {
  exchangeLogoIndex.set(ex.id, ex.logo)
}

const formatVolume = (value: number): string => {
  if (!Number.isFinite(value)) return '—'
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(1)}B$`
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M$`
  if (value >= 1_000) return `${(value / 1_000).toFixed(1)}K$`
  return `${Math.round(value)}$`
}

const formatDistance = (value: number, side: 'bid' | 'ask'): string => {
  if (!Number.isFinite(value)) return '—'
  const prefix = side === 'ask' ? '+' : '-'
  return `${prefix}${Math.abs(value).toFixed(1)}%`
}

export const formatLifetime = (seconds: number): string => {
  if (seconds < 0) return '0s'
  if (seconds < 60) return `${Math.floor(seconds)}s`
  if (seconds < 3600) {
    const m = Math.floor(seconds / 60)
    const s = Math.floor(seconds % 60)
    return s > 0 ? `${m}m ${s}s` : `${m}m`
  }
  if (seconds < 86400) {
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    return m > 0 ? `${h}h ${m}m` : `${h}h`
  }
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  return h > 0 ? `${d}d ${h}h` : `${d}d`
}

const coversItem = (cluster: RealtimeDensityItem, item: RealtimeDensityItem): boolean =>
  cluster.exchange === item.exchange
  && cluster.market_type === item.market_type
  && cluster.symbol === item.symbol
  && cluster.side === item.side
  && typeof cluster.price_from === 'number'
  && typeof cluster.price_to === 'number'
  && item.price >= cluster.price_from
  && item.price <= cluster.price_to

const comparePrice = (a: RealtimeDensityItem, b: RealtimeDensityItem): number =>
  b.price - a.price || (a.key < b.key ? -1 : a.key > b.key ? 1 : 0)

const compareCards = (a: OrderbookCard, b: OrderbookCard): number => {
  if (a.favorite !== b.favorite) return a.favorite ? -1 : 1
  if (a.maxClassRank !== b.maxClassRank) return b.maxClassRank - a.maxClassRank
  if (a.totalVolume !== b.totalVolume) return b.totalVolume - a.totalVolume
  return a.baseAsset < b.baseAsset ? -1 : a.baseAsset > b.baseAsset ? 1 : 0
}

export interface OrderbookBuildParams {
  view: DensityView
  favorites: Set<string>
  nowSec: number
}

const lifetimeStartOf = (item: RealtimeDensityItem): number =>
  Number.isFinite(item.crossed_1x_at) && item.crossed_1x_at > 0 ? item.crossed_1x_at : item.receivedAt / 1000

export const createOrderbookBuilder = () => {
  const itemsByAsset = new Map<string, Map<string, RealtimeDensityItem>>()
  const assetByKey = new Map<string, string>()
  const cardByAsset = new Map<string, OrderbookCard>()
  const countByAsset = new Map<string, number>()
  const rowByKey = new Map<string, { signature: string; row: OrderbookCardRow }>()
  const dirtyAssets = new Set<string>()
  let allDirty = true

  const dropKey = (key: string): void => {
    const asset = assetByKey.get(key)
    if (asset === undefined) return
    const group = itemsByAsset.get(asset)
    if (group) {
      group.delete(key)
      if (group.size === 0) itemsByAsset.delete(asset)
    }
    assetByKey.delete(key)
    rowByKey.delete(key)
    dirtyAssets.add(asset)
  }

  const upsert = (item: RealtimeDensityItem): void => {
    const asset = item.base_asset.toUpperCase()
    const previous = assetByKey.get(item.key)
    if (previous !== undefined && previous !== asset) dropKey(item.key)
    let group = itemsByAsset.get(asset)
    if (!group) {
      group = new Map<string, RealtimeDensityItem>()
      itemsByAsset.set(asset, group)
    }
    group.set(item.key, item)
    assetByKey.set(item.key, asset)
    dirtyAssets.add(asset)
  }

  const reset = (items: RealtimeDensityItem[]): void => {
    itemsByAsset.clear()
    assetByKey.clear()
    cardByAsset.clear()
    countByAsset.clear()
    rowByKey.clear()
    dirtyAssets.clear()
    allDirty = true
    for (const item of items) upsert(item)
  }

  const invalidate = (): void => {
    allDirty = true
  }

  const buildCard = (asset: string, params: OrderbookBuildParams): void => {
    const group = itemsByAsset.get(asset)
    if (!group) {
      cardByAsset.delete(asset)
      countByAsset.delete(asset)
      return
    }

    const { view } = params
    const filtered: RealtimeDensityItem[] = []
    const clusters: RealtimeDensityItem[] = []
    const matchByKey = new Map<string, DensityTierMatch>()

    for (const item of group.values()) {
      if (!withinDensityDistance(item.distance_percent, view)) continue
      if (!passesDensityLifetime(item.crossed_1x_at, view.minLifetimeSec, params.nowSec)) continue
      const match = view.classify({
        exchange: item.exchange,
        marketType: item.market_type,
        baseAsset: item.base_asset,
        volumeUsdt: item.volume_usdt,
        baseSize: item.base_size,
        sizeClass: item.size_class,
        isCluster: item.kind === 'cluster',
      })
      if (!match) continue
      matchByKey.set(item.key, match)
      if (item.kind === 'cluster') clusters.push(item)
      filtered.push(item)
    }

    if (clusters.length > 0) {
      for (let i = filtered.length - 1; i >= 0; i--) {
        const item = filtered[i]!
        if (item.kind !== 'cluster' && clusters.some((cluster) => coversItem(cluster, item))) filtered.splice(i, 1)
      }
    }

    if (filtered.length === 0) {
      cardByAsset.delete(asset)
      countByAsset.delete(asset)
      return
    }
    countByAsset.set(asset, filtered.length)

    const allAsks = filtered.filter((item) => item.side === 'ask').sort(comparePrice)
    const allBids = filtered.filter((item) => item.side === 'bid').sort(comparePrice)
    const asks = view.densitiesPerSide > 0 ? allAsks.slice(-view.densitiesPerSide) : allAsks
    const bids = view.densitiesPerSide > 0 ? allBids.slice(0, view.densitiesPerSide) : allBids
    const ordered = [...asks, ...bids]

    let totalVolume = 0
    let maxVolume = 1
    let maxClassRank = 0
    for (const item of ordered) {
      totalVolume += item.volume_usdt
      if (item.volume_usdt > maxVolume) maxVolume = item.volume_usdt
      const rank = matchByKey.get(item.key)?.rank ?? 0
      if (rank > maxClassRank) maxClassRank = rank
    }

    const rows = ordered.map((item) => {
      const tierColor = matchByKey.get(item.key)?.color ?? ''
      const fillPercent = (item.volume_usdt / maxVolume) * 100
      const lifetimeStartTs = lifetimeStartOf(item)
      const isCluster = item.kind === 'cluster'
      const signature = `${item.volume_usdt}|${item.price}|${item.price_from}|${item.price_to}|${item.levels?.length ?? 0}|${item.distance_percent}|${tierColor}|${fillPercent}|${lifetimeStartTs}`
      const cached = rowByKey.get(item.key)
      if (cached && cached.signature === signature) return cached.row
      const row: OrderbookCardRow = {
        key: item.key,
        volumeText: formatVolume(item.volume_usdt),
        volumeUsdt: item.volume_usdt,
        priceText: String(item.price),
        distanceText: formatDistance(item.distance_percent, item.side),
        side: item.side,
        exchange: item.exchange,
        marketType: item.market_type,
        symbol: item.symbol,
        exchangeLogo: exchangeLogoIndex.get(item.exchange) ?? '',
        marketTypeLabel: getDensityMarketTypeLabel(item.market_type),
        fillPercent,
        tierColor,
        lifetimeStartTs,
        isCluster,
        clusterRangeText: isCluster ? `${item.price_from}–${item.price_to}` : '',
        clusterLevels: isCluster
          ? (item.levels ?? []).map((level) => ({ priceText: String(level.price), volumeText: formatVolume(level.volume_usdt) }))
          : [],
      }
      rowByKey.set(item.key, { signature, row })
      return row
    })

    cardByAsset.set(asset, {
      key: asset,
      baseAsset: asset,
      primarySymbol: rows[0]?.symbol ?? asset,
      rows,
      totalVolume,
      maxClassRank,
      favorite: params.favorites.has(asset),
    })
  }

  const build = (params: OrderbookBuildParams): OrderbookCardsResult => {
    if (allDirty) {
      cardByAsset.clear()
      countByAsset.clear()
      rowByKey.clear()
      for (const asset of itemsByAsset.keys()) buildCard(asset, params)
    } else {
      for (const asset of dirtyAssets) buildCard(asset, params)
    }
    dirtyAssets.clear()
    allDirty = false

    let rawCount = 0
    for (const count of countByAsset.values()) rawCount += count

    const cards = Array.from(cardByAsset.values()).sort(compareCards)
    return { cards, rawCount }
  }

  return { upsert, dropKey, reset, invalidate, build }
}
