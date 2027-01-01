import { ASTER_FUTURES_REST_URL, ASTER_FUTURES_WS_URL, ASTER_SPOT_REST_URL, ASTER_SPOT_WS_URL } from '@/shared/api/aster-candles'
import type { BookLevel, OrderBookEmit, OrderBookSnapshot, OrderBookSource } from './types'

const ASTER_DEPTH_SNAPSHOT_LIMIT = 1000
const ASTER_DEPTH_STREAM_SPEED = '100ms'

interface DepthEvent {
  e?: string
  U?: number
  u?: number
  pu?: number
  b?: [string, string][]
  a?: [string, string][]
}

interface RestSnapshot {
  lastUpdateId: number
  bids: [string, string][]
  asks: [string, string][]
}

const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const RESYNC_DEBOUNCE_MS = 1000

export const createAsterBook = (emit: OrderBookEmit, market: 'futures' | 'spot'): OrderBookSource => {
  const wsBase = market === 'spot' ? ASTER_SPOT_WS_URL : ASTER_FUTURES_WS_URL
  const depthUrl = market === 'spot' ? `${ASTER_SPOT_REST_URL}/api/v1/depth` : `${ASTER_FUTURES_REST_URL}/fapi/v1/depth`
  const bids = new Map<string, number>()
  const asks = new Map<string, number>()

  let ws: WebSocket | null = null
  let symbol = ''
  let stopped = false
  let lastUpdateId: number | null = null
  let prevU: number | null = null
  let awaitingFirst = false
  let buffer: DepthEvent[] = []
  let snapshotAbort: AbortController | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS
  let resyncTimer: ReturnType<typeof setTimeout> | null = null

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
    synced: !awaitingFirst && lastUpdateId !== null,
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

  const applyEvent = (ev: DepthEvent): void => {
    applySide(bids, ev.b)
    applySide(asks, ev.a)
    prevU = ev.u ?? prevU
  }

  const handleEvent = (ev: DepthEvent): void => {
    if (ev.e !== 'depthUpdate') return
    if (lastUpdateId === null) {
      buffer.push(ev)
      return
    }
    if ((ev.u ?? -1) < lastUpdateId) return
    if (awaitingFirst) {
      if ((ev.U ?? Infinity) <= lastUpdateId + 1 && (ev.u ?? -1) >= lastUpdateId) {
        applyEvent(ev)
        awaitingFirst = false
        commit()
      } else if ((ev.U ?? Infinity) > lastUpdateId + 1) {
        scheduleResync()
      }
      return
    }
    if (prevU !== null && ev.pu !== prevU) {
      scheduleResync()
      return
    }
    applyEvent(ev)
    commit()
  }

  const fetchSnapshot = async (forSymbol: string): Promise<void> => {
    if (snapshotAbort) snapshotAbort.abort()
    const ctrl = new AbortController()
    snapshotAbort = ctrl
    try {
      const url = `${depthUrl}?symbol=${forSymbol.toUpperCase()}&limit=${ASTER_DEPTH_SNAPSHOT_LIMIT}`
      const resp = await fetch(url, { signal: ctrl.signal })
      if (!resp.ok) throw new Error(`depth status ${resp.status}`)
      const snap = (await resp.json()) as RestSnapshot
      if (ctrl.signal.aborted || forSymbol !== symbol || stopped) return
      bids.clear()
      asks.clear()
      for (const [p, q] of snap.bids) {
        const qty = Number(q)
        if (qty > 0) bids.set(p, qty)
      }
      for (const [p, q] of snap.asks) {
        const qty = Number(q)
        if (qty > 0) asks.set(p, qty)
      }
      lastUpdateId = snap.lastUpdateId
      prevU = null
      awaitingFirst = true
      const pending = buffer
      buffer = []
      for (const ev of pending) handleEvent(ev)
      commit()
    } catch (err) {
      if (ctrl.signal.aborted) return
      console.error('[asterBook] snapshot failed', err)
      scheduleResync()
    }
  }

  const clearResync = (): void => {
    if (resyncTimer !== null) {
      clearTimeout(resyncTimer)
      resyncTimer = null
    }
  }

  const scheduleResync = (): void => {
    if (stopped || resyncTimer !== null) return
    lastUpdateId = null
    prevU = null
    awaitingFirst = false
    buffer = []
    resyncTimer = setTimeout(() => {
      resyncTimer = null
      if (!stopped && symbol) void fetchSnapshot(symbol)
    }, RESYNC_DEBOUNCE_MS)
  }

  const clearReconnect = (): void => {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  const cleanupSocket = (): void => {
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
    lastUpdateId = null
    prevU = null
    awaitingFirst = false
    buffer = []
    const next = new WebSocket(`${wsBase}/${symbol.toLowerCase()}@depth@${ASTER_DEPTH_STREAM_SPEED}`)
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      void fetchSnapshot(symbol)
    }
    next.onmessage = (event: MessageEvent<string>) => {
      if (next !== ws) return
      let parsed: DepthEvent
      try {
        parsed = JSON.parse(event.data) as DepthEvent
      } catch {
        return
      }
      handleEvent(parsed)
    }
    next.onerror = () => {
      // close handler triggers reconnect
    }
    next.onclose = () => {
      if (next !== ws) return
      ws = null
      if (stopped) return
      const delay = reconnectDelay
      reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_DELAY_MS)
      reconnectTimer = setTimeout(() => {
        reconnectTimer = null
        if (!stopped && symbol) connect()
      }, delay)
    }
  }

  const reset = (): void => {
    clearResync()
    if (snapshotAbort) {
      snapshotAbort.abort()
      snapshotAbort = null
    }
    bids.clear()
    asks.clear()
    lastUpdateId = null
    prevU = null
    awaitingFirst = false
    buffer = []
  }

  return {
    start: (nextSymbol: string) => {
      symbol = nextSymbol
      stopped = false
      reset()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      commit()
      if (nextSymbol) connect()
    },
    stop: () => {
      stopped = true
      reset()
      cleanupSocket()
    },
  }
}
