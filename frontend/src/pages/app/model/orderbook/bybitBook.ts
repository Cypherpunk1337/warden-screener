import type { BookLevel, OrderBookEmit, OrderBookSnapshot, OrderBookSource } from './types'

export const BYBIT_LINEAR_WS = 'wss://stream.bybit.com/v5/public/linear'
export const BYBIT_SPOT_WS = 'wss://stream.bybit.com/v5/public/spot'
export const BYBIT_LINEAR_DEPTH = 1000
export const BYBIT_SPOT_DEPTH = 200
const PING_INTERVAL_MS = 20_000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000

interface BybitBookOptions {
  wsUrl: string
  depth: number
}

interface BybitOrderbookData {
  s?: string
  b?: [string, string][]
  a?: [string, string][]
  u?: number
  seq?: number
}

interface BybitMessage {
  topic?: string
  type?: string
  data?: BybitOrderbookData
}

export const createBybitBook = (emit: OrderBookEmit, options: BybitBookOptions): OrderBookSource => {
  const bids = new Map<string, number>()
  const asks = new Map<string, number>()

  let ws: WebSocket | null = null
  let symbol = ''
  let stopped = false
  let synced = false
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS

  const topic = (): string => `orderbook.${options.depth}.${symbol.toUpperCase()}`

  const toLevels = (map: Map<string, number>, descending: boolean): BookLevel[] => {
    const out: BookLevel[] = []
    for (const [priceStr, qty] of map) {
      const price = Number(priceStr)
      if (!Number.isFinite(price) || qty <= 0) continue
      out.push({ price, qty })
    }
    out.sort((l, r) => (descending ? r.price - l.price : l.price - r.price))
    return out
  }

  const buildSnapshot = (): OrderBookSnapshot => ({
    bids: toLevels(bids, true),
    asks: toLevels(asks, false),
    synced,
  })

  const commit = (): void => {
    emit(buildSnapshot())
  }

  const applySide = (map: Map<string, number>, rows: [string, string][] | undefined): void => {
    if (!rows) return
    for (const [priceStr, qtyStr] of rows) {
      const qty = Number(qtyStr)
      if (qty === 0) map.delete(priceStr)
      else map.set(priceStr, qty)
    }
  }

  const handleMessage = (msg: BybitMessage): void => {
    if (msg.topic !== topic() || !msg.data) return
    if (msg.type === 'snapshot') {
      bids.clear()
      asks.clear()
      applySide(bids, msg.data.b)
      applySide(asks, msg.data.a)
      synced = true
      commit()
      return
    }
    if (msg.type === 'delta') {
      if (!synced) return
      applySide(bids, msg.data.b)
      applySide(asks, msg.data.a)
      commit()
    }
  }

  const clearPing = (): void => {
    if (pingTimer !== null) {
      clearInterval(pingTimer)
      pingTimer = null
    }
  }

  const clearReconnect = (): void => {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  const cleanupSocket = (): void => {
    clearPing()
    clearReconnect()
    if (ws) {
      ws.onopen = null
      ws.onmessage = null
      ws.onerror = null
      ws.onclose = null
      try {
        ws.close()
      } catch {
        // ignore
      }
      ws = null
    }
  }

  const connect = (): void => {
    cleanupSocket()
    if (!symbol) return
    synced = false
    bids.clear()
    asks.clear()
    const next = new WebSocket(options.wsUrl)
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      next.send(JSON.stringify({ op: 'subscribe', args: [topic()] }))
      pingTimer = setInterval(() => {
        if (next === ws && next.readyState === WebSocket.OPEN) {
          next.send(JSON.stringify({ op: 'ping' }))
        }
      }, PING_INTERVAL_MS)
    }
    next.onmessage = (event: MessageEvent<string>) => {
      if (next !== ws) return
      let parsed: BybitMessage
      try {
        parsed = JSON.parse(event.data) as BybitMessage
      } catch {
        return
      }
      handleMessage(parsed)
    }
    next.onerror = () => {
      // close handler triggers reconnect
    }
    next.onclose = () => {
      if (next !== ws) return
      ws = null
      clearPing()
      if (stopped) return
      const delay = reconnectDelay
      reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_DELAY_MS)
      reconnectTimer = setTimeout(() => {
        reconnectTimer = null
        if (!stopped && symbol) connect()
      }, delay)
    }
  }

  return {
    start: (nextSymbol: string) => {
      symbol = nextSymbol
      stopped = false
      synced = false
      bids.clear()
      asks.clear()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      commit()
      if (nextSymbol) connect()
    },
    stop: () => {
      stopped = true
      synced = false
      bids.clear()
      asks.clear()
      cleanupSocket()
    },
  }
}
