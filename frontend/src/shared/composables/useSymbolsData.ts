import { computed, ref, shallowRef, triggerRef } from 'vue'
import { apiClient, ApiClientError, type Exchange } from '@/shared/api'
import { EXCHANGE_FILTER_MAP, toMarketKey } from '@/shared/lib/exchange'

interface SymbolEntry {
  symbol: string
  baseAsset: string
  tickSize: string
  exchangeKey: Exchange
}

const IGNORED_BASE_ASSETS: ReadonlySet<string> = new Set(['TEST01', 'TEST02'])

export interface SearchableSymbolGroup {
  baseAsset: string
  markets: Array<{ symbol: string; exchange: Exchange }>
}

const EXCHANGE_BY_MARKET: Record<string, Exchange> = Object.fromEntries(
  (Object.entries(EXCHANGE_FILTER_MAP) as Array<[Exchange, { exchange: string; market_type: string }]>)
    .map(([exchangeKey, filter]) => [`${filter.exchange}:${filter.market_type}`, exchangeKey]),
)

const createState = () => {
  const symbolsByKey = shallowRef<Map<string, SymbolEntry>>(new Map())
  const symbolByBaseAsset = shallowRef<Map<string, string>>(new Map())
  const symbolsByExchange = shallowRef<Map<Exchange, string[]>>(new Map())
  const isLoading = ref(false)
  const error = ref<string | null>(null)

  let loadPromise: Promise<void> | null = null

  const applyEntries = (entries: SymbolEntry[]): void => {
    const byKey = new Map<string, SymbolEntry>()
    const byBaseAsset = new Map<string, string>()
    const byExchange = new Map<Exchange, string[]>()

    for (const entry of entries) {
      byKey.set(toMarketKey(entry.exchangeKey, entry.symbol), entry)
      const baseKey = toMarketKey(entry.exchangeKey, entry.baseAsset)
      if (!byBaseAsset.has(baseKey)) {
        byBaseAsset.set(baseKey, entry.symbol)
      }
      const list = byExchange.get(entry.exchangeKey)
      if (list) {
        list.push(entry.symbol)
      } else {
        byExchange.set(entry.exchangeKey, [entry.symbol])
      }
    }

    for (const list of byExchange.values()) {
      list.sort((a, b) => a.localeCompare(b))
    }

    symbolsByKey.value = byKey
    symbolByBaseAsset.value = byBaseAsset
    symbolsByExchange.value = byExchange
    triggerRef(symbolsByKey)
  }

  const load = async (): Promise<void> => {
    if (loadPromise) return loadPromise

    isLoading.value = true
    error.value = null

    loadPromise = (async () => {
      try {
        const lists = await apiClient.getAllSymbolsLists(Object.keys(EXCHANGE_BY_MARKET))
        const entries: SymbolEntry[] = []
        for (const [market, items] of Object.entries(lists)) {
          const exchangeKey = EXCHANGE_BY_MARKET[market]
          if (!exchangeKey) continue
          for (const item of items) {
            if (IGNORED_BASE_ASSETS.has(item.base_asset.toUpperCase())) continue
            entries.push({
              symbol: item.symbol,
              baseAsset: item.base_asset.toUpperCase() === 'XBT' ? 'BTC' : item.base_asset,
              tickSize: item.tick_size,
              exchangeKey,
            })
          }
        }
        applyEntries(entries)
      } catch (rawError) {
        if (rawError instanceof ApiClientError || rawError instanceof Error) {
          error.value = rawError.message
        } else {
          error.value = 'Failed to load symbols'
        }
      } finally {
        isLoading.value = false
        loadPromise = null
      }
    })()

    return loadPromise
  }

  const getTickSize = (exchangeKey: Exchange, symbol: string): string | null =>
    symbolsByKey.value.get(toMarketKey(exchangeKey, symbol))?.tickSize ?? null

  const getBaseAsset = (exchangeKey: Exchange, symbol: string): string =>
    symbolsByKey.value.get(toMarketKey(exchangeKey, symbol))?.baseAsset ?? symbol

  const getSymbolsForExchange = (exchangeKey: Exchange): string[] =>
    symbolsByExchange.value.get(exchangeKey) ?? []

  const findSymbolByBaseAsset = (exchangeKey: Exchange, baseAsset: string): string | null =>
    symbolByBaseAsset.value.get(toMarketKey(exchangeKey, baseAsset)) ?? null

  const searchIndex = computed<SearchableSymbolGroup[]>(() => {
    const grouped = new Map<string, SearchableSymbolGroup>()

    for (const entry of symbolsByKey.value.values()) {
      const key = entry.baseAsset.toUpperCase()
      const existing = grouped.get(key)
      if (existing) {
        existing.markets.push({ symbol: entry.symbol, exchange: entry.exchangeKey })
      } else {
        grouped.set(key, {
          baseAsset: key,
          markets: [{ symbol: entry.symbol, exchange: entry.exchangeKey }],
        })
      }
    }

    return Array.from(grouped.values())
  })

  void load()

  return {
    isLoading,
    error,
    getTickSize,
    getBaseAsset,
    getSymbolsForExchange,
    findSymbolByBaseAsset,
    searchIndex,
  }
}

let sharedState: ReturnType<typeof createState> | null = null

export const useSymbolsData = () => {
  if (!sharedState) {
    sharedState = createState()
  }
  return sharedState
}
