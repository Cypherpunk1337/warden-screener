import type { BookLevel, OrderBookEmit, OrderBookSnapshot, OrderBookSource } from './types'

const OKX_PUBLIC_WS = 'wss://ws.okx.com:8443/ws/v5/public'
const OKX_REST_BASE = 'https://www.okx.com'
const PING_INTERVAL_MS = 25_000
const RECONNECT_INITIAL_DELAY_MS = 1000
const RECONNECT_MAX_DELAY_MS = 30_000
const CHECKSUM_LEVELS = 25
const CHECKSUM_FAIL_LIMIT = 3
const RESUBSCRIBE_DELAY_MS = 500

const crcTable: number[] = (() => {
  const table = new Array<number>(256)
  for (let n = 0; n < 256; n += 1) {
    let c = n
    for (let k = 0; k < 8; k += 1) {
      c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    }
    table[n] = c >>> 0
  }
  return table
})()

const crc32 = (input: string): number => {
  let c = 0xffffffff
  for (let i = 0; i < input.length; i += 1) {
    c = crcTable[(c ^ input.charCodeAt(i)) & 0xff] ^ (c >>> 8)
  }
  return (c ^ 0xffffffff) | 0
}

interface OkxLevel {
  priceStr: string
  szStr: string
}

interface OkxBookData {
  asks?: string[][]
  bids?: string[][]
  checksum?: number
  prevSeqId?: number
  seqId?: number
}

interface OkxMessage {
  event?: string
  arg?: { channel?: string; instId?: string }
  action?: string
  data?: OkxBookData[]
}

interface OkxInstrument {
  ctVal?: string
  ctMult?: string
}

interface OkxBookOptions {
  convertContracts: boolean
}

export const createOkxBook = (emit: OrderBookEmit, options: OkxBookOptions): OrderBookSource => {
  const bids = new Map<string, string>()
  const asks = new Map<string, string>()

  let ws: WebSocket | null = null
  let symbol = ''
  let stopped = false
  let synced = false
  let contractBase = 1
  let lastSeqId: number | null = null
  let checksumFails = 0
  let instrumentAbort: AbortController | null = null
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let resubscribeTimer: ReturnType<typeof setTimeout> | null = null
  let reconnectDelay = RECONNECT_INITIAL_DELAY_MS

  const sortedLevels = (map: Map<string, string>, descending: boolean): OkxLevel[] => {
    const out: OkxLevel[] = []
    for (const [priceStr, szStr] of map) out.push({ priceStr, szStr })
    out.sort((l, r) => (descending ? Number(r.priceStr) - Number(l.priceStr) : Number(l.priceStr) - Number(r.priceStr)))
    return out
  }

  const toBookLevels = (levels: OkxLevel[]): BookLevel[] => {
    const out: BookLevel[] = []
    for (const lvl of levels) {
      const price = Number(lvl.priceStr)
      const qty = Number(lvl.szStr) * contractBase
      if (!Number.isFinite(price) || qty <= 0) continue
      out.push({ price, qty })
    }
    return out
  }

  const buildSnapshot = (sortedBids: OkxLevel[], sortedAsks: OkxLevel[]): OrderBookSnapshot => ({
    bids: toBookLevels(sortedBids),
    asks: toBookLevels(sortedAsks),
    synced,
  })

  const commit = (): void => {
    emit(buildSnapshot(sortedLevels(bids, true), sortedLevels(asks, false)))
  }

  const applySide = (map: Map<string, string>, rows: string[][] | undefined): void => {
    if (!rows) return
    for (const row of rows) {
      const priceStr = row[0]
      const szStr = row[1]
      if (Number(szStr) === 0) map.delete(priceStr)
      else map.set(priceStr, szStr)
    }
  }

  const verifyChecksum = (sortedBids: OkxLevel[], sortedAsks: OkxLevel[], expected: number): boolean => {
    const parts: string[] = []
    for (let i = 0; i < CHECKSUM_LEVELS; i += 1) {
      if (i < sortedBids.length) parts.push(sortedBids[i].priceStr, sortedBids[i].szStr)
      if (i < sortedAsks.length) parts.push(sortedAsks[i].priceStr, sortedAsks[i].szStr)
    }
    return crc32(parts.join(':')) === (expected | 0)
  }

  const handleData = (action: string | undefined, data: OkxBookData): void => {
    if (action === 'snapshot') {
      bids.clear()
      asks.clear()
      applySide(bids, data.bids)
      applySide(asks, data.asks)
      lastSeqId = data.seqId ?? null
      checksumFails = 0
      synced = true
      commit()
      return
    }
    if (action !== 'update') return
    if (!synced) return
    if (data.prevSeqId !== undefined && data.prevSeqId !== lastSeqId && data.prevSeqId !== data.seqId) {
      resubscribe()
      return
    }
    applySide(bids, data.bids)
    applySide(asks, data.asks)
    lastSeqId = data.seqId ?? lastSeqId
    const sortedBids = sortedLevels(bids, true)
    const sortedAsks = sortedLevels(asks, false)
    if (data.checksum !== undefined && !verifyChecksum(sortedBids, sortedAsks, data.checksum)) {
      checksumFails += 1
      if (checksumFails >= CHECKSUM_FAIL_LIMIT) {
        resubscribe()
        return
      }
    } else {
      checksumFails = 0
    }
    emit(buildSnapshot(sortedBids, sortedAsks))
  }

  const handleMessage = (msg: OkxMessage): void => {
    if (msg.event) return
    if (msg.arg?.channel !== 'books' || msg.arg?.instId !== symbol) return
    const row = msg.data?.[0]
    if (!row) return
    handleData(msg.action, row)
  }

  const fetchInstrument = async (forSymbol: string): Promise<void> => {
    if (instrumentAbort) instrumentAbort.abort()
    const ctrl = new AbortController()
    instrumentAbort = ctrl
    try {
      const url = `${OKX_REST_BASE}/api/v5/public/instruments?instType=SWAP&instId=${encodeURIComponent(forSymbol)}`
      const resp = await fetch(url, { signal: ctrl.signal })
      if (!resp.ok) throw new Error(`instruments status ${resp.status}`)
      const json = (await resp.json()) as { data?: OkxInstrument[] }
      if (ctrl.signal.aborted || forSymbol !== symbol || stopped) return
      const inst = json.data?.[0]
      const ctVal = Number(inst?.ctVal)
      const ctMult = Number(inst?.ctMult)
      contractBase = (Number.isFinite(ctVal) && ctVal > 0 ? ctVal : 1) * (Number.isFinite(ctMult) && ctMult > 0 ? ctMult : 1)
      if (synced) commit()
    } catch (err) {
      if (ctrl.signal.aborted) return
      console.error('[okxBook] instrument fetch failed', err)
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
    if (resubscribeTimer !== null) {
      clearTimeout(resubscribeTimer)
      resubscribeTimer = null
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

  const resubscribe = (): void => {
    if (stopped || resubscribeTimer !== null) return
    synced = false
    lastSeqId = null
    checksumFails = 0
    bids.clear()
    asks.clear()
    cleanupSocket()
    resubscribeTimer = setTimeout(() => {
      resubscribeTimer = null
      if (!stopped && symbol) connect()
    }, RESUBSCRIBE_DELAY_MS)
  }

  const connect = (): void => {
    cleanupSocket()
    if (!symbol) return
    synced = false
    lastSeqId = null
    bids.clear()
    asks.clear()
    const next = new WebSocket(OKX_PUBLIC_WS)
    ws = next
    next.onopen = () => {
      if (next !== ws) return
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      next.send(JSON.stringify({ op: 'subscribe', args: [{ channel: 'books', instId: symbol }] }))
      pingTimer = setInterval(() => {
        if (next === ws && next.readyState === WebSocket.OPEN) next.send('ping')
      }, PING_INTERVAL_MS)
    }
    next.onmessage = (event: MessageEvent<string>) => {
      if (next !== ws) return
      if (event.data === 'pong') return
      let parsed: OkxMessage
      try {
        parsed = JSON.parse(event.data) as OkxMessage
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
      lastSeqId = null
      contractBase = 1
      bids.clear()
      asks.clear()
      reconnectDelay = RECONNECT_INITIAL_DELAY_MS
      commit()
      if (nextSymbol) {
        if (options.convertContracts) void fetchInstrument(nextSymbol)
        connect()
      }
    },
    stop: () => {
      stopped = true
      synced = false
      bids.clear()
      asks.clear()
      if (instrumentAbort) {
        instrumentAbort.abort()
        instrumentAbort = null
      }
      cleanupSocket()
    },
  }
}
