import { chartDataClient } from '@/shared/api/market-data'
import type { Exchange } from '@/shared/api/types'

const cache = new Map<Exchange, number>()
const inflight = new Map<Exchange, Promise<number | null>>()

export const ensureServerTimeOffsetMs = (exchange: Exchange): Promise<number | null> => {
  const cached = cache.get(exchange)
  if (cached !== undefined) return Promise.resolve(cached)

  const existing = inflight.get(exchange)
  if (existing) return existing

  const promise = (async () => {
    const localBefore = Date.now()
    const serverMs = await chartDataClient.getServerTimeMs(exchange).catch(() => null)
    if (serverMs === null) return null
    const localAfter = Date.now()
    const rtt = Math.max(0, localAfter - localBefore)
    const offset = serverMs + Math.floor(rtt / 2) - localAfter
    cache.set(exchange, offset)
    return offset
  })().finally(() => {
    inflight.delete(exchange)
  })

  inflight.set(exchange, promise)
  return promise
}
