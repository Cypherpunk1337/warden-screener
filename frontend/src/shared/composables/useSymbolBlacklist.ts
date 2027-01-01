import { computed } from 'vue'
import { syncedRef } from '@/shared/settings'

const STORAGE_KEY = 'warden:symbol-blacklist'

const parseStored = (parsed: unknown): string[] => {
  try {
    if (!Array.isArray(parsed)) return []
    const seen = new Set<string>()
    const out: string[] = []
    for (const value of parsed) {
      if (typeof value !== 'string') continue
      const normalized = value.trim().toUpperCase()
      if (!normalized || seen.has(normalized)) continue
      seen.add(normalized)
      out.push(normalized)
    }
    return out
  } catch {
    return []
  }
}

const blacklist = syncedRef<string[]>({ name: 'symbolBlacklist', legacyKey: STORAGE_KEY, parse: parseStored })
const blacklistSet = computed<ReadonlySet<string>>(() => new Set(blacklist.value))

const normalize = (symbol: string): string => symbol.trim().toUpperCase()

const isBlacklisted = (symbol: string): boolean => blacklistSet.value.has(normalize(symbol))

const addToBlacklist = (symbol: string): void => {
  const value = normalize(symbol)
  if (!value) return
  if (blacklistSet.value.has(value)) return
  blacklist.value = [...blacklist.value, value]
}

const removeFromBlacklist = (symbol: string): void => {
  const value = normalize(symbol)
  if (!blacklistSet.value.has(value)) return
  blacklist.value = blacklist.value.filter((s) => s !== value)
}

const clearBlacklist = (): void => {
  if (blacklist.value.length === 0) return
  blacklist.value = []
}

const setBlacklist = (list: string[]): void => {
  const seen = new Set<string>()
  const next: string[] = []
  for (const value of list) {
    const normalized = normalize(value)
    if (!normalized || seen.has(normalized)) continue
    seen.add(normalized)
    next.push(normalized)
  }
  blacklist.value = next
}

export const useSymbolBlacklist = () => ({
  blacklist,
  blacklistSet,
  isBlacklisted,
  addToBlacklist,
  removeFromBlacklist,
  clearBlacklist,
  setBlacklist,
})
