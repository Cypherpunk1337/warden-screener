import { GATE_REST_URL, GATE_TIME_URL, isGateExchange, isGateInterval, parseGateCandles, parseGateServerTime } from './gate-candles'
import { ASTER_MAX_KLINES_LIMIT, asterKlinesUrl, asterTimeUrl, isAsterExchange } from './aster-candles'
import { KUCOIN_SPOT_PAGE_LIMIT, KUCOIN_FUTURES_PAGE_LIMIT, isKucoinExchange, isKucoinInterval, kucoinIntervalSeconds, kucoinKlinesUrl, kucoinTimeUrl, parseKucoinCandles, parseKucoinServerTime } from './kucoin-candles'
import { HYPERLIQUID_MAX_KLINES_LIMIT, hyperliquidCandlesBody, hyperliquidInfoUrl, hyperliquidIntervalSeconds, hyperliquidServerTimeBody, isHyperliquidExchange, isHyperliquidInterval, parseHyperliquidCandles, parseHyperliquidServerTime } from './hyperliquid-candles'
import { BITGET_MAX_HISTORY_KLINES_LIMIT, BITGET_MAX_KLINES_LIMIT, BITGET_MAX_RANGE_MS, BITGET_TIME_URL, bitgetIntervalSeconds, bitgetKlinesUrl, isBitgetExchange, isBitgetInterval, parseBitgetCandles, parseBitgetServerTime } from './bitget-candles'
import type { ChartCandle, Exchange } from './types'

type ChartInterval = '1m' | '3m' | '5m' | '15m' | '30m' | '1h' | '2h' | '4h' | '6h' | '8h' | '12h' | '1d'

interface LoadCandlesParams {
  exchange: Exchange
  symbol: string
  interval: ChartInterval
  limit?: number
  startTime?: number
  endTime?: number
  signal?: AbortSignal
}

const BINANCE_SPOT_REST_URL: string = import.meta.env.VITE_BINANCE_SPOT_REST_URL

const BINANCE_KLINES_URL = 'https://fapi.binance.com/fapi/v1/klines'
const BYBIT_KLINES_URL = 'https://api.bybit.com/v5/market/kline'
const OKX_RECENT_KLINES_URL = 'https://www.okx.com/api/v5/market/candles'
const OKX_HISTORY_KLINES_URL = 'https://www.okx.com/api/v5/market/history-candles'
const MARKET_DATA_FETCH_TIMEOUT_MS = 10_000

const BYBIT_INTERVAL_MAP: Record<ChartInterval, string> = {
  '1m': '1',
  '3m': '3',
  '5m': '5',
  '15m': '15',
  '30m': '30',
  '1h': '60',
  '2h': '120',
  '4h': '240',
  '6h': '360',
  '8h': '480',
  '12h': '720',
  '1d': 'D',
}

const OKX_INTERVAL_MAP: Record<ChartInterval, string> = {
  '1m': '1m',
  '3m': '3m',
  '5m': '5m',
  '15m': '15m',
  '30m': '30m',
  '1h': '1H',
  '2h': '2H',
  '4h': '4H',
  '6h': '6H',
  '8h': '',
  '12h': '12H',
  '1d': '1D',
}

const BINANCE_MAX_KLINES_LIMIT = 1500
const BYBIT_MAX_KLINES_LIMIT = 1000
const OKX_MAX_RECENT_KLINES_LIMIT = 300
const OKX_MAX_HISTORY_KLINES_LIMIT = 100

const clampLimit = (value: number | undefined, maxLimit: number): number => {
  const normalized = Number(value ?? 500)
  if (!Number.isFinite(normalized)) {
    return Math.min(500, maxLimit)
  }
  return Math.max(1, Math.min(maxLimit, Math.floor(normalized)))
}

const toUpperSymbol = (value: string): string => value.trim().toUpperCase()
const toUnixMsString = (value: number | undefined): string | null => {
  const normalized = Number(value)
  if (!Number.isFinite(normalized) || normalized <= 0) {
    return null
  }
  return String(Math.floor(normalized * 1000))
}

const isValidCandle = (candle: ChartCandle): boolean =>
  Number.isFinite(candle.time) &&
  Number.isFinite(candle.open) &&
  Number.isFinite(candle.high) &&
  Number.isFinite(candle.low) &&
  Number.isFinite(candle.close) &&
  Number.isFinite(candle.volume) &&
  candle.high >= candle.low &&
  candle.open >= candle.low &&
  candle.open <= candle.high &&
  candle.close >= candle.low &&
  candle.close <= candle.high

const parseBinanceCandles = (payload: unknown): ChartCandle[] => {
  if (!Array.isArray(payload)) {
    return []
  }

  return payload
    .map((item): ChartCandle | null => {
      if (!Array.isArray(item) || item.length < 8) {
        return null
      }
      const openTimeMs = Number(item[0])
      const open = Number(item[1])
      const high = Number(item[2])
      const low = Number(item[3])
      const close = Number(item[4])
      const volume = Number(item[7])
      const candle: ChartCandle = {
        time: Math.floor(openTimeMs / 1000),
        open,
        high,
        low,
        close,
        volume,
      }
      return isValidCandle(candle) ? candle : null
    })
    .filter((item): item is ChartCandle => item !== null)
    .sort((left, right) => left.time - right.time)
}

interface BybitKlineItem {
  [index: number]: string
}

interface BybitKlineResult {
  list?: BybitKlineItem[]
}

interface BybitKlinePayload {
  result?: BybitKlineResult
}

const parseBybitCandles = (payload: unknown): ChartCandle[] => {
  if (typeof payload !== 'object' || payload === null) {
    return []
  }
  const result = (payload as BybitKlinePayload).result
  if (!result || !Array.isArray(result.list)) {
    return []
  }

  return result.list
    .map((item): ChartCandle | null => {
      if (!Array.isArray(item) || item.length < 7) {
        return null
      }
      const startTimeMs = Number(item[0])
      const open = Number(item[1])
      const high = Number(item[2])
      const low = Number(item[3])
      const close = Number(item[4])
      const volume = Number(item[6])
      const candle: ChartCandle = {
        time: Math.floor(startTimeMs / 1000),
        open,
        high,
        low,
        close,
        volume,
      }
      return isValidCandle(candle) ? candle : null
    })
    .filter((item): item is ChartCandle => item !== null)
    .sort((left, right) => left.time - right.time)
}

const fetchJson = async (url: string, signal?: AbortSignal, headers?: Record<string, string>, body?: string): Promise<unknown> => {
  const controller = new AbortController()
  const timeoutId = setTimeout(() => {
    controller.abort(new Error(`Market data request timed out after ${MARKET_DATA_FETCH_TIMEOUT_MS}ms`))
  }, MARKET_DATA_FETCH_TIMEOUT_MS)

  const onExternalAbort = () => {
    controller.abort(signal?.reason)
  }
  if (signal) {
    if (signal.aborted) {
      clearTimeout(timeoutId)
      throw signal.reason ?? new Error('Market data request aborted')
    }
    signal.addEventListener('abort', onExternalAbort, { once: true })
  }

  try {
    const init: RequestInit = body === undefined
      ? { signal: controller.signal }
      : { signal: controller.signal, method: 'POST', headers: { 'Content-Type': 'application/json' }, body }
    const response = await globalThis.fetch(url, headers ? { ...init, headers: { ...(init.headers ?? {}), ...headers } } : init)
    if (!response.ok) {
      throw new Error(`Market data request failed: ${response.status}`)
    }
    return await response.json()
  } finally {
    clearTimeout(timeoutId)
    if (signal) {
      signal.removeEventListener('abort', onExternalAbort)
    }
  }
}

const loadBinanceCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  const query = new URLSearchParams({
    symbol: toUpperSymbol(params.symbol),
    interval: params.interval,
    limit: String(clampLimit(params.limit, params.exchange === 'binance_spot' ? 1000 : isAsterExchange(params.exchange) ? ASTER_MAX_KLINES_LIMIT : BINANCE_MAX_KLINES_LIMIT)),
  })
  const startTimeMs = toUnixMsString(params.startTime)
  const endTimeMs = toUnixMsString(params.endTime)
  if (startTimeMs) {
    query.set('startTime', startTimeMs)
  }
  if (endTimeMs) {
    query.set('endTime', endTimeMs)
  }
  const klinesUrl = isAsterExchange(params.exchange) ? asterKlinesUrl(params.exchange) : params.exchange === 'binance_spot' ? BINANCE_SPOT_REST_URL + '/api/v3/klines' : BINANCE_KLINES_URL
  const payload = await fetchJson(`${klinesUrl}?${query.toString()}`, params.signal)
  return parseBinanceCandles(payload)
}

const loadBybitCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  const query = new URLSearchParams({
    category: params.exchange === 'bybit_spot' ? 'spot' : 'linear',
    symbol: toUpperSymbol(params.symbol),
    interval: BYBIT_INTERVAL_MAP[params.interval],
    limit: String(clampLimit(params.limit, BYBIT_MAX_KLINES_LIMIT)),
  })
  const startTimeMs = toUnixMsString(params.startTime)
  const endTimeMs = toUnixMsString(params.endTime)
  if (startTimeMs) {
    query.set('start', startTimeMs)
  }
  if (endTimeMs) {
    query.set('end', endTimeMs)
  }
  const payload = await fetchJson(`${BYBIT_KLINES_URL}?${query.toString()}`, params.signal)
  return parseBybitCandles(payload)
}

interface OkxKlinePayload {
  data?: unknown
}

const parseOkxCandles = (payload: unknown): ChartCandle[] => {
  if (typeof payload !== 'object' || payload === null) {
    return []
  }
  const data = (payload as OkxKlinePayload).data
  if (!Array.isArray(data)) {
    return []
  }

  return data
    .map((item): ChartCandle | null => {
      if (!Array.isArray(item) || item.length < 8) {
        return null
      }
      const openTimeMs = Number(item[0])
      const open = Number(item[1])
      const high = Number(item[2])
      const low = Number(item[3])
      const close = Number(item[4])
      const volume = Number(item[7])
      const candle: ChartCandle = {
        time: Math.floor(openTimeMs / 1000),
        open,
        high,
        low,
        close,
        volume,
      }
      return isValidCandle(candle) ? candle : null
    })
    .filter((item): item is ChartCandle => item !== null)
    .sort((left, right) => left.time - right.time)
}

const loadOkxCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  const bar = OKX_INTERVAL_MAP[params.interval]
  if (!bar) {
    return []
  }
  const startTimeMs = toUnixMsString(params.startTime)
  const endTimeMs = toUnixMsString(params.endTime)
  const useHistory = endTimeMs !== null || startTimeMs !== null
  const baseURL = useHistory ? OKX_HISTORY_KLINES_URL : OKX_RECENT_KLINES_URL
  const maxLimit = useHistory ? OKX_MAX_HISTORY_KLINES_LIMIT : OKX_MAX_RECENT_KLINES_LIMIT
  const query = new URLSearchParams({
    instId: toUpperSymbol(params.symbol),
    bar,
    limit: String(clampLimit(params.limit, maxLimit)),
  })
  if (startTimeMs) {
    query.set('before', startTimeMs)
  }
  if (endTimeMs) {
    query.set('after', endTimeMs)
  }
  const payload = await fetchJson(`${baseURL}?${query.toString()}`, params.signal)
  return parseOkxCandles(payload)
}

const BINANCE_TIME_URL = 'https://fapi.binance.com/fapi/v1/time'
const BYBIT_TIME_URL = 'https://api.bybit.com/v5/market/time'
const OKX_TIME_URL = 'https://www.okx.com/api/v5/public/time'

interface BinanceTimePayload {
  serverTime?: number | string
}

interface BybitTimePayload {
  result?: { timeSecond?: string | number }
}

interface OkxTimePayload {
  data?: Array<{ ts?: string | number }>
}

const parseBinanceServerTime = (payload: unknown): number | null => {
  const value = (payload as BinanceTimePayload | null)?.serverTime
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}

const parseBybitServerTime = (payload: unknown): number | null => {
  const value = (payload as BybitTimePayload | null)?.result?.timeSecond
  const seconds = Number(value)
  return Number.isFinite(seconds) && seconds > 0 ? Math.floor(seconds * 1000) : null
}

const parseOkxServerTime = (payload: unknown): number | null => {
  const value = (payload as OkxTimePayload | null)?.data?.[0]?.ts
  const ms = Number(value)
  return Number.isFinite(ms) && ms > 0 ? ms : null
}

const loadBinanceServerTimeMs = async (signal?: AbortSignal): Promise<number | null> => {
  const payload = await fetchJson(BINANCE_TIME_URL, signal)
  return parseBinanceServerTime(payload)
}

const loadBybitServerTimeMs = async (signal?: AbortSignal): Promise<number | null> => {
  const payload = await fetchJson(BYBIT_TIME_URL, signal)
  return parseBybitServerTime(payload)
}

const loadOkxServerTimeMs = async (signal?: AbortSignal): Promise<number | null> => {
  const payload = await fetchJson(OKX_TIME_URL, signal)
  return parseOkxServerTime(payload)
}

const loadKucoinServerTimeMs = async (exchange: Exchange, signal?: AbortSignal): Promise<number | null> => {
  const headers: Record<string, string> = { Accept: 'application/json' }
  return parseKucoinServerTime(await fetchJson(kucoinTimeUrl(exchange), signal, headers))
}

export const chartDataClient = {
  async getCandles(params: LoadCandlesParams): Promise<ChartCandle[]> {
    if (!params.symbol.trim()) {
      return []
    }
    if ((params.exchange === 'bybit_futures' || params.exchange === 'bybit_spot')) {
      return loadBybitCandles(params)
    }
    if ((params.exchange === 'okx_swap' || params.exchange === 'okx_spot')) {
      return loadOkxCandles(params)
    }
    if (isGateExchange(params.exchange)) return loadGateCandles(params)
    if (isBitgetExchange(params.exchange)) return loadBitgetCandles(params)
    if (isKucoinExchange(params.exchange)) return loadKucoinCandles(params)
    if (isHyperliquidExchange(params.exchange)) return loadHyperliquidCandles(params)
    return loadBinanceCandles(params)
  },
  async getServerTimeMs(exchange: Exchange, signal?: AbortSignal): Promise<number | null> {
    if ((exchange === 'bybit_futures' || exchange === 'bybit_spot')) {
      return loadBybitServerTimeMs(signal)
    }
    if ((exchange === 'okx_swap' || exchange === 'okx_spot')) {
      return loadOkxServerTimeMs(signal)
    }
    if (isKucoinExchange(exchange)) return loadKucoinServerTimeMs(exchange, signal)
    if (isHyperliquidExchange(exchange)) return parseHyperliquidServerTime(await fetchJson(hyperliquidInfoUrl(), signal, undefined, hyperliquidServerTimeBody()))
    if (isGateExchange(exchange)) return parseGateServerTime(await fetchJson(GATE_TIME_URL, signal))
    if (isBitgetExchange(exchange)) return parseBitgetServerTime(await fetchJson(BITGET_TIME_URL, signal))
    if (isAsterExchange(exchange)) return parseBinanceServerTime(await fetchJson(asterTimeUrl(exchange), signal))
    if (exchange === 'binance_spot') return parseBinanceServerTime(await fetchJson(`${BINANCE_SPOT_REST_URL}/api/v3/time`, signal))
    return loadBinanceServerTimeMs(signal)
  },
}

export type { ChartInterval }

const loadGateCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  if (!isGateInterval(params.interval)) throw new Error('Unsupported Gate interval')
  const spot = params.exchange === 'gate_spot'
  const limit = clampLimit(params.limit, spot ? 1000 : 2000)
  const query = new URLSearchParams({ interval: params.interval, [spot ? 'currency_pair' : 'contract']: toUpperSymbol(params.symbol) })
  const seconds = Number(params.interval.slice(0, -1)) * (params.interval.endsWith('m') ? 60 : params.interval.endsWith('h') ? 3600 : params.interval.endsWith('d') ? 86400 : 0)
  if (!seconds) throw new Error('Unsupported Gate interval')
  if (params.startTime !== undefined || params.endTime !== undefined) {
    const to = Math.floor(params.endTime ?? Date.now() / 1000)
    const from = Math.max(Math.floor(params.startTime ?? 0), Math.floor(to / seconds) * seconds - (limit - 1) * seconds)
    query.set('from', String(from))
    query.set('to', String(to))
  } else {
    query.set('limit', String(limit))
  }
  const payload = await fetchJson(`${GATE_REST_URL}/${spot ? 'spot' : 'futures/usdt'}/candlesticks?${query}`, params.signal)
  return parseGateCandles(payload, params.exchange)
}

const loadBitgetCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  if (!isBitgetInterval(params.interval)) throw new Error('Unsupported Bitget interval')
  const symbol = toUpperSymbol(params.symbol)
  const limit = clampLimit(params.limit, BITGET_MAX_KLINES_LIMIT)
  const startTimeMs = toUnixMsString(params.startTime)
  let endTimeMs = toUnixMsString(params.endTime)
  if (startTimeMs && !endTimeMs) {
    endTimeMs = String(Math.min(Date.now(), Number(startTimeMs) + Math.min(limit * bitgetIntervalSeconds(params.interval) * 1000, BITGET_MAX_RANGE_MS)))
  }
  const candles = parseBitgetCandles(await fetchJson(bitgetKlinesUrl(params.exchange, symbol, params.interval, limit, startTimeMs, endTimeMs, false), params.signal))
  if (candles.length > 0 || !endTimeMs || startTimeMs) return candles
  const historyLimit = Math.min(limit, BITGET_MAX_HISTORY_KLINES_LIMIT)
  return parseBitgetCandles(await fetchJson(bitgetKlinesUrl(params.exchange, symbol, params.interval, historyLimit, null, endTimeMs, true), params.signal))
}

const loadHyperliquidCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  if (!isHyperliquidInterval(params.interval)) throw new Error('Unsupported Hyperliquid interval')
  const symbol = params.symbol.trim()
  const seconds = hyperliquidIntervalSeconds(params.interval)
  const limit = clampLimit(params.limit, HYPERLIQUID_MAX_KLINES_LIMIT)
  const endSec = params.endTime !== undefined ? Math.floor(params.endTime) + seconds : Math.floor(Date.now() / 1000)
  const startSec = params.startTime !== undefined ? Math.floor(params.startTime) : endSec - limit * seconds
  const payload = await fetchJson(hyperliquidInfoUrl(), params.signal, undefined, hyperliquidCandlesBody(symbol, params.interval, Math.max(startSec, 0) * 1000, endSec * 1000))
  return parseHyperliquidCandles(payload)
}

const loadKucoinCandles = async (params: LoadCandlesParams): Promise<ChartCandle[]> => {
  if (!isKucoinInterval(params.interval)) throw new Error('Unsupported KuCoin interval')
  const symbol = toUpperSymbol(params.symbol)
  const seconds = kucoinIntervalSeconds(params.interval)
  const pageLimit = params.exchange === 'kucoin_spot' ? KUCOIN_SPOT_PAGE_LIMIT : KUCOIN_FUTURES_PAGE_LIMIT
  const limit = clampLimit(params.limit, pageLimit)
  const to = params.endTime !== undefined ? Math.floor(params.endTime) + seconds : Math.floor(Date.now() / 1000)
  const from = params.startTime !== undefined ? Math.floor(params.startTime) : to - limit * seconds
  const headers: Record<string, string> = { Accept: 'application/json' }
  const payload = await fetchJson(kucoinKlinesUrl(params.exchange, symbol, params.interval, Math.max(from, 0), to), params.signal, headers)
  return parseKucoinCandles(payload, params.exchange)
}
