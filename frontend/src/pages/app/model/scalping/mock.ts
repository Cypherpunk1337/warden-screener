import type { Exchange } from '@/shared/api'
import { DENSITY_EXCHANGES } from '../density/exchanges'
import { EXCHANGE_LABELS, EXCHANGE_LOGOS } from '@/shared/lib/exchange'
import type { Timeframe } from '../state'

export type ScalpingColumnKey = 'combo' | 'impulse' | 'algo' | 'densities' | 'twap'

export interface ScalpingColumn {
  key: ScalpingColumnKey
  title: string
  accent: string
  hint: string
  hasSound: boolean
}

export const SCALPING_COLUMNS: ScalpingColumn[] = [
  {
    key: 'combo',
    title: 'Комбо-алерты',
    accent: 'var(--app-accent)',
    hint: 'Совпадение нескольких ваших условий на одной монете за одно окно',
    hasSound: false,
  },
  {
    key: 'impulse',
    title: 'Импульсы/Участник',
    accent: 'var(--app-metric-natr)',
    hint: 'Резкие движения цены. 1сек считается по потоку сделок, 1м и 5м — по закрытым свечам, КС — движение внутри одной крупной сделки.',
    hasSound: true,
  },
  {
    key: 'algo',
    title: 'Алгоритмы',
    accent: 'var(--app-metric-range)',
    hint: 'Серии равных сделок с постоянным шагом — след торгового алгоритма',
    hasSound: true,
  },
  {
    key: 'densities',
    title: 'Плотности',
    accent: 'var(--app-metric-correlation)',
    hint: 'Новые плотности и завалы рядом с ценой, подход цены к ним и разъедание рыночными сделками',
    hasSound: true,
  },
  {
    key: 'twap',
    title: 'TWAP',
    accent: 'var(--app-metric-trades)',
    hint: 'Исполняющиеся TWAP-ордера Hyperliquid: прогресс, объём и время до конца',
    hasSound: true,
  },
]

export const SCALPING_EXCHANGE_LOGOS: Record<string, string> = {
  ...Object.fromEntries(DENSITY_EXCHANGES.map((exchange) => [exchange.id, exchange.logo])),
  hyperliquid: EXCHANGE_LOGOS.hyperliquid_futures,
}

export const SCALPING_EXCHANGE_LABELS: Record<string, string> = {
  ...Object.fromEntries(DENSITY_EXCHANGES.map((exchange) => [exchange.id, exchange.label])),
  hyperliquid: EXCHANGE_LABELS.hyperliquid_futures,
}

export type ScalpingEventAccent = 'up' | 'down' | 'neutral'

export interface ScalpingEventRow {
  id: string
  exchange: string
  market: string
  time: string
  symbol: string
  type: string
  descriptor: string
  hint?: string
  value: string
  accent: ScalpingEventAccent
  mergedExchanges?: string[]
  chartExchange?: Exchange
  ts?: number
  basePrice?: number
  impulsePrice?: number
  netVolume?: number
  buyVolume?: number
  sellVolume?: number
  tradesCount?: number
  direction?: 'long' | 'short'
  percentValue?: number
  kind?: 'sec1' | 'min1' | 'min5' | 'bigtrade'
  receivedAt?: number
}

export interface ScalpingTwapRow {
  id: string
  twapId: number
  symbol: string
  side: 'buy' | 'sell'
  notional: number
  executedNotional: number
  progressPercent: number
  minutes: number
  startedAt: number
  detectedAt: number
  avgPrice: number | null
  randomize: boolean
  reduceOnly: boolean
  chartExchange?: Exchange
  chartSymbol?: string
  receivedAt?: number
}

export interface ScalpingChartSlot {
  id: string
  column: ScalpingColumnKey
  exchange: Exchange
  baseAsset: string
  timeframe: Timeframe
  eventId?: string
}

export const SCALPING_CHART_SLOTS: ScalpingChartSlot[] = [
  { id: 'combo-1', column: 'combo', exchange: 'binance_futures', baseAsset: 'BTC', timeframe: '1m' },
  { id: 'combo-2', column: 'combo', exchange: 'bybit_futures', baseAsset: 'SOL', timeframe: '1m' },
  { id: 'combo-3', column: 'combo', exchange: 'okx_swap', baseAsset: 'DOGE', timeframe: '1m' },
  { id: 'combo-4', column: 'combo', exchange: 'binance_futures', baseAsset: 'ETH', timeframe: '1m' },
  { id: 'impulse-slot-1', column: 'impulse', exchange: 'binance_futures', baseAsset: 'ETH', timeframe: '1m' },
  { id: 'impulse-slot-2', column: 'impulse', exchange: 'bybit_futures', baseAsset: 'XRP', timeframe: '1m' },
  { id: 'impulse-slot-3', column: 'impulse', exchange: 'okx_swap', baseAsset: 'LTC', timeframe: '1m' },
  { id: 'impulse-slot-4', column: 'impulse', exchange: 'binance_futures', baseAsset: 'BTC', timeframe: '1m' },
  { id: 'algo-1', column: 'algo', exchange: 'binance_futures', baseAsset: 'ARB', timeframe: '1m' },
  { id: 'algo-2', column: 'algo', exchange: 'bybit_futures', baseAsset: 'OP', timeframe: '1m' },
  { id: 'algo-3', column: 'algo', exchange: 'okx_swap', baseAsset: 'AVAX', timeframe: '1m' },
  { id: 'algo-4', column: 'algo', exchange: 'binance_futures', baseAsset: 'SOL', timeframe: '1m' },
  { id: 'densities-1', column: 'densities', exchange: 'binance_futures', baseAsset: 'LINK', timeframe: '1m' },
  { id: 'densities-2', column: 'densities', exchange: 'bybit_futures', baseAsset: 'ADA', timeframe: '1m' },
  { id: 'densities-3', column: 'densities', exchange: 'okx_swap', baseAsset: 'TRX', timeframe: '1m' },
  { id: 'densities-4', column: 'densities', exchange: 'binance_futures', baseAsset: 'DOT', timeframe: '1m' },
  { id: 'twap-1', column: 'twap', exchange: 'binance_futures', baseAsset: 'BNB', timeframe: '1m' },
  { id: 'twap-2', column: 'twap', exchange: 'bybit_futures', baseAsset: 'SUI', timeframe: '1m' },
  { id: 'twap-3', column: 'twap', exchange: 'okx_swap', baseAsset: 'TON', timeframe: '1m' },
  { id: 'twap-4', column: 'twap', exchange: 'binance_futures', baseAsset: 'XRP', timeframe: '1m' },
]

