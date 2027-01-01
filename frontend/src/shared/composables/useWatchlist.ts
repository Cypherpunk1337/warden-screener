import { computed } from 'vue'
import { syncedRef } from '@/shared/settings'

const WATCHLIST_STORAGE_KEY = 'watchlist_v1'

export const WATCHLIST_GROUPS = ['green', 'red', 'teal', 'amber'] as const

export type WatchlistGroup = typeof WATCHLIST_GROUPS[number]

export const WATCHLIST_GROUP_COLORS: Record<WatchlistGroup, string> = {
  green: '#4ade80',
  red: '#f87171',
  teal: '#2dd4bf',
  amber: '#f59e0b',
}

export const watchGroupRank = (group: WatchlistGroup | null): number =>
  group === null ? WATCHLIST_GROUPS.length : WATCHLIST_GROUPS.indexOf(group)

const isWatchlistGroup = (value: unknown): value is WatchlistGroup =>
  typeof value === 'string' && (WATCHLIST_GROUPS as readonly string[]).includes(value)

const parseWatchlist = (parsed: unknown): Record<string, WatchlistGroup> => {
  try {
    const result: Record<string, WatchlistGroup> = {}
    if (Array.isArray(parsed)) {
      for (const item of parsed) {
        if (typeof item === 'string') result[item] = 'amber'
      }
      return result
    }
    if (parsed && typeof parsed === 'object') {
      const obj = parsed as Record<string, unknown>
      for (const [key, value] of Object.entries(obj)) {
        if (isWatchlistGroup(value)) result[key] = value
      }
    }
    return result
  } catch {
    return {}
  }
}

const stored = syncedRef<Record<string, WatchlistGroup>>({ name: 'watchlist', legacyKey: WATCHLIST_STORAGE_KEY, parse: parseWatchlist })

export const useWatchlist = () => {
  const watchlist = computed<Record<string, WatchlistGroup>>(() => stored.value)

  const watchGroup = (marketKey: string): WatchlistGroup | null => watchlist.value[marketKey] ?? null

  const setWatchGroup = (marketKey: string, group: WatchlistGroup | null): void => {
    const current = stored.value
    if (group === null) {
      if (!(marketKey in current)) return
      const next = { ...current }
      delete next[marketKey]
      stored.value = next
    } else {
      stored.value = { ...current, [marketKey]: group }
    }
  }

  return { watchlist, watchGroup, setWatchGroup }
}
