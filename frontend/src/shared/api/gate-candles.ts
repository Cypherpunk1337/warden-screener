import type { ChartCandle, Exchange } from './types'

export const GATE_REST_URL: string = import.meta.env.VITE_GATE_REST_URL

export const GATE_TIME_URL = `${GATE_REST_URL}/spot/time`

export const parseGateServerTime = (payload: unknown): number | null => {
  const value = (payload as { server_time?: unknown } | null)?.server_time
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}
export const GATE_SPOT_WS_URL: string = import.meta.env.VITE_GATE_SPOT_WS_URL
export const GATE_FUTURES_WS_URL: string = import.meta.env.VITE_GATE_FUTURES_WS_URL

export const isGateInterval = (interval: string): boolean =>
  ['1m', '5m', '15m', '30m', '1h', '4h', '8h', '1d'].includes(interval)

export const isGateExchange = (exchange: Exchange): boolean =>
  exchange === 'gate_spot' || exchange === 'gate_futures'

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const candle = (time: unknown, open: unknown, high: unknown, low: unknown, close: unknown, volume: unknown): ChartCandle | null => {
  const result = { time: Number(time), open: Number(open), high: Number(high), low: Number(low), close: Number(close), volume: Number(volume) }
  if (!Object.values(result).every(Number.isFinite) || result.time <= 0 || result.open <= 0 || result.volume < 0) return null
  if (result.low > result.high || result.open < result.low || result.open > result.high || result.close < result.low || result.close > result.high) return null
  return result
}

export const parseGateCandles = (payload: unknown, exchange: Exchange): ChartCandle[] => {
  if (!Array.isArray(payload)) return []
  const result: ChartCandle[] = []
  for (const row of payload) {
    let parsed: ChartCandle | null = null
    if (exchange === 'gate_spot' && Array.isArray(row) && row.length >= 7) {
      parsed = candle(row[0], row[5], row[3], row[4], row[2], row[1])
    } else if (exchange === 'gate_futures' && record(row)) {
      parsed = candle(row.t, row.o, row.h, row.l, row.c, row.sum)
    }
    if (parsed) result.push(parsed)
  }
  return result.sort((a, b) => a.time - b.time)
}

export const parseGateLiveCandles = (payload: unknown, exchange: Exchange, symbol: string, interval: string): Array<{ candle: ChartCandle; isClosed: boolean }> => {
  const channel = exchange === 'gate_spot' ? 'spot.candlesticks' : 'futures.candlesticks'
  if (!record(payload) || payload.channel !== channel || payload.event !== 'update') return []
  const rows: unknown[] = Array.isArray(payload.result) ? payload.result : [payload.result]
  const result: Array<{ candle: ChartCandle; isClosed: boolean }> = []
  for (const row of rows) {
    if (!record(row) || row.n !== `${interval}_${symbol}`) continue
    const parsed = candle(row.t, row.o, row.h, row.l, row.c, exchange === 'gate_spot' ? row.v : row.a)
    if (parsed) result.push({ candle: parsed, isClosed: row.w === true })
  }
  return result
}
