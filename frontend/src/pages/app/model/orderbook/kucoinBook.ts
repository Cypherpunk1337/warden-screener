import { kucoinFrameText, kucoinWsUrl } from '@/shared/api/kucoin-candles'
import type { Exchange } from '@/shared/api'
import type { BookLevel, OrderBookEmit, OrderBookSource } from './types'

const PING_INTERVAL_MS = 15_000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const RESUBSCRIBE_DELAY_MS = 500

interface KucoinBookData {
  a?: string[][]
  b?: string[][]
  s?: string
  O?: number
  C?: number
}

interface KucoinBookMessage {
  T?: string
  t?: string
  d?: KucoinBookData
}

export const createKucoinBook = (emit: OrderBookEmit, market: 'futures' | 'spot'): OrderBookSource => {
  const tradeType = market === 'spot' ? 'SPOT' : 'FUTURES'
  const exchange: Exchange = market === 'spot' ? 'kucoin_spot' : 'kucoin_futures'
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

  const handleMessage = (msg: KucoinBookMessage): void => {
    if (msg.T !== `obu.${tradeType}` || msg.d?.s !== symbol) return
    const data = msg.d
    if (msg.t === 'snapshot') {
      bids.clear()
      asks.clear()
      applySide(bids, data.b)
      applySide(asks, data.a)
      lastSeq = data.C ?? null
      synced = true
      commit()
      return
    }
    if (msg.t !== 'delta' || !synced) return
    if (data.C !== undefined && lastSeq !== null && data.C <= lastSeq) return
    if (data.O !== undefined && lastSeq !== null && data.O !== lastSeq + 1) {
      resubscribe()
      return
    }
    applySide(bids, data.b)
    applySide(asks, data.a)
    lastSeq = data.C ?? lastSeq
    commit()
  }

  const connect = (): void => {
    cleanupSocket()
    if (!symbol) return
    resetBook()
    const next = new WebSocket(kucoinWsUrl(exchange))
    next.binaryType = 'arraybuffer'
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      next.send(JSON.stringify({ id: 'obu', action: 'SUBSCRIBE', channel: 'obu', tradeType, symbol, depth: 'increment@10ms' }))
      pingTimer = setInterval(() => {
        if (next === ws && next.readyState === WebSocket.OPEN) next.send(JSON.stringify({ id: 'ping', op: 'ping' }))
      }, PING_INTERVAL_MS)
    }
    next.onmessage = (event: MessageEvent<string | ArrayBuffer>) => {
      if (next !== ws) return
      const frame = kucoinFrameText(event.data)
      if (frame === null) return
      let parsed: KucoinBookMessage
      try {
        parsed = JSON.parse(frame) as KucoinBookMessage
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
