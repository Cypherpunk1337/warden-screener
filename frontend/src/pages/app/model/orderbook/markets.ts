import gateLogo from '@/shared/assets/exchanges/gate-icon.svg'
import { computed, ref } from 'vue'
import { apiClient } from '@/shared/api'
import binanceLogo from '@/shared/assets/exchanges/binance-icon.svg'
import bybitLogo from '@/shared/assets/exchanges/bybit-icon.svg'
import okxLogo from '@/shared/assets/exchanges/okx-icon.svg'
import asterLogo from '@/shared/assets/exchanges/aster-icon.svg'
import bitgetLogo from '@/shared/assets/exchanges/bitget-icon.svg'
import kucoinLogo from '@/shared/assets/exchanges/kucoin-icon.svg'
import hyperliquidLogo from '@/shared/assets/exchanges/hyperliquid-icon.svg'

export type ObExchangeId = 'binance' | 'bybit' | 'okx' | 'gate' | 'aster' | 'bitget' | 'kucoin' | 'hyperliquid'
export type ObMarket = 'futures' | 'spot'
export type ObMarketKey =
  | 'binance_futures'
  | 'bybit_futures'
  | 'okx_swap'
  | 'binance_spot'
  | 'bybit_spot'
  | 'okx_spot'
  | 'gate_futures'
  | 'gate_spot'
  | 'aster_futures'
  | 'aster_spot'
  | 'bitget_futures'
  | 'bitget_spot'
  | 'kucoin_futures'
  | 'kucoin_spot'
  | 'hyperliquid_futures'

export interface ObMarketDef {
  key: ObMarketKey
  exchange: ObExchangeId
  market: ObMarket
  backendExchange: string
  backendMarket: string
  label: string
  logo: string
}

export const OB_MARKETS: ObMarketDef[] = [
  { key: 'gate_futures', exchange: 'gate', market: 'futures', backendExchange: 'gate', backendMarket: 'futures', label: 'Gate', logo: gateLogo },
  { key: 'gate_spot', exchange: 'gate', market: 'spot', backendExchange: 'gate', backendMarket: 'spot', label: 'Gate', logo: gateLogo },
  { key: 'binance_futures', exchange: 'binance', market: 'futures', backendExchange: 'binance', backendMarket: 'futures', label: 'Binance', logo: binanceLogo },
  { key: 'bybit_futures', exchange: 'bybit', market: 'futures', backendExchange: 'bybit', backendMarket: 'linear', label: 'Bybit', logo: bybitLogo },
  { key: 'okx_swap', exchange: 'okx', market: 'futures', backendExchange: 'okx', backendMarket: 'swap', label: 'OKX', logo: okxLogo },
  { key: 'binance_spot', exchange: 'binance', market: 'spot', backendExchange: 'binance', backendMarket: 'spot', label: 'Binance', logo: binanceLogo },
  { key: 'bybit_spot', exchange: 'bybit', market: 'spot', backendExchange: 'bybit', backendMarket: 'spot', label: 'Bybit', logo: bybitLogo },
  { key: 'okx_spot', exchange: 'okx', market: 'spot', backendExchange: 'okx', backendMarket: 'spot', label: 'OKX', logo: okxLogo },
  { key: 'aster_futures', exchange: 'aster', market: 'futures', backendExchange: 'aster', backendMarket: 'futures', label: 'Aster', logo: asterLogo },
  { key: 'aster_spot', exchange: 'aster', market: 'spot', backendExchange: 'aster', backendMarket: 'spot', label: 'Aster', logo: asterLogo },
  { key: 'bitget_futures', exchange: 'bitget', market: 'futures', backendExchange: 'bitget', backendMarket: 'futures', label: 'Bitget', logo: bitgetLogo },
  { key: 'bitget_spot', exchange: 'bitget', market: 'spot', backendExchange: 'bitget', backendMarket: 'spot', label: 'Bitget', logo: bitgetLogo },
  { key: 'kucoin_futures', exchange: 'kucoin', market: 'futures', backendExchange: 'kucoin', backendMarket: 'futures', label: 'KuCoin', logo: kucoinLogo },
  { key: 'kucoin_spot', exchange: 'kucoin', market: 'spot', backendExchange: 'kucoin', backendMarket: 'spot', label: 'KuCoin', logo: kucoinLogo },
  { key: 'hyperliquid_futures', exchange: 'hyperliquid', market: 'futures', backendExchange: 'hyperliquid', backendMarket: 'futures', label: 'Hyperliquid', logo: hyperliquidLogo },
]

const OB_MARKET_BY_KEY = new Map<ObMarketKey, ObMarketDef>(OB_MARKETS.map((m) => [m.key, m]))

export const obMarketDef = (key: ObMarketKey): ObMarketDef | undefined => OB_MARKET_BY_KEY.get(key)

export const obMarketKey = (exchange: ObExchangeId, market: ObMarket): ObMarketKey | null =>
  OB_MARKETS.find((m) => m.exchange === exchange && m.market === market)?.key ?? null

interface MarketSymbols {
  byBase: Map<string, { symbol: string; tickSize: string }>
  bySymbol: Map<string, string>
  baseBySymbol: Map<string, string>
}

const IGNORED_BASE_ASSETS: ReadonlySet<string> = new Set(['TEST01', 'TEST02'])

const emptyMarket = (): MarketSymbols => ({ byBase: new Map(), bySymbol: new Map(), baseBySymbol: new Map() })

const createStore = () => {
  const data = ref<Map<ObMarketKey, MarketSymbols>>(new Map())
  const loaded = ref(false)

  const load = async (): Promise<void> => {
    const results = await Promise.all(
      OB_MARKETS.map(async (m): Promise<[ObMarketKey, MarketSymbols]> => {
        try {
          const items = await apiClient.getSymbolsList(m.backendExchange, m.backendMarket)
          const byBase = new Map<string, { symbol: string; tickSize: string }>()
          const bySymbol = new Map<string, string>()
          const baseBySymbol = new Map<string, string>()
          for (const item of items) {
            if (IGNORED_BASE_ASSETS.has(item.base_asset.toUpperCase())) continue
            const base = item.base_asset.toUpperCase() === 'XBT' ? 'BTC' : item.base_asset.toUpperCase()
            byBase.set(base, { symbol: item.symbol, tickSize: item.tick_size })
            bySymbol.set(item.symbol, item.tick_size)
            baseBySymbol.set(item.symbol, base)
          }
          return [m.key, { byBase, bySymbol, baseBySymbol }]
        } catch {
          return [m.key, emptyMarket()]
        }
      }),
    )
    data.value = new Map(results)
    loaded.value = true
  }

  const findSymbol = (key: ObMarketKey, baseAsset: string): string | null =>
    data.value.get(key)?.byBase.get(baseAsset.toUpperCase())?.symbol ?? null

  const findBase = (key: ObMarketKey, symbol: string): string | null =>
    data.value.get(key)?.baseBySymbol.get(symbol) ?? null

  const getTickSize = (key: ObMarketKey, symbol: string): string | null =>
    data.value.get(key)?.bySymbol.get(symbol) ?? null

  const availableMarketKeys = (baseAsset: string): ObMarketKey[] => {
    const base = baseAsset.toUpperCase()
    return OB_MARKETS.filter((m) => data.value.get(m.key)?.byBase.has(base)).map((m) => m.key)
  }

  const allBaseAssets = computed<string[]>(() => {
    const set = new Set<string>()
    for (const market of data.value.values()) {
      for (const base of market.byBase.keys()) set.add(base)
    }
    return Array.from(set)
  })

  const searchBaseAssets = (query: string, limit = 50): string[] => {
    const q = query.trim().toUpperCase()
    if (q.length === 0) return []
    const results: { base: string; matchIndex: number }[] = []
    for (const base of allBaseAssets.value) {
      const idx = base.indexOf(q)
      if (idx < 0) continue
      results.push({ base, matchIndex: idx })
    }
    results.sort((l, r) => {
      if (l.matchIndex !== r.matchIndex) return l.matchIndex - r.matchIndex
      return l.base.localeCompare(r.base)
    })
    return results.slice(0, limit).map((r) => r.base)
  }

  void load()

  return { loaded, findSymbol, findBase, getTickSize, availableMarketKeys, searchBaseAssets }
}

let shared: ReturnType<typeof createStore> | null = null

export const useOrderBookSymbols = () => {
  if (!shared) shared = createStore()
  return shared
}
