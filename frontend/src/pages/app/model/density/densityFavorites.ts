import { readLegacyJson, syncedReactive, type Json } from '@/shared/settings'

const V2_STORAGE_KEY = 'density-settings'
const LEGACY_STORAGE_KEY = 'density-settings-legacy'

export interface DensityFavorites {
  v2: string[]
  legacy: string[]
}

const strings = (value: unknown): string[] =>
  Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []

const favoritesOf = (raw: Json | undefined): string[] =>
  typeof raw === 'object' && raw !== null && !Array.isArray(raw) ? strings(raw.favorites) : []

const writeFavorites = (key: string, favorites: string[]): void => {
  try {
    const raw = readLegacyJson(key)
    const base = typeof raw === 'object' && raw !== null && !Array.isArray(raw) ? raw : {}
    localStorage.setItem(key, JSON.stringify({ ...base, favorites }))
  } catch {
    return
  }
}

const parse = (raw: unknown): DensityFavorites => {
  const source = typeof raw === 'object' && raw !== null ? (raw as { v2?: unknown; legacy?: unknown }) : {}
  return { v2: strings(source.v2), legacy: strings(source.legacy) }
}

export const densityFavorites = syncedReactive<DensityFavorites>({
  name: 'densityFavorites',
  parse,
  readLegacy: () => {
    const v2 = favoritesOf(readLegacyJson(V2_STORAGE_KEY))
    const legacy = favoritesOf(readLegacyJson(LEGACY_STORAGE_KEY))
    return v2.length > 0 || legacy.length > 0 ? { v2, legacy } : undefined
  },
  writeLegacy: (value) => {
    writeFavorites(V2_STORAGE_KEY, value.v2)
    writeFavorites(LEGACY_STORAGE_KEY, value.legacy)
  },
})
