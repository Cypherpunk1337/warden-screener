import { toRaw } from 'vue'
import { apiClient } from '@/shared/api/client'
import { ApiClientError } from '@/shared/api/http-client'
import type { SettingsDocumentResponse } from '@/shared/api/types'
import { realtimeWsClient } from '@/shared/ws'
import type { RdsSettingsUpdatedPayload, RealtimeIncomingMessage } from '@/shared/ws/types'
import { applyMergePatch, cloneJson, createMergePatch, isJsonObject, jsonEqual, type Json, type JsonObject } from './json'

export const SETTINGS_SCHEMA = 1
export const LOCAL_USER_ID = 'local'

const FLUSH_DELAY_MS = 800
const CACHE_SAVE_DELAY_MS = 300
const REFRESH_MIN_INTERVAL_MS = 15_000
const ADOPT_MAX_ATTEMPTS = 3
const RETRY_DELAYS_MS = [1_000, 3_000, 10_000, 30_000]
const FIRST_LOAD_WAIT_MS = 5_000
const LAST_USER_KEY = 'settings:v1:last-user'
const DOC_CACHE_PREFIX = 'settings:v1:doc:'
const IMPORTED_KEY = 'settings:v1:imported'
const IMPORT_OWNER_KEY = 'settings:v1:import-owner'
const LEGACY_FP_PREFIX = 'settings:v1:legacy-fp:'
const FINAL_ERROR_STATUSES = new Set([400, 403, 404, 409, 413, 422])

const MIGRATIONS: Record<number, (data: JsonObject) => JsonObject> = {}

export interface SectionDefinition {
  name: string
  typed?: boolean
  snapshot: () => Json
  normalize: (raw: Json | undefined) => Json
  apply: (raw: Json | undefined) => void
  readLegacy: () => Json | undefined
  writeLegacy: (value: Json) => void
}

interface SettingsDocument {
  schema: number
  rev: number
  data: JsonObject
}

interface CachedEntry {
  value: Json
  base: Json
  tab: string
}

interface CachedDoc {
  schema: number
  rev: number
  data: JsonObject | null
  local: Record<string, CachedEntry[]>
}

interface StaleSection {
  entries: CachedEntry[]
  snapshot: Json
}

export interface DraftSession {
  origins: Map<string, Json>
}

interface LegacyFingerprint {
  uid: string
  keys: Record<string, string | null>
}

type LegacySource = (key: string) => string | null

export const settingsClientId: string = typeof crypto !== 'undefined' && 'randomUUID' in crypto
  ? crypto.randomUUID()
  : `${Date.now()}-${Math.random().toString(36).slice(2)}`

const sections = new Map<string, SectionDefinition>()
const appliedHandlers = new Map<string, Set<() => void>>()
const hydratedHandlers = new Set<() => void>()
const serverDocumentHandlers = new Set<(data: JsonObject) => void>()
const drawingsHandlers = new Set<(markets: string[]) => void>()
const flushers = new Set<(keepalive: boolean) => Promise<void>>()
const normalizedBase = new Map<string, Json>()
const dirty = new Set<string>()
const staleLocal = new Map<string, StaleSection>()
const adoptedEntries = new Set<string>()
const draftOrigins = new WeakMap<object, Json>()

let userId: string | null = null
let generation = 0
let hydratePromise: Promise<void> | null = null
let schema = SETTINGS_SCHEMA
let rev = 0
let serverData: JsonObject = {}
let baseReady = false
let serverDocumentReady = false
let lastRefreshAt = 0
let flushTimer: ReturnType<typeof setTimeout> | null = null
let retryTimer: ReturnType<typeof setTimeout> | null = null
let cacheTimer: ReturnType<typeof setTimeout> | null = null
let flushInflight: Promise<void> | null = null
let retryAttempt = 0
let realtimeBound = false
let legacyReconciled = false
let legacyMirror = false
let trustNextRemote = false
let legacySource: LegacySource | null = null

const readKey = (key: string): string | null => {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

const writeKey = (key: string, value: string): boolean => {
  try {
    localStorage.setItem(key, value)
    return true
  } catch {
    return false
  }
}

const removeKey = (key: string): void => {
  try {
    localStorage.removeItem(key)
  } catch {
    return
  }
}

const parseJson = (raw: string | null): Json | undefined => {
  if (raw === null) return undefined
  try {
    return JSON.parse(raw) as Json
  } catch {
    return undefined
  }
}

const readCachedDoc = (uid: string): CachedDoc | null => {
  const parsed = parseJson(readKey(DOC_CACHE_PREFIX + uid))
  if (!isJsonObject(parsed)) return null
  const local: Record<string, CachedEntry[]> = {}
  if (isJsonObject(parsed.local)) {
    for (const [name, list] of Object.entries(parsed.local)) {
      if (!Array.isArray(list)) continue
      const entries: CachedEntry[] = []
      for (const entry of list) {
        if (!isJsonObject(entry) || !('value' in entry) || !('base' in entry)) continue
        entries.push({ value: entry.value, base: entry.base, tab: typeof entry.tab === 'string' ? entry.tab : '' })
      }
      if (entries.length > 0) local[name] = entries
    }
  }
  const data = isJsonObject(parsed.data) ? parsed.data : null
  if (data === null && Object.keys(local).length === 0) return null
  return {
    schema: typeof parsed.schema === 'number' ? parsed.schema : SETTINGS_SCHEMA,
    rev: typeof parsed.rev === 'number' ? parsed.rev : 0,
    data,
    local,
  }
}

export const lastSettingsUser = (): string | null => readKey(LAST_USER_KEY)

export const readLegacyRaw = (key: string): string | null => (legacySource ? legacySource(key) : readKey(key))

const withLegacySource = <T>(source: LegacySource, read: () => T): T => {
  const previous = legacySource
  legacySource = source
  try {
    return read()
  } finally {
    legacySource = previous
  }
}

const captureLegacy = (def: SectionDefinition): { value: Json | undefined; keys: Record<string, string | null> } => {
  const keys: Record<string, string | null> = {}
  const value = withLegacySource((key) => {
    const raw = readKey(key)
    keys[key] = raw
    return raw
  }, def.readLegacy)
  return { value, keys }
}

const readFingerprint = (name: string): LegacyFingerprint | null => {
  const parsed = parseJson(readKey(LEGACY_FP_PREFIX + name))
  if (!isJsonObject(parsed) || typeof parsed.uid !== 'string' || !isJsonObject(parsed.keys)) return null
  const keys: Record<string, string | null> = {}
  for (const [key, raw] of Object.entries(parsed.keys)) {
    if (typeof raw === 'string' || raw === null) keys[key] = raw
  }
  return { uid: parsed.uid, keys }
}

const recordFingerprint = (def: SectionDefinition, uid: string): void => {
  if (def.typed) {
    removeKey(LEGACY_FP_PREFIX + def.name)
    return
  }
  const { keys } = captureLegacy(def)
  if (Object.keys(keys).length === 0 || !writeKey(LEGACY_FP_PREFIX + def.name, JSON.stringify({ uid, keys }))) {
    removeKey(LEGACY_FP_PREFIX + def.name)
  }
}

const rollbackPatch = (def: SectionDefinition, uid: string): Json | undefined => {
  if (def.typed) return undefined
  const fp = readFingerprint(def.name)
  if (!fp || fp.uid !== uid) return undefined
  if (Object.entries(fp.keys).every(([key, raw]) => readKey(key) === raw)) return undefined
  const current = captureLegacy(def)
  if (Object.values(current.keys).every((raw) => raw === null)) return undefined
  const before = withLegacySource((key) => (Object.prototype.hasOwnProperty.call(fp.keys, key) ? (fp.keys[key] ?? null) : readKey(key)), def.readLegacy)
  return createMergePatch(def.normalize(before), def.normalize(current.value))
}

export const readInitialSection = (name: string, readLegacy: () => Json | undefined): Json | undefined => {
  const uid = lastSettingsUser()
  const cached = uid ? readCachedDoc(uid) : null
  const entries = cached?.local[name]
  const last = entries?.[entries.length - 1]
  if (last) return last.value
  return cached?.data ? cached.data[name] : readLegacy()
}

export const readLegacyJson = (key: string): Json | undefined => parseJson(readLegacyRaw(key))

export const writeLegacyJson = (key: string, value: Json): void => {
  writeKey(key, JSON.stringify(value))
}

const saveCacheNow = (): void => {
  if (cacheTimer !== null) {
    clearTimeout(cacheTimer)
    cacheTimer = null
  }
  if (!userId || (!baseReady && normalizedBase.size === 0)) return
  const existing = readCachedDoc(userId)
  const local: Record<string, CachedEntry[]> = {}
  for (const def of sections.values()) {
    const snap = def.snapshot()
    const entries = (existing?.local[def.name] ?? []).filter((entry) => {
      if (entry.tab === settingsClientId) return false
      if (staleLocal.size > 0) return true
      return !adoptedEntries.has(entryKey(def.name, entry)) && !jsonEqual(entry.value, snap)
    })
    const base = normalizedBase.get(def.name)
    if (dirty.has(def.name) && base !== undefined) entries.push({ value: snap, base, tab: settingsClientId })
    if (entries.length > 0) local[def.name] = entries
  }
  const keepExisting = existing?.data && (!baseReady || (existing.schema === schema && existing.rev > rev))
  const doc = keepExisting && existing
    ? { schema: existing.schema, rev: existing.rev, data: existing.data, local }
    : { schema, rev, data: baseReady ? serverData : null, local }
  writeKey(DOC_CACHE_PREFIX + userId, JSON.stringify(doc))
}

const saveCacheSoon = (): void => {
  if (cacheTimer !== null) return
  cacheTimer = setTimeout(saveCacheNow, CACHE_SAVE_DELAY_MS)
}

const notifyApplied = (name: string): void => {
  const handlers = appliedHandlers.get(name)
  if (!handlers) return
  for (const handler of handlers) handler()
}

const baseOf = (def: SectionDefinition): Json => normalizedBase.get(def.name) ?? def.normalize(serverData[def.name])

const recomputeDirty = (): void => {
  for (const def of sections.values()) {
    const base = normalizedBase.get(def.name)
    if (base === undefined) continue
    if (jsonEqual(def.snapshot(), base)) dirty.delete(def.name)
    else dirty.add(def.name)
  }
}

const rebasePatch = (patch: Json, base: Json | undefined, server: Json | undefined): Json | undefined => {
  if (!isJsonObject(patch)) return jsonEqual(base, server) ? patch : undefined
  const out: JsonObject = {}
  for (const [key, value] of Object.entries(patch)) {
    const b = isJsonObject(base) ? base[key] : undefined
    const sv = isJsonObject(server) ? server[key] : undefined
    const kept = isJsonObject(value) && (isJsonObject(b) || isJsonObject(sv))
      ? rebasePatch(value, b, sv)
      : jsonEqual(b, sv) ? value : undefined
    if (kept !== undefined) out[key] = kept
  }
  return Object.keys(out).length > 0 ? out : undefined
}

const entryKey = (name: string, entry: CachedEntry): string => `${entry.tab}|${name}|${JSON.stringify(entry.value)}`

const stalePatches = (entries: CachedEntry[], server: Json | undefined): Json[] => {
  const out: Json[] = []
  for (const entry of entries) {
    const patch = createMergePatch(entry.base, entry.value)
    const rebased = patch === undefined ? undefined : rebasePatch(patch, entry.base, server)
    if (rebased !== undefined) out.push(rebased)
  }
  return out
}

const applyPatches = (raw: Json | undefined, patches: Json[]): Json | undefined =>
  patches.reduce<Json | undefined>((acc, patch) => applyMergePatch(acc, patch), raw)

const applyDocument = (next: SettingsDocument, fromServer = true): void => {
  const pending = new Map<string, Json[]>()
  for (const def of sections.values()) {
    const stale = staleLocal.get(def.name)
    const patches: Json[] = []
    if (stale) {
      patches.push(...stalePatches(stale.entries, def.normalize(next.data[def.name])))
      const fresh = createMergePatch(stale.snapshot, def.snapshot())
      if (fresh !== undefined) patches.push(fresh)
    } else if (dirty.has(def.name)) {
      const localPatch = createMergePatch(baseOf(def), def.snapshot())
      if (localPatch !== undefined) patches.push(localPatch)
    }
    if (patches.length > 0) pending.set(def.name, patches)
  }
  if (fromServer) {
    staleLocal.clear()
    trustNextRemote = false
  }
  serverData = next.data
  rev = next.rev
  schema = next.schema
  baseReady = true
  for (const def of sections.values()) {
    const raw = serverData[def.name]
    normalizedBase.set(def.name, def.normalize(raw))
    const patches = pending.get(def.name)
    def.apply(patches === undefined ? raw : applyPatches(raw, patches))
    notifyApplied(def.name)
  }
  recomputeDirty()
  saveCacheSoon()
  if (dirty.size > 0) scheduleFlush()
  if (fromServer) {
    serverDocumentReady = true
    for (const handler of serverDocumentHandlers) handler(serverData)
  }
}

const adoptCachedEntries = (local: Record<string, CachedEntry[]>): void => {
  staleLocal.clear()
  for (const [name, entries] of Object.entries(local)) {
    const def = sections.get(name)
    if (!def) continue
    for (const entry of entries) adoptedEntries.add(entryKey(name, entry))
    if (baseReady) {
      def.apply(applyPatches(serverData[name], stalePatches(entries, normalizedBase.get(name))))
      notifyApplied(name)
    }
    staleLocal.set(name, { entries, snapshot: def.snapshot() })
  }
  recomputeDirty()
}

export const registerSection = (def: SectionDefinition): void => {
  sections.set(def.name, def)
  if (baseReady) {
    normalizedBase.set(def.name, def.normalize(serverData[def.name]))
    def.apply(serverData[def.name])
    notifyApplied(def.name)
    recomputeDirty()
  }
}

export const overrideSectionLegacy = (name: string, readLegacy: () => Json | undefined, writeLegacy: (value: Json) => void): void => {
  const def = sections.get(name)
  if (def) sections.set(name, { ...def, readLegacy, writeLegacy })
}

export const onSectionApplied = (name: string, handler: () => void): (() => void) => {
  let handlers = appliedHandlers.get(name)
  if (!handlers) {
    handlers = new Set()
    appliedHandlers.set(name, handlers)
  }
  handlers.add(handler)
  return () => {
    handlers.delete(handler)
  }
}

export const onSettingsHydrated = (handler: () => void): (() => void) => {
  hydratedHandlers.add(handler)
  return () => {
    hydratedHandlers.delete(handler)
  }
}

export const onServerDocument = (handler: (data: JsonObject) => void): (() => void) => {
  serverDocumentHandlers.add(handler)
  if (serverDocumentReady) handler(serverData)
  return () => {
    serverDocumentHandlers.delete(handler)
  }
}

export const onDrawingsChanged = (handler: (markets: string[]) => void): (() => void) => {
  drawingsHandlers.add(handler)
  return () => {
    drawingsHandlers.delete(handler)
  }
}

export const onSettingsFlush = (handler: (keepalive: boolean) => Promise<void>): (() => void) => {
  flushers.add(handler)
  return () => {
    flushers.delete(handler)
  }
}

export const currentSettingsUser = (): string | null => userId

export const currentSettingsGeneration = (): number => generation

export const isLegacyImportDone = (): boolean => readKey(IMPORTED_KEY) !== null

export const claimLegacyImport = (uid: string): boolean => {
  const owner = readKey(IMPORT_OWNER_KEY)
  if (owner === null) {
    writeKey(IMPORT_OWNER_KEY, uid)
    return true
  }
  return owner === uid
}

export const openDraftSession = (): DraftSession => ({
  origins: new Map([...sections.values()].map((def) => [def.name, def.snapshot()])),
})

export const commitDraftSession = (session: DraftSession, commit: () => void): void => {
  const before = new Map([...sections.values()].map((def) => [def.name, def.snapshot()]))
  commit()
  for (const def of sections.values()) {
    const origin = session.origins.get(def.name)
    const prev = before.get(def.name)
    const after = def.snapshot()
    if (origin === undefined || prev === undefined || jsonEqual(after, prev)) continue
    const changes = createMergePatch(origin, after)
    const next = changes === undefined ? prev : applyMergePatch(prev, changes)
    if (!jsonEqual(next, after)) def.apply(next)
    session.origins.set(def.name, after)
  }
}

export const recordDraftOrigin = <T extends object>(name: string, draft: T): T => {
  const def = sections.get(name)
  if (def) draftOrigins.set(toRaw(draft), def.snapshot())
  return draft
}

export const commitSectionDraft = (name: string, draft: object, commit: () => void): void => {
  const def = sections.get(name)
  const origin = draftOrigins.get(toRaw(draft))
  if (!def || origin === undefined) {
    commit()
    return
  }
  const before = def.snapshot()
  commit()
  const after = def.snapshot()
  const changes = createMergePatch(origin, after)
  const next = changes === undefined ? before : applyMergePatch(before, changes)
  if (!jsonEqual(next, after)) def.apply(next)
  draftOrigins.set(toRaw(draft), after)
}

const markLegacyImportDone = (): void => {
  writeKey(IMPORTED_KEY, new Date().toISOString())
}

export const notifySectionChanged = (name: string): void => {
  const def = sections.get(name)
  if (!def || !userId) return
  const snap = def.snapshot()
  if (legacyReconciled && legacyMirror) {
    def.writeLegacy(snap)
    recordFingerprint(def, userId)
  }
  const base = normalizedBase.get(name)
  if (base === undefined) return
  if (jsonEqual(snap, base)) {
    dirty.delete(name)
  } else {
    dirty.add(name)
    scheduleFlush()
  }
  saveCacheSoon()
}

const scheduleFlush = (): void => {
  if (!baseReady || staleLocal.size > 0 || flushTimer !== null || retryTimer !== null) return
  flushTimer = setTimeout(() => {
    flushTimer = null
    void flushSettings()
  }, FLUSH_DELAY_MS)
}

const scheduleRetry = (): void => {
  if (retryTimer !== null) return
  const delay = RETRY_DELAYS_MS[Math.min(retryAttempt, RETRY_DELAYS_MS.length - 1)]
  retryAttempt += 1
  retryTimer = setTimeout(() => {
    retryTimer = null
    if (!baseReady || !legacyReconciled) {
      void refreshSettings()
      return
    }
    void flushSettings()
  }, delay)
}

const isFinalError = (err: unknown): err is ApiClientError =>
  err instanceof ApiClientError && FINAL_ERROR_STATUSES.has(err.status)

const sendGroup = async (names: string[], keepalive: boolean, gen: number): Promise<void> => {
  const patch: JsonObject = {}
  for (const name of names) {
    const def = sections.get(name)
    if (!def) {
      dirty.delete(name)
      continue
    }
    const sectionPatch = createMergePatch(baseOf(def), def.snapshot())
    if (sectionPatch === undefined) {
      dirty.delete(name)
      continue
    }
    patch[name] = sectionPatch
  }
  const sentNames = Object.keys(patch)
  if (sentNames.length === 0) return

  const expectedRev = rev + 1
  try {
    const res = await apiClient.patchSettings(schema, patch, settingsClientId, keepalive)
    if (gen !== generation) return
    if (res.schema === schema && res.rev < rev) {
      recomputeDirty()
      saveCacheSoon()
      return
    }
    const nextData = { ...serverData }
    for (const name of sentNames) {
      const patched = applyMergePatch(nextData[name], patch[name] ?? null)
      nextData[name] = patched
      const def = sections.get(name)
      if (def) normalizedBase.set(name, def.normalize(patched))
    }
    serverData = nextData
    for (const name of sentNames) {
      const def = sections.get(name)
      const base = normalizedBase.get(name)
      if (def && base !== undefined && jsonEqual(def.snapshot(), base)) dirty.delete(name)
    }
    const raced = res.rev !== expectedRev && res.rev !== rev
    rev = res.rev
    schema = res.schema
    saveCacheSoon()
    if (raced || sentNames.some((name) => sections.get(name)?.typed)) void refreshSettings()
  } catch (err) {
    if (gen !== generation) return
    if (!isFinalError(err)) throw err
    for (const name of sentNames) dirty.delete(name)
    await refreshSettings()
  }
}

export const flushSettings = async (keepalive = false): Promise<void> => {
  if (flushTimer !== null) {
    clearTimeout(flushTimer)
    flushTimer = null
  }
  if (!userId || !baseReady || staleLocal.size > 0 || dirty.size === 0) return
  if (flushInflight) {
    await flushInflight
    if (dirty.size > 0) return flushSettings(keepalive)
    return
  }
  const gen = generation
  flushInflight = (async () => {
    try {
      const names = [...dirty]
      const plain = names.filter((name) => !sections.get(name)?.typed)
      const groups = plain.length > 0 ? [plain] : []
      for (const name of names) {
        if (sections.get(name)?.typed) groups.push([name])
      }
      for (const group of groups) {
        if (gen !== generation) return
        await sendGroup(group, keepalive, gen)
      }
      retryAttempt = 0
    } catch {
      if (gen === generation) scheduleRetry()
    } finally {
      if (gen === generation) flushInflight = null
    }
  })()
  await flushInflight
}

export const flushAllSettings = async (keepalive = false): Promise<void> => {
  await Promise.all([flushSettings(keepalive), ...[...flushers].map((flush) => flush(keepalive))])
}

const missingKeys = (local: Json, existing: Json, defaults: Json): Json | undefined => {
  if (!isJsonObject(local) || !isJsonObject(existing)) return undefined
  const out: JsonObject = {}
  for (const [key, value] of Object.entries(local)) {
    if (key in existing) continue
    if (isJsonObject(defaults) && jsonEqual(value, defaults[key])) continue
    out[key] = value
  }
  return Object.keys(out).length > 0 ? out : undefined
}

const collectLegacy = (server: JsonObject | null): JsonObject => {
  const out: JsonObject = {}
  for (const def of sections.values()) {
    const raw = def.readLegacy()
    if (raw === undefined) continue
    const normalized = def.normalize(raw)
    const defaults = def.normalize(undefined)
    if (jsonEqual(normalized, defaults)) continue
    const existing = server?.[def.name]
    if (existing === undefined) {
      out[def.name] = normalized
      continue
    }
    const missing = missingKeys(normalized, existing, defaults)
    if (missing !== undefined) out[def.name] = missing
  }
  return out
}

const patchGroups = (patch: JsonObject): JsonObject[] =>
  [pickSections(patch, false), ...Object.entries(pickSections(patch, true)).map(([name, value]) => ({ [name]: value }))].filter(
    (group) => Object.keys(group).length > 0,
  )

const sendImportGroups = async (doc: SettingsDocument, patch: JsonObject, gen: number): Promise<SettingsDocument> => {
  let current = doc
  for (const group of patchGroups(patch)) {
    try {
      const res = await apiClient.patchSettings(SETTINGS_SCHEMA, group, settingsClientId)
      const data = { ...current.data }
      for (const [name, sectionPatch] of Object.entries(group)) data[name] = applyMergePatch(data[name], sectionPatch)
      current = { schema: res.schema, rev: res.rev, data }
    } catch (err) {
      if (!isFinalError(err)) throw err
    }
    if (gen !== generation) return current
  }
  return current
}

const pickSections = (data: JsonObject, typed: boolean): JsonObject => {
  const out: JsonObject = {}
  for (const [name, value] of Object.entries(data)) {
    if (Boolean(sections.get(name)?.typed) === typed) out[name] = value
  }
  return out
}

const toDocument = (doc: SettingsDocumentResponse): SettingsDocument => ({
  schema: doc.schema,
  rev: doc.rev,
  data: isJsonObject(doc.data as Json) ? (cloneJson(doc.data as Json) as JsonObject) : {},
})

const migrate = (data: JsonObject, from: number): JsonObject => {
  let out = data
  for (let version = from; version < SETTINGS_SCHEMA; version += 1) {
    const step = MIGRATIONS[version]
    if (step) out = step(out)
  }
  return out
}

const conflictRev = (err: unknown): number | null => {
  if (!(err instanceof ApiClientError) || err.status !== 409 || !isJsonObject(err.payload as Json)) return null
  const payload = err.payload as JsonObject
  return payload.code === 'REV_CONFLICT' && typeof payload.rev === 'number' ? payload.rev : null
}

const fetchDocument = async (): Promise<SettingsDocument> => toDocument(await apiClient.getSettings(SETTINGS_SCHEMA))

const adoptRemote = async (remote: SettingsDocument, uid: string, gen: number): Promise<void> => {
  let doc = remote
  for (let attempt = 0; attempt < ADOPT_MAX_ATTEMPTS; attempt += 1) {
    if (doc.rev === 0 || doc.schema >= SETTINGS_SCHEMA) break
    const migrated = migrate(doc.data, doc.schema)
    try {
      const res = await apiClient.putSettings(SETTINGS_SCHEMA, 0, migrated, settingsClientId)
      doc = { schema: res.schema, rev: res.rev, data: migrated }
    } catch (err) {
      const targetRev = conflictRev(err)
      if (targetRev === null) throw err
      const fresh = await fetchDocument()
      if (gen !== generation) return
      if (fresh.schema >= SETTINGS_SCHEMA) {
        doc = fresh
        break
      }
      const res = await apiClient.putSettings(SETTINGS_SCHEMA, targetRev, migrate(fresh.data, fresh.schema), settingsClientId).catch((putErr: unknown) => {
        if (conflictRev(putErr) === null) throw putErr
        return null
      })
      doc = res ? { schema: res.schema, rev: res.rev, data: migrate(fresh.data, fresh.schema) } : await fetchDocument()
    }
    if (gen !== generation) return
  }

  const ownsLegacy = isLegacyImportDone() || claimLegacyImport(uid)
  if (!isLegacyImportDone() && ownsLegacy) {
    if (doc.rev === 0) {
      const plain = pickSections(collectLegacy(null), false)
      if (Object.keys(plain).length > 0) {
        try {
          const res = await apiClient.putSettings(SETTINGS_SCHEMA, 0, plain, settingsClientId)
          doc = { schema: res.schema, rev: res.rev, data: plain }
        } catch (err) {
          if (!isFinalError(err)) throw err
          doc = await fetchDocument()
        }
        if (gen !== generation) return
      }
    }
    doc = await sendImportGroups(doc, collectLegacy(doc.data), gen)
    if (gen !== generation) return
    markLegacyImportDone()
  }

  if (!legacyReconciled && ownsLegacy) {
    doc = await pushRollbackEdits(doc, uid, gen)
    if (gen !== generation) return
  }

  if (!trustNextRemote && baseReady && doc.schema === schema && doc.rev < rev) {
    if (!legacyReconciled) scheduleRetry()
    return
  }
  applyDocument(doc)
  if (!legacyReconciled) {
    legacyMirror = ownsLegacy
    if (legacyMirror) {
      for (const def of sections.values()) {
        def.writeLegacy(def.snapshot())
        recordFingerprint(def, uid)
      }
    }
    legacyReconciled = true
  }
}

const pushRollbackEdits = async (doc: SettingsDocument, uid: string, gen: number): Promise<SettingsDocument> => {
  const edits: JsonObject = {}
  for (const def of sections.values()) {
    const sectionPatch = rollbackPatch(def, uid)
    if (sectionPatch !== undefined) edits[def.name] = sectionPatch
  }
  return sendImportGroups(doc, edits, gen)
}

export const refreshSettings = async (): Promise<void> => {
  const uid = userId
  const gen = generation
  if (!uid) return
  try {
    const doc = await fetchDocument()
    if (gen !== generation) return
    lastRefreshAt = Date.now()
    await adoptRemote(doc, uid, gen)
    if (legacyReconciled) retryAttempt = 0
  } catch {
    if (gen === generation) scheduleRetry()
  }
}

const refreshIfStale = (): void => {
  if (!userId || Date.now() - lastRefreshAt < REFRESH_MIN_INTERVAL_MS) return
  void refreshSettings()
  for (const handler of drawingsHandlers) handler([])
}

const isSettingsUpdated = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: 'settings.updated'; payload: RdsSettingsUpdatedPayload } =>
  msg.type === 'settings.updated' && typeof (msg as Record<string, unknown>).payload === 'object'

const onRealtimeMessage = (msg: RealtimeIncomingMessage): void => {
  if (!userId || !isSettingsUpdated(msg)) return
  const payload = msg.payload
  if (payload.origin === settingsClientId) return
  if (payload.kind === 'drawings') {
    const markets = payload.markets ?? []
    for (const handler of drawingsHandlers) handler(markets)
    return
  }
  if (payload.rev !== rev || payload.schema !== schema) void refreshSettings()
}

const bindGlobalListeners = (): void => {
  if (realtimeBound || typeof window === 'undefined') return
  realtimeBound = true
  realtimeWsClient.onMessage(onRealtimeMessage, ['settings.updated'])
  realtimeWsClient.onOpen(refreshIfStale)
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') refreshIfStale()
  })
  window.addEventListener('online', () => {
    if (!userId) return
    void flushAllSettings()
    void refreshSettings()
  })
  window.addEventListener('pagehide', () => {
    saveCacheNow()
    void flushAllSettings(true)
  })
}

const adoptProvisionalBase = (): void => {
  for (const def of sections.values()) {
    if (!normalizedBase.has(def.name)) normalizedBase.set(def.name, staleLocal.get(def.name)?.snapshot ?? def.snapshot())
  }
  recomputeDirty()
}

export const hydrateSettings = (uid: string): Promise<void> => {
  if (userId === uid && hydratePromise) return hydratePromise
  userId = uid
  generation += 1
  legacyReconciled = false
  legacyMirror = false
  trustNextRemote = true
  const gen = generation
  writeKey(LAST_USER_KEY, uid)
  bindGlobalListeners()
  hydratePromise = (async () => {
    const cached = readCachedDoc(uid)
    staleLocal.clear()
    adoptedEntries.clear()
    if (cached?.data) applyDocument({ schema: cached.schema, rev: cached.rev, data: cached.data }, false)
    if (cached) adoptCachedEntries(cached.local)
    const remote = refreshSettings().then(() => {
      if (gen !== generation) return
      if (!baseReady) adoptProvisionalBase()
      for (const handler of hydratedHandlers) handler()
    })
    if (cached?.data) return
    await Promise.race([remote, new Promise<void>((resolve) => setTimeout(resolve, FIRST_LOAD_WAIT_MS))])
    if (gen === generation && !baseReady) adoptProvisionalBase()
  })()
  return hydratePromise
}
