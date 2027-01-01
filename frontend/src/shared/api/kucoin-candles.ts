import { runtimeConfig } from '@/shared/config/runtime'
import type { ChartCandle, Exchange } from './types'

export const KUCOIN_SPOT_WS_URL: string = import.meta.env.VITE_KUCOIN_SPOT_WS_URL
export const KUCOIN_FUTURES_WS_URL: string = import.meta.env.VITE_KUCOIN_FUTURES_WS_URL

export const KUCOIN_SPOT_PAGE_LIMIT = 1500
export const KUCOIN_FUTURES_PAGE_LIMIT = 1000

interface KucoinInterval {
  name: string
  seconds: number
}

const KUCOIN_INTERVALS: Record<string, KucoinInterval> = {
  '1m': { name: '1min', seconds: 60 },
  '5m': { name: '5min', seconds: 300 },
  '15m': { name: '15min', seconds: 900 },
  '30m': { name: '30min', seconds: 1800 },
  '1h': { name: '1hour', seconds: 3600 },
  '2h': { name: '2hour', seconds: 7200 },
  '4h': { name: '4hour', seconds: 14400 },
  '8h': { name: '8hour', seconds: 28800 },
  '12h': { name: '12hour', seconds: 43200 },
  '1d': { name: '1day', seconds: 86400 },
}

export const isKucoinExchange = (exchange: Exchange): boolean =>
  exchange === 'kucoin_futures' || exchange === 'kucoin_spot'

export const isKucoinInterval = (interval: string): boolean => interval in KUCOIN_INTERVALS

export const kucoinIntervalSeconds = (interval: string): number => KUCOIN_INTERVALS[interval]?.seconds ?? 0

export const kucoinIntervalName = (interval: string): string => KUCOIN_INTERVALS[interval]?.name ?? ''

export const kucoinTradeType = (exchange: Exchange): string => (exchange === 'kucoin_spot' ? 'SPOT' : 'FUTURES')

export const kucoinWsUrl = (exchange: Exchange): string =>
  exchange === 'kucoin_spot' ? KUCOIN_SPOT_WS_URL : KUCOIN_FUTURES_WS_URL

const kucoinFrameDecoder = new TextDecoder()

export const kucoinFrameText = (data: unknown): string | null => {
  if (typeof data === 'string') return data
  if (data instanceof ArrayBuffer) return kucoinFrameDecoder.decode(data)
  return null
}

export const kucoinKlinesUrl = (exchange: Exchange, symbol: string, interval: string, fromSec: number, toSec: number): string => {
  const market = exchange === 'kucoin_spot' ? 'spot' : 'futures'
  const query = new URLSearchParams({ symbol, interval, from: String(fromSec), to: String(toSec) })
  return `${runtimeConfig.apiBaseUrl}/v1/kucoin/${market}/klines?${query}`
}

export const kucoinTimeUrl = (exchange: Exchange): string =>
  `${runtimeConfig.apiBaseUrl}/v1/kucoin/${exchange === 'kucoin_spot' ? 'spot' : 'futures'}/time`

export const parseKucoinServerTime = (payload: unknown): number | null => {
  const value = (payload as { data?: unknown } | null)?.data
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}

const candle = (row: unknown, timeUnit: 'sec' | 'ms'): ChartCandle | null => {
  if (!Array.isArray(row) || row.length < 7) return null
  const time = Number(row[0]) / (timeUnit === 'ms' ? 1000 : 1)
  const result = { time, open: Number(row[1]), high: Number(row[2]), low: Number(row[3]), close: Number(row[4]), volume: Number(row[6]) }
  if (!Object.values(result).every(Number.isFinite) || result.time <= 0 || result.open <= 0 || result.volume < 0) return null
  if (result.low > result.high || result.open < result.low || result.open > result.high || result.close < result.low || result.close > result.high) return null
  return result
}

export const parseKucoinCandles = (payload: unknown, exchange: Exchange): ChartCandle[] => {
  if (typeof payload !== 'object' || payload === null) return []
  const data = (payload as { data?: unknown }).data
  const spot = exchange === 'kucoin_spot'
  const rows = spot ? (data as { list?: unknown })?.list : data
  if (!Array.isArray(rows)) return []
  const result: ChartCandle[] = []
  for (const row of rows) {
    const parsed = candle(row, spot ? 'sec' : 'ms')
    if (parsed) result.push(parsed)
  }
  return result.sort((a, b) => a.time - b.time)
}

interface KucoinKlineMessage {
  T?: string
  d?: {
    s?: string
    i?: string
    O?: number
    o?: string
    h?: string
    l?: string
    c?: string
    v?: string
    a?: string
  }
}

export const parseKucoinLiveCandle = (payload: unknown, exchange: Exchange, symbol: string, interval: string): ChartCandle | null => {
  if (typeof payload !== 'object' || payload === null) return null
  const msg = payload as KucoinKlineMessage
  if (msg.T !== `kline.${kucoinTradeType(exchange)}` || msg.d?.s !== symbol || msg.d?.i !== kucoinIntervalName(interval)) return null
  const d = msg.d
  return candle([d.O, d.o, d.h, d.l, d.c, d.v, d.a], 'sec')
}
