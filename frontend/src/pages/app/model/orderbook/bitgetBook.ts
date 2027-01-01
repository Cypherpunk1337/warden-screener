import { BITGET_WS_URL } from '@/shared/api/bitget-candles'
import type { BookLevel, OrderBookEmit, OrderBookSource } from './types'

const PING_INTERVAL_MS = 25_000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const RESUBSCRIBE_DELAY_MS = 500

interface BitgetBookData {
  asks?: string[][]
  bids?: string[][]
  seq?: number
  pseq?: number
}

interface BitgetBookMessage {
  event?: string
  action?: string
  arg?: { channel?: string; instId?: string }
  data?: BitgetBookData[]
}

export const createBitgetBook = (emit: OrderBookEmit, market: 'futures' | 'spot'): OrderBookSource => {
  const instType = market === 'spot' ? 'SPOT' : 'USDT-FUTURES'
  const bids = new Map<string, number>()
  const asks = new Map<string, number>()

  let ws: WebSocket | null = null
  let symbol = ''
  let stopped = false
  let synced = false
  let lastSeq: number | null = null
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let resubscribeTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS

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

  const commit = (): void => {
    emit({ bids: toLevels(bids, true), asks: toLevels(asks, false), synced })
  }

  const applySide = (map: Map<string, number>, rows: string[][] | undefined): void => {
    if (!rows) return
    for (const row of rows) {
      const qty = Number(row[1])
      if (qty === 0) map.delete(row[0])
      else if (Number.isFinite(qty)) map.set(row[0], qty)
    }
  }

  const clearPing = (): void => {
    if (pingTimer !== null) {
      clearInterval(pingTimer)
      pingTimer = null
    }
  }

  const clearTimers = (): void => {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (resubscribeTimer !== null) {
      clearTimeout(resubscribeTimer)
      resubscribeTimer = null
    }
  }

  const cleanupSocket = (): void => {
    clearPing()
    clearTimers()
    if (ws) {
      ws.onopen = null
      ws.onmessage = null
      ws.onerror = null
      ws.onclose = null
      ws.close()
      ws = null
    }
  }

  const resetBook = (): void => {
    synced = false
    lastSeq = null
    bids.clear()
    asks.clear()
  }

  const resubscribe = (): void => {
    if (stopped || resubscribeTimer !== null) return
    resetBook()
    cleanupSocket()
    resubscribeTimer = setTimeout(() => {
      resubscribeTimer = null
      if (!stopped && symbol) connect()
    }, RESUBSCRIBE_DELAY_MS)
  }

  const handleMessage = (msg: BitgetBookMessage): void => {
    if (msg.event || msg.arg?.channel !== 'books' || msg.arg?.instId !== symbol) return
    const data = msg.data?.[0]
    if (!data) return
    if (msg.action === 'snapshot') {
      bids.clear()
      asks.clear()
      applySide(bids, data.bids)
      applySide(asks, data.asks)
      lastSeq = data.seq ?? null
      synced = true
      commit()
      return
    }
    if (msg.action !== 'update' || !synced) return
    if (data.pseq !== undefined && lastSeq !== null && data.pseq !== lastSeq) {
      resubscribe()
      return
    }
    applySide(bids, data.bids)
    applySide(asks, data.asks)
    lastSeq = data.seq ?? lastSeq
    commit()
  }

  const connect = (): void => {
    cleanupSocket()
    if (!symbol) return
    resetBook()
    const next = new WebSocket(BITGET_WS_URL)
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      next.send(JSON.stringify({ op: 'subscribe', args: [{ instType, channel: 'books', instId: symbol }] }))
      pingTimer = setInterval(() => {
        if (next === ws && next.readyState === WebSocket.OPEN) next.send('ping')
      }, PING_INTERVAL_MS)
    }
    next.onmessage = (event: MessageEvent<string>) => {
      if (next !== ws || event.data === 'pong') return
      let parsed: BitgetBookMessage
      try {
        parsed = JSON.parse(event.data) as BitgetBookMessage
      } catch {
        return
      }
      handleMessage(parsed)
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
      resetBook()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      commit()
      if (nextSymbol) connect()
    },
    stop: () => {
      stopped = true
      resetBook()
      cleanupSocket()
    },
  }
}
