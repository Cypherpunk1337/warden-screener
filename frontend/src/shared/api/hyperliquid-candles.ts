import type { ChartCandle, Exchange } from './types'

export const HYPERLIQUID_REST_URL: string = import.meta.env.VITE_HYPERLIQUID_REST_URL
export const HYPERLIQUID_WS_URL: string = import.meta.env.VITE_HYPERLIQUID_WS_URL

export const HYPERLIQUID_MAX_KLINES_LIMIT = 5000

const HYPERLIQUID_INTERVALS: Record<string, number> = {
  '1m': 60,
  '3m': 180,
  '5m': 300,
  '15m': 900,
  '30m': 1800,
  '1h': 3600,
  '2h': 7200,
  '4h': 14400,
  '8h': 28800,
  '12h': 43200,
  '1d': 86400,
}

export const isHyperliquidExchange = (exchange: Exchange): boolean => exchange === 'hyperliquid_futures'

export const isHyperliquidInterval = (interval: string): boolean => interval in HYPERLIQUID_INTERVALS

export const hyperliquidIntervalSeconds = (interval: string): number => HYPERLIQUID_INTERVALS[interval] ?? 0

export const hyperliquidInfoUrl = (): string => `${HYPERLIQUID_REST_URL}/info`

export const hyperliquidCandlesBody = (symbol: string, interval: string, startMs: number, endMs: number): string =>
  JSON.stringify({ type: 'candleSnapshot', req: { coin: symbol, interval, startTime: startMs, endTime: endMs } })

export const hyperliquidServerTimeBody = (): string => JSON.stringify({ type: 'exchangeStatus' })

interface HyperliquidCandle {
  t?: number
  T?: number
  s?: string
  i?: string
  o?: string
  c?: string
  h?: string
  l?: string
  v?: string
}

const candle = (row: HyperliquidCandle): ChartCandle | null => {
  const time = Number(row.t) / 1000
  const open = Number(row.o)
  const high = Number(row.h)
  const low = Number(row.l)
  const close = Number(row.c)
  const baseVolume = Number(row.v)
  if (![time, open, high, low, close, baseVolume].every(Number.isFinite)) return null
  if (time <= 0 || open <= 0 || baseVolume < 0) return null
  if (low > high || open < low || open > high || close < low || close > high) return null
  return { time, open, high, low, close, volume: baseVolume * ((high + low + close) / 3) }
}

export const parseHyperliquidCandles = (payload: unknown): ChartCandle[] => {
  if (!Array.isArray(payload)) return []
  const result: ChartCandle[] = []
  for (const row of payload) {
    const parsed = candle(row as HyperliquidCandle)
    if (parsed) result.push(parsed)
  }
  return result.sort((a, b) => a.time - b.time)
}

export const parseHyperliquidServerTime = (payload: unknown): number | null => {
  const value = (payload as { time?: unknown } | null)?.time
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}

export const parseHyperliquidLiveCandle = (payload: unknown, symbol: string, interval: string): ChartCandle | null => {
  const msg = payload as { channel?: string; data?: HyperliquidCandle } | null
  if (msg?.channel !== 'candle' || !msg.data) return null
  if (msg.data.s !== symbol || msg.data.i !== interval) return null
  return candle(msg.data)
}
