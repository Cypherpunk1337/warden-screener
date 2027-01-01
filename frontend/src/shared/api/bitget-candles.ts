import type { ChartCandle, Exchange } from './types'

export const BITGET_REST_URL: string = import.meta.env.VITE_BITGET_REST_URL

export const BITGET_TIME_URL = `${BITGET_REST_URL}/api/v2/public/time`

export const parseBitgetServerTime = (payload: unknown): number | null => {
  const value = (payload as { data?: { serverTime?: unknown } } | null)?.data?.serverTime
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}
export const BITGET_WS_URL: string = import.meta.env.VITE_BITGET_WS_URL

export const BITGET_MAX_KLINES_LIMIT = 1000
export const BITGET_MAX_HISTORY_KLINES_LIMIT = 200
export const BITGET_MAX_RANGE_MS = 90 * 24 * 60 * 60 * 1000

interface BitgetInterval {
  channel: string
  futures: string
  spot: string
  seconds: number
}

const BITGET_INTERVALS: Record<string, BitgetInterval> = {
  '1m': { channel: 'candle1m', futures: '1m', spot: '1min', seconds: 60 },
  '5m': { channel: 'candle5m', futures: '5m', spot: '5min', seconds: 300 },
  '15m': { channel: 'candle15m', futures: '15m', spot: '15min', seconds: 900 },
  '30m': { channel: 'candle30m', futures: '30m', spot: '30min', seconds: 1800 },
  '1h': { channel: 'candle1H', futures: '1H', spot: '1h', seconds: 3600 },
  '4h': { channel: 'candle4H', futures: '4H', spot: '4h', seconds: 14400 },
  '6h': { channel: 'candle6Hutc', futures: '6Hutc', spot: '6Hutc', seconds: 21600 },
  '12h': { channel: 'candle12Hutc', futures: '12Hutc', spot: '12Hutc', seconds: 43200 },
  '1d': { channel: 'candle1Dutc', futures: '1Dutc', spot: '1Dutc', seconds: 86400 },
}

export const isBitgetExchange = (exchange: Exchange): boolean =>
  exchange === 'bitget_futures' || exchange === 'bitget_spot'

export const isBitgetInterval = (interval: string): boolean => interval in BITGET_INTERVALS

export const bitgetInstType = (exchange: Exchange): string => (exchange === 'bitget_spot' ? 'SPOT' : 'USDT-FUTURES')

export const bitgetChannel = (interval: string): string => BITGET_INTERVALS[interval]?.channel ?? ''

export const bitgetIntervalSeconds = (interval: string): number => BITGET_INTERVALS[interval]?.seconds ?? 0

export const bitgetKlinesUrl = (exchange: Exchange, symbol: string, interval: string, limit: number, startTimeMs: string | null, endTimeMs: string | null, history: boolean): string => {
  const spot = exchange === 'bitget_spot'
  const query = new URLSearchParams({
    symbol,
    granularity: spot ? BITGET_INTERVALS[interval].spot : BITGET_INTERVALS[interval].futures,
    limit: String(limit),
  })
  if (!spot) query.set('productType', 'usdt-futures')
  if (startTimeMs) query.set('startTime', startTimeMs)
  if (endTimeMs) query.set('endTime', endTimeMs)
  const path = spot ? '/api/v2/spot/market/' : '/api/v2/mix/market/'
  return `${BITGET_REST_URL}${path}${history ? 'history-candles' : 'candles'}?${query}`
}

const candle = (row: unknown): ChartCandle | null => {
  if (!Array.isArray(row) || row.length < 7) return null
  const result = { time: Number(row[0]) / 1000, open: Number(row[1]), high: Number(row[2]), low: Number(row[3]), close: Number(row[4]), volume: Number(row[6]) }
  if (!Object.values(result).every(Number.isFinite) || result.time <= 0 || result.open <= 0 || result.volume < 0) return null
  if (result.low > result.high || result.open < result.low || result.open > result.high || result.close < result.low || result.close > result.high) return null
  return result
}

export const parseBitgetCandles = (payload: unknown): ChartCandle[] => {
  if (typeof payload !== 'object' || payload === null) return []
  const data = (payload as { data?: unknown }).data
  if (!Array.isArray(data)) return []
  const result: ChartCandle[] = []
  for (const row of data) {
    const parsed = candle(row)
    if (parsed) result.push(parsed)
  }
  return result.sort((a, b) => a.time - b.time)
}

interface BitgetKlineMessage {
  action?: string
  arg?: { channel?: string; instId?: string }
  data?: unknown[]
}

export const parseBitgetLiveCandle = (payload: unknown, symbol: string, interval: string): ChartCandle | null => {
  if (typeof payload !== 'object' || payload === null) return null
  const msg = payload as BitgetKlineMessage
  if ((msg.action !== 'update' && msg.action !== 'snapshot') || msg.arg?.instId !== symbol || msg.arg?.channel !== bitgetChannel(interval)) return null
  if (!Array.isArray(msg.data) || msg.data.length === 0) return null
  return candle(msg.data[msg.data.length - 1])
}
