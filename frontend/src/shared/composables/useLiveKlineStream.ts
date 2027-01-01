import { asterWsUrl, isAsterExchange } from '@/shared/api/aster-candles'
import { HYPERLIQUID_WS_URL, isHyperliquidExchange, isHyperliquidInterval, parseHyperliquidLiveCandle } from '@/shared/api/hyperliquid-candles'
import { isKucoinExchange, isKucoinInterval, kucoinFrameText, kucoinIntervalName, kucoinTradeType, kucoinWsUrl, parseKucoinLiveCandle } from '@/shared/api/kucoin-candles'
import { BITGET_WS_URL, bitgetChannel, bitgetInstType, isBitgetExchange, isBitgetInterval, parseBitgetLiveCandle } from '@/shared/api/bitget-candles'
import { GATE_SPOT_WS_URL, GATE_FUTURES_WS_URL, isGateExchange, isGateInterval, parseGateLiveCandles } from '@/shared/api/gate-candles'
import type { ChartCandle, ChartInterval, Exchange } from '@/shared/api'

export interface LiveKlineStreamState {
  exchange: Exchange
  symbol: string
  interval: ChartInterval
}

export interface LiveKlineCandleUpdate {
  candle: ChartCandle
  isClosed: boolean
}

interface BinanceStreamPayload {
  data?: {
    k?: {
      s?: string
      i?: string
      t?: number
      o?: string
      h?: string
      l?: string
      c?: string
      v?: string
      q?: string
      x?: boolean
    }
  }
  k?: {
    s?: string
    i?: string
    t?: number
    o?: string
    h?: string
    l?: string
    c?: string
    v?: string
    q?: string
    x?: boolean
  }
}

interface BybitStreamPayload {
  topic?: string
  data?: Array<{
    start?: string | number
    open?: string | number
    high?: string | number
    low?: string | number
    close?: string | number
    volume?: string | number
    turnover?: string | number
    confirm?: boolean
  }>
}

interface OkxStreamPayload {
  arg?: {
    channel?: string
    instId?: string
  }
  data?: string[][]
}

interface UseLiveKlineStreamOptions {
  onCandle: (update: LiveKlineCandleUpdate) => void
  onStreamOpen?: () => void
}

const bybitIntervalMap: Record<ChartInterval, string> = {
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

const okxIntervalMap: Record<ChartInterval, string> = {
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

const toNumber = (value: unknown): number | null => {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : null
}

const buildSnapshotKey = (state: LiveKlineStreamState): string => `${state.exchange}:${state.symbol}:${state.interval}`

const parseBinanceKlineUpdate = (payload: unknown, state: LiveKlineStreamState): LiveKlineCandleUpdate | null => {
  if (typeof payload !== 'object' || payload === null) {
    return null
  }

  const typed = payload as BinanceStreamPayload
  const kline = typed.data?.k ?? typed.k
  if (!kline) {
    return null
  }

  if (String(kline.s || '').toUpperCase() !== state.symbol) {
    return null
  }

  if (String(kline.i || '').toLowerCase() !== state.interval.toLowerCase()) {
    return null
  }

  const openTimeMs = toNumber(kline.t)
  const open = toNumber(kline.o)
  const high = toNumber(kline.h)
  const low = toNumber(kline.l)
  const close = toNumber(kline.c)
  const volume = toNumber(kline.q)

  if (openTimeMs === null || open === null || high === null || low === null || close === null || volume === null) {
    return null
  }

  return {
    candle: {
      time: Math.floor(openTimeMs / 1000),
      open,
      high,
      low,
      close,
      volume,
    },
    isClosed: Boolean(kline.x),
  }
}

const parseOkxKlineUpdate = (payload: unknown, state: LiveKlineStreamState): LiveKlineCandleUpdate | null => {
  if (typeof payload !== 'object' || payload === null) {
    return null
  }

  const typed = payload as OkxStreamPayload
  const expectedChannel = `candle${okxIntervalMap[state.interval]}`
  if (typed.arg?.channel !== expectedChannel || typed.arg?.instId !== state.symbol) {
    return null
  }

  const [row] = Array.isArray(typed.data) ? typed.data : []
  if (!row || row.length < 9) {
    return null
  }

  const openTimeMs = toNumber(row[0])
  const open = toNumber(row[1])
  const high = toNumber(row[2])
  const low = toNumber(row[3])
  const close = toNumber(row[4])
  const volume = toNumber(row[7])

  if (openTimeMs === null || open === null || high === null || low === null || close === null || volume === null) {
    return null
  }

  return {
    candle: {
      time: Math.floor(openTimeMs / 1000),
      open,
      high,
      low,
      close,
      volume,
    },
    isClosed: row[8] === '1',
  }
}

const parseBybitKlineUpdate = (payload: unknown, state: LiveKlineStreamState): LiveKlineCandleUpdate | null => {
  if (typeof payload !== 'object' || payload === null) {
    return null
  }

  const typed = payload as BybitStreamPayload
  if (typeof typed.topic !== 'string') {
    return null
  }

  const expectedTopic = `kline.${bybitIntervalMap[state.interval]}.${state.symbol}`
  if (typed.topic !== expectedTopic) {
    return null
  }

  const [item] = Array.isArray(typed.data) ? typed.data : []
  if (!item) {
    return null
  }

  const startTimeMs = toNumber(item.start)
  const open = toNumber(item.open)
  const high = toNumber(item.high)
  const low = toNumber(item.low)
  const close = toNumber(item.close)
  const volume = toNumber(item.turnover)

  if (startTimeMs === null || open === null || high === null || low === null || close === null || volume === null) {
    return null
  }

  return {
    candle: {
      time: Math.floor(startTimeMs / 1000),
      open,
      high,
      low,
      close,
      volume,
    },
    isClosed: Boolean(item.confirm),
  }
}

export const useLiveKlineStream = ({ onCandle, onStreamOpen }: UseLiveKlineStreamOptions) => {
  let socket: WebSocket | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectAttempt = 0
  let reconnectEnabled = false
  let activeKey = ''

  const clearReconnectTimer = (): void => {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  const closeSocket = (): void => {
    if (socket) {
      socket.close()
      socket = null
    }
  }

  const openStream = (state: LiveKlineStreamState): void => {
    const streamKey = buildSnapshotKey(state)
    if (streamKey !== activeKey) {
      return
    }

    closeSocket()

    let url: string
    if ((state.exchange === 'bybit_futures' || state.exchange === 'bybit_spot')) {
      url = state.exchange === 'bybit_spot' ? import.meta.env.VITE_BYBIT_SPOT_WS_URL : 'wss://stream.bybit.com/v5/public/linear'
    } else if ((state.exchange === 'okx_swap' || state.exchange === 'okx_spot')) {
      url = 'wss://ws.okx.com:8443/ws/v5/business'
    } else if (isGateExchange(state.exchange)) {
      url = state.exchange === 'gate_spot' ? GATE_SPOT_WS_URL : GATE_FUTURES_WS_URL
    } else if (isBitgetExchange(state.exchange)) {
      url = BITGET_WS_URL
    } else if (isKucoinExchange(state.exchange)) {
      url = kucoinWsUrl(state.exchange)
    } else if (isHyperliquidExchange(state.exchange)) {
      url = HYPERLIQUID_WS_URL
    } else if (isAsterExchange(state.exchange)) {
      url = `${asterWsUrl(state.exchange)}/${state.symbol.toLowerCase()}@kline_${state.interval}`
    } else if (state.exchange === 'binance_spot') {
      url = `${import.meta.env.VITE_BINANCE_SPOT_WS_URL}/${state.symbol.toLowerCase()}@kline_${state.interval}`
    } else {
      url = `wss://fstream.binance.com/market/ws/${state.symbol.toLowerCase()}@kline_${state.interval}`
    }

    if (!url || (isGateExchange(state.exchange) && !isGateInterval(state.interval)) || (isBitgetExchange(state.exchange) && !isBitgetInterval(state.interval)) || (isKucoinExchange(state.exchange) && !isKucoinInterval(state.interval)) || (isHyperliquidExchange(state.exchange) && !isHyperliquidInterval(state.interval))) return
    const nextSocket = new WebSocket(url)
    if (isKucoinExchange(state.exchange)) nextSocket.binaryType = 'arraybuffer'
    let pingTimer: ReturnType<typeof setInterval> | null = null
    nextSocket.addEventListener('close', () => { if (pingTimer !== null) clearInterval(pingTimer) })
    socket = nextSocket

    nextSocket.addEventListener('open', () => {
      if (streamKey !== activeKey) {
        nextSocket.close()
        return
      }

      reconnectAttempt = 0
      onStreamOpen?.()
      if (isGateExchange(state.exchange)) {
        const market = state.exchange === 'gate_spot' ? 'spot' : 'futures'
        nextSocket.send(JSON.stringify({ time: Math.floor(Date.now() / 1000), channel: `${market}.candlesticks`, event: 'subscribe', payload: [state.interval, state.symbol] }))
        pingTimer = setInterval(() => {
          if (nextSocket.readyState === WebSocket.OPEN) nextSocket.send(JSON.stringify({ time: Math.floor(Date.now() / 1000), channel: `${market}.ping` }))
        }, 25000)
      }

      if (isBitgetExchange(state.exchange)) {
        nextSocket.send(JSON.stringify({ op: 'subscribe', args: [{ instType: bitgetInstType(state.exchange), channel: bitgetChannel(state.interval), instId: state.symbol }] }))
        pingTimer = setInterval(() => {
          if (nextSocket.readyState === WebSocket.OPEN) nextSocket.send('ping')
        }, 25000)
      }

      if (isHyperliquidExchange(state.exchange)) {
        nextSocket.send(JSON.stringify({ method: 'subscribe', subscription: { type: 'candle', coin: state.symbol, interval: state.interval } }))
        pingTimer = setInterval(() => {
          if (nextSocket.readyState === WebSocket.OPEN) nextSocket.send(JSON.stringify({ method: 'ping' }))
        }, 30000)
      }

      if (isKucoinExchange(state.exchange)) {
        nextSocket.send(JSON.stringify({ id: 'kline', action: 'SUBSCRIBE', channel: 'kline', tradeType: kucoinTradeType(state.exchange), symbol: state.symbol, interval: kucoinIntervalName(state.interval) }))
        pingTimer = setInterval(() => {
          if (nextSocket.readyState === WebSocket.OPEN) nextSocket.send(JSON.stringify({ id: 'ping', op: 'ping' }))
        }, 15000)
      }

      if ((state.exchange === 'bybit_futures' || state.exchange === 'bybit_spot')) {
        const topic = `kline.${bybitIntervalMap[state.interval]}.${state.symbol}`
        nextSocket.send(
          JSON.stringify({
            op: 'subscribe',
            args: [topic],
          }),
        )
      } else if ((state.exchange === 'okx_swap' || state.exchange === 'okx_spot')) {
        const channel = `candle${okxIntervalMap[state.interval]}`
        if (!channel.endsWith('candle')) {
          nextSocket.send(
            JSON.stringify({
              op: 'subscribe',
              args: [{ channel, instId: state.symbol }],
            }),
          )
        }
      }
    })

    nextSocket.addEventListener('message', (event) => {
      if (streamKey !== activeKey) {
        return
      }

      const frame = kucoinFrameText(event.data)
      if (frame === null || frame === 'pong') return
      let payload: unknown
      try {
        payload = JSON.parse(frame)
      } catch {
        return
      }

      if (isGateExchange(state.exchange)) {
        for (const update of parseGateLiveCandles(payload, state.exchange, state.symbol, state.interval)) onCandle(update)
        return
      }
      if (isBitgetExchange(state.exchange)) {
        const candle = parseBitgetLiveCandle(payload, state.symbol, state.interval)
        if (candle) onCandle({ candle, isClosed: false })
        return
      }
      if (isHyperliquidExchange(state.exchange)) {
        const candle = parseHyperliquidLiveCandle(payload, state.symbol, state.interval)
        if (candle) onCandle({ candle, isClosed: false })
        return
      }
      if (isKucoinExchange(state.exchange)) {
        const candle = parseKucoinLiveCandle(payload, state.exchange, state.symbol, state.interval)
        if (candle) onCandle({ candle, isClosed: false })
        return
      }
      let update: LiveKlineCandleUpdate | null
      if ((state.exchange === 'bybit_futures' || state.exchange === 'bybit_spot')) {
        update = parseBybitKlineUpdate(payload, state)
      } else if ((state.exchange === 'okx_swap' || state.exchange === 'okx_spot')) {
        update = parseOkxKlineUpdate(payload, state)
      } else {
        update = parseBinanceKlineUpdate(payload, state)
      }

      if (!update) {
        return
      }

      onCandle(update)
    })

    nextSocket.addEventListener('close', () => {
      if (nextSocket !== socket) {
        return
      }
      socket = null
      if (!reconnectEnabled || streamKey !== activeKey) {
        return
      }
      clearReconnectTimer()
      reconnectAttempt += 1
      const delay = Math.min(10_000, 500 * 2 ** Math.min(reconnectAttempt, 6))
      reconnectTimer = setTimeout(() => {
        openStream(state)
      }, delay)
    })

    nextSocket.addEventListener('error', () => {
      nextSocket.close()
    })
  }

  const start = (state: LiveKlineStreamState): void => {
    const streamKey = buildSnapshotKey(state)
    reconnectEnabled = true
    if (activeKey === streamKey && socket && socket.readyState === WebSocket.OPEN) {
      return
    }

    activeKey = streamKey
    reconnectAttempt = 0
    clearReconnectTimer()
    openStream(state)
  }

  const stop = (): void => {
    reconnectEnabled = false
    activeKey = ''
    reconnectAttempt = 0
    clearReconnectTimer()
    closeSocket()
  }

  return {
    start,
    stop,
  }
}
