import { HYPERLIQUID_WS_URL } from '@/shared/api/hyperliquid-candles'
import type { BookLevel, OrderBookEmit, OrderBookSource } from './types'

const PING_INTERVAL_MS = 30_000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000

interface HyperliquidBookLevel {
  px?: string
  sz?: string
}

interface HyperliquidBookMessage {
  channel?: string
  data?: {
    coin?: string
    levels?: HyperliquidBookLevel[][]
  }
}

export const createHyperliquidBook = (emit: OrderBookEmit): OrderBookSource => {
  let ws: WebSocket | null = null
  let symbol = ''
  let stopped = false
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS

  const toLevels = (rows: HyperliquidBookLevel[] | undefined): BookLevel[] => {
    if (!rows) return []
    const out: BookLevel[] = []
    for (const row of rows) {
      const price = Number(row.px)
      const qty = Number(row.sz)
      if (!Number.isFinite(price) || !Number.isFinite(qty) || qty <= 0) continue
      out.push({ price, qty })
    }
    return out
  }

  const clearPing = (): void => {
    if (pingTimer !== null) {
      clearInterval(pingTimer)
      pingTimer = null
    }
  }

  const cleanupSocket = (): void => {
    clearPing()
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (ws) {
      const socket = ws
      ws = null
      socket.onopen = null
      socket.onmessage = null
      socket.onclose = null
      socket.close()
    }
  }

  const handleMessage = (parsed: HyperliquidBookMessage): void => {
    if (parsed.channel !== 'l2Book' || parsed.data?.coin !== symbol) return
    const [rawBids, rawAsks] = parsed.data.levels ?? []
    emit({ bids: toLevels(rawBids), asks: toLevels(rawAsks), synced: true })
  }

  const connect = (): void => {
    cleanupSocket()
    if (!symbol) return
    emit({ bids: [], asks: [], synced: false })
    const next = new WebSocket(HYPERLIQUID_WS_URL)
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      next.send(JSON.stringify({ method: 'subscribe', subscription: { type: 'l2Book', coin: symbol } }))
      pingTimer = setInterval(() => {
        if (next === ws && next.readyState === WebSocket.OPEN) next.send(JSON.stringify({ method: 'ping' }))
      }, PING_INTERVAL_MS)
    }
    next.onmessage = (event: MessageEvent<string>) => {
      if (next !== ws) return
      let parsed: HyperliquidBookMessage
      try {
        parsed = JSON.parse(event.data) as HyperliquidBookMessage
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
    start(next: string) {
      if (next === symbol) return
      symbol = next
      stopped = false
      connect()
    },
    stop() {
      stopped = true
      symbol = ''
      cleanupSocket()
      emit({ bids: [], asks: [], synced: false })
    },
  }
}
