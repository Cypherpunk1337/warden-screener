import { ref } from 'vue'
import type { Exchange } from '@/shared/api'

const STORAGE_KEY = 'symbol_search_recent_v1'
const RECENT_LIMIT = 10

export interface RecentMarket {
  symbol: string
  exchange: Exchange
}

const isRecentMarket = (value: unknown): value is RecentMarket => {
  if (!value || typeof value !== 'object') return false
  const item = value as Record<string, unknown>
  return typeof item.symbol === 'string' && item.symbol.length > 0 && typeof item.exchange === 'string'
}

const readStored = (): RecentMarket[] => {
  if (typeof window === 'undefined') return []
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    const result: RecentMarket[] = []
    for (const item of parsed) {
      if (!isRecentMarket(item)) continue
      result.push({ symbol: item.symbol.toUpperCase(), exchange: item.exchange })
      if (result.length >= RECENT_LIMIT) break
    }
    return result
  } catch {
    return []
  }
}

const writeStored = (items: RecentMarket[]): void => {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(items))
  } catch {
    return
  }
}

const recentMarkets = ref<RecentMarket[]>(readStored())

export const useRecentMarkets = () => {
  const rememberMarket = (symbol: string, exchange: Exchange): void => {
    const normalized = symbol.toUpperCase()
    const rest = recentMarkets.value.filter(
      (item) => !(item.symbol === normalized && item.exchange === exchange),
    )
    recentMarkets.value = [{ symbol: normalized, exchange }, ...rest].slice(0, RECENT_LIMIT)
    writeStored(recentMarkets.value)
  }

  return { recentMarkets, rememberMarket }
}
