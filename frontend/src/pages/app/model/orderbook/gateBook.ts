import { GATE_REST_URL, GATE_SPOT_WS_URL, GATE_FUTURES_WS_URL } from '@/shared/api/gate-candles'
import { EMPTY_SNAPSHOT, type BookLevel, type OrderBookEmit, type OrderBookSource } from './types'

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

export const createGateBook = (emit: OrderBookEmit, market: 'spot' | 'futures'): OrderBookSource => {
  let socket: WebSocket | null = null
  let abort: AbortController | null = null
  let reconnect: ReturnType<typeof setTimeout> | null = null
  let ping: ReturnType<typeof setInterval> | null = null
  let generation = 0
  let stopped = true
  let symbol = ''
  let multiplier = 1
  let lastId = 0
  let delay = 1000
  const channel = `${market}.order_book`

  const levels = (rows: unknown, descending: boolean): BookLevel[] => {
    if (!Array.isArray(rows)) return []
    const result: BookLevel[] = []
    for (const row of rows) {
      const price = Number(Array.isArray(row) ? row[0] : record(row) ? row.p : undefined)
      const qty = Number(Array.isArray(row) ? row[1] : record(row) ? row.s : undefined) * multiplier
      if (Number.isFinite(price) && Number.isFinite(qty) && price > 0 && qty > 0) result.push({ price, qty })
    }
    return result.sort((a, b) => descending ? b.price - a.price : a.price - b.price)
  }

  const schedule = (): void => {
    if (stopped || reconnect !== null) return
    emit(EMPTY_SNAPSHOT)
    reconnect = setTimeout(() => { reconnect = null; void connect() }, delay)
    delay = Math.min(delay * 2, 30000)
  }

  const connect = async (): Promise<void> => {
    const current = ++generation
    abort?.abort()
    abort = new AbortController()
    try {
      if (market === 'futures') {
        const response = await fetch(`${GATE_REST_URL}/futures/usdt/contracts/${encodeURIComponent(symbol)}`, { signal: abort.signal })
        if (!response.ok) throw new Error(`Gate contract: ${response.status}`)
        const data: unknown = await response.json()
        const value = record(data) ? Number(data.quanto_multiplier) : NaN
        if (!Number.isFinite(value) || value <= 0) throw new Error('Invalid Gate contract multiplier')
        if (stopped || current !== generation) return
        multiplier = value
      }
      if (stopped || current !== generation) return
      lastId = 0
      const next = new WebSocket(market === 'spot' ? GATE_SPOT_WS_URL : GATE_FUTURES_WS_URL)
      socket = next
      next.addEventListener('open', () => {
        if (current !== generation || stopped) { next.close(); return }
        next.send(JSON.stringify({ time: Math.floor(Date.now() / 1000), channel, event: 'subscribe', payload: [symbol, '100', market === 'spot' ? '100ms' : '0'] }))
        ping = setInterval(() => {
          if (next.readyState === WebSocket.OPEN) next.send(JSON.stringify({ time: Math.floor(Date.now() / 1000), channel: `${market}.ping` }))
        }, 20000)
      })
      next.addEventListener('message', (event) => {
        if (current !== generation || stopped) return
        let data: unknown
        try { data = JSON.parse(event.data) } catch { return }
        if (!record(data) || data.channel !== channel) return
        if (data.error) { next.close(); return }
        if (data.event !== (market === 'spot' ? 'update' : 'all') || !record(data.result)) return
        const row = data.result
        if ((market === 'spot' ? row.s : row.contract) !== symbol) return
        const id = Number(market === 'spot' ? row.lastUpdateId : row.id)
        if (!Number.isSafeInteger(id) || id <= lastId) return
        lastId = id
        delay = 1000
        emit({ bids: levels(row.bids, true), asks: levels(row.asks, false), synced: true })
      })
      next.addEventListener('close', () => {
        if (current !== generation) return
        if (ping !== null) { clearInterval(ping); ping = null }
        socket = null
        schedule()
      })
      next.addEventListener('error', () => next.close())
    } catch {
      if (current === generation && !stopped) schedule()
    }
  }

  const stop = (): void => {
    stopped = true
    generation += 1
    abort?.abort()
    abort = null
    if (reconnect !== null) clearTimeout(reconnect)
    if (ping !== null) clearInterval(ping)
    reconnect = null
    ping = null
    socket?.close()
    socket = null
  }

  return {
    start: (value) => { stop(); symbol = value.toUpperCase(); stopped = false; delay = 1000; void connect() },
    stop,
  }
}
