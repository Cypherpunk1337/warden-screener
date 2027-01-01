import { computed, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { toMarketKey } from '@/shared/lib/exchange'
import { useSymbolBlacklist } from '@/shared/composables'
import type { SearchableSymbolGroup } from '@/shared/composables/useSymbolsData'
import type { WatchlistGroup } from '@/shared/composables/useWatchlist'
import { useRecentMarkets } from './useRecentMarkets'

const MARKET_ORDER: Exchange[] = [
  'binance_futures',
  'bybit_futures',
  'okx_swap',
  'gate_futures',
  'aster_futures',
  'bitget_futures',
  'kucoin_futures',
  'hyperliquid_futures',
  'binance_spot',
  'bybit_spot',
  'okx_spot',
  'gate_spot',
  'aster_spot',
  'bitget_spot',
  'kucoin_spot',
]

const RESULT_LIMIT = 100

export interface SymbolSearchMarket {
  symbol: string
  exchange: Exchange
}

export interface SymbolSearchAsset {
  baseAsset: string
  matchStart: number
  matchLength: number
  markets: SymbolSearchMarket[]
  defaultExchange: Exchange | null
}

export interface SymbolSearchSection {
  id: string
  label: string
  assets: SymbolSearchAsset[]
}

interface RankedAsset {
  asset: SymbolSearchAsset
  rank: number
}

const marketOrderIndex = (exchange: Exchange): number => {
  const index = MARKET_ORDER.indexOf(exchange)
  return index < 0 ? MARKET_ORDER.length : index
}

export const useSymbolSearch = (params: {
  searchIndex: Ref<SearchableSymbolGroup[]>
  query: Ref<string>
  exchange: Ref<Exchange>
  watchlist: Ref<Record<string, WatchlistGroup>>
}) => {
  const { searchIndex, query, exchange, watchlist } = params
  const { blacklistSet } = useSymbolBlacklist()
  const { recentMarkets } = useRecentMarkets()

  const sortMarkets = (markets: SymbolSearchMarket[]): SymbolSearchMarket[] =>
    [...markets].sort((left, right) => {
      if (left.exchange === exchange.value && right.exchange !== exchange.value) return -1
      if (left.exchange !== exchange.value && right.exchange === exchange.value) return 1
      return marketOrderIndex(left.exchange) - marketOrderIndex(right.exchange)
    })

  const visibleGroups = computed<SymbolSearchAsset[]>(() => {
    const blSet = blacklistSet.value
    const result: SymbolSearchAsset[] = []

    for (const group of searchIndex.value) {
      const markets = group.markets.filter((market) => !blSet.has(market.symbol.toUpperCase()))
      if (markets.length === 0) continue
      result.push({
        baseAsset: group.baseAsset,
        matchStart: -1,
        matchLength: 0,
        markets: sortMarkets(markets),
        defaultExchange: null,
      })
    }

    return result
  })

  const groupByBaseAsset = computed<Map<string, SymbolSearchAsset>>(() => {
    const map = new Map<string, SymbolSearchAsset>()
    for (const asset of visibleGroups.value) {
      map.set(asset.baseAsset, asset)
    }
    return map
  })

  const searchResults = computed<SymbolSearchAsset[]>(() => {
    const searchQuery = query.value.trim().toUpperCase()
    if (searchQuery.length === 0) return []

    const ranked: RankedAsset[] = []

    for (const asset of visibleGroups.value) {
      const matchStart = asset.baseAsset.indexOf(searchQuery)
      const matchesSymbol = matchStart < 0
        && asset.markets.some((market) => market.symbol.toUpperCase().includes(searchQuery))

      if (matchStart < 0 && !matchesSymbol) continue

      let rank = 3
      if (asset.baseAsset === searchQuery) rank = 0
      else if (matchStart === 0) rank = 1
      else if (matchStart > 0) rank = 2

      ranked.push({
        rank,
        asset: {
          ...asset,
          matchStart,
          matchLength: matchStart < 0 ? 0 : searchQuery.length,
        },
      })
    }

    ranked.sort((left, right) => {
      if (left.rank !== right.rank) return left.rank - right.rank
      if (left.asset.baseAsset.length !== right.asset.baseAsset.length) {
        return left.asset.baseAsset.length - right.asset.baseAsset.length
      }
      return left.asset.baseAsset.localeCompare(right.asset.baseAsset)
    })

    return ranked.slice(0, RESULT_LIMIT).map((item) => item.asset)
  })

  const baseAssetByMarket = computed<Map<string, string>>(() => {
    const map = new Map<string, string>()
    for (const asset of visibleGroups.value) {
      for (const market of asset.markets) {
        map.set(toMarketKey(market.exchange, market.symbol), asset.baseAsset)
      }
    }
    return map
  })

  const recentAssets = computed<SymbolSearchAsset[]>(() => {
    const seen = new Set<string>()
    const result: SymbolSearchAsset[] = []

    for (const item of recentMarkets.value) {
      const baseAsset = baseAssetByMarket.value.get(toMarketKey(item.exchange, item.symbol))
      if (!baseAsset || seen.has(baseAsset)) continue
      const asset = groupByBaseAsset.value.get(baseAsset)
      if (!asset) continue
      seen.add(baseAsset)
      result.push({ ...asset, defaultExchange: item.exchange })
    }

    return result
  })

  const watchlistAssets = computed<SymbolSearchAsset[]>(() => {
    const seen = new Set<string>()
    const result: SymbolSearchAsset[] = []

    for (const marketKey of Object.keys(watchlist.value)) {
      const baseAsset = baseAssetByMarket.value.get(marketKey)
      if (!baseAsset || seen.has(baseAsset)) continue
      const asset = groupByBaseAsset.value.get(baseAsset)
      if (!asset) continue
      seen.add(baseAsset)
      result.push(asset)
    }

    return result.sort((left, right) => left.baseAsset.localeCompare(right.baseAsset))
  })

  const sections = computed<SymbolSearchSection[]>(() => {
    if (query.value.trim().length > 0) {
      return [{ id: 'results', label: '', assets: searchResults.value }]
    }

    const result: SymbolSearchSection[] = []
    if (recentAssets.value.length > 0) {
      result.push({ id: 'recent', label: 'Недавние', assets: recentAssets.value })
    }
    if (watchlistAssets.value.length > 0) {
      result.push({ id: 'watchlist', label: 'Вотчлист', assets: watchlistAssets.value })
    }
    return result
  })

  const flatAssets = computed<SymbolSearchAsset[]>(() =>
    sections.value.flatMap((section) => section.assets),
  )

  const watchGroupOf = (market: SymbolSearchMarket): WatchlistGroup | null =>
    watchlist.value[toMarketKey(market.exchange, market.symbol)] ?? null

  const assetWatchGroup = (asset: SymbolSearchAsset): WatchlistGroup | null => {
    for (const market of asset.markets) {
      const group = watchGroupOf(market)
      if (group) return group
    }
    return null
  }

  const defaultMarket = (asset: SymbolSearchAsset): SymbolSearchMarket | null => {
    if (asset.markets.length === 0) return null
    const preferred = asset.defaultExchange ?? exchange.value
    return asset.markets.find((market) => market.exchange === preferred) ?? asset.markets[0]
  }

  return {
    sections,
    flatAssets,
    watchGroupOf,
    assetWatchGroup,
    defaultMarket,
  }
}
