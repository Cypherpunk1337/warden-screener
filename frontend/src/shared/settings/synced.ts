import { reactive, shallowRef, watch, type ShallowRef } from 'vue'
import { cloneJson, toJson, type Json } from './json'
import {
  notifySectionChanged,
  readInitialSection,
  readLegacyJson,
  registerSection,
  writeLegacyJson,
} from './store'

interface SyncedOptions<T> {
  name: string
  parse: (raw: unknown) => T
  legacyKey?: string
  readLegacy?: () => Json | undefined
  writeLegacy?: (value: T) => void
  typed?: boolean
}

const legacyReader = <T>(opts: SyncedOptions<T>): (() => Json | undefined) => {
  if (opts.readLegacy) return opts.readLegacy
  const key = opts.legacyKey
  return key ? () => readLegacyJson(key) : () => undefined
}

const legacyWriter = <T>(opts: SyncedOptions<T>, parse: (raw: Json | undefined) => T): ((value: Json) => void) => {
  if (opts.writeLegacy) {
    const write = opts.writeLegacy
    return (value) => write(parse(value))
  }
  const key = opts.legacyKey
  return key ? (value) => writeLegacyJson(key, value) : () => undefined
}

const parser = <T>(parse: (raw: unknown) => T) => (raw: Json | undefined): T => parse(cloneJson(raw))

const isPlainRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const replaceInPlace = (target: Record<string, unknown>, source: Record<string, unknown>): void => {
  for (const key of Object.keys(target)) {
    if (!(key in source)) delete target[key]
  }
  for (const [key, value] of Object.entries(source)) {
    const current = target[key]
    if (isPlainRecord(current) && isPlainRecord(value)) replaceInPlace(current, value)
    else target[key] = value
  }
}

const replaceReactive = <T extends object>(target: T, next: T): void => {
  if (isPlainRecord(target) && isPlainRecord(next)) replaceInPlace(target, next)
}

export const syncedReactive = <T extends object>(opts: SyncedOptions<T>): T => {
  const parse = parser(opts.parse)
  const readLegacy = legacyReader(opts)
  const state = reactive(parse(readInitialSection(opts.name, readLegacy))) as T
  registerSection({
    name: opts.name,
    typed: opts.typed,
    snapshot: () => toJson(state),
    normalize: (raw) => toJson(parse(raw)),
    apply: (raw) => replaceReactive(state, parse(raw)),
    readLegacy,
    writeLegacy: legacyWriter(opts, parse),
  })
  watch(state, () => notifySectionChanged(opts.name), { deep: true })
  return state
}

export const syncedRef = <T>(opts: SyncedOptions<T>): ShallowRef<T> => {
  const parse = parser(opts.parse)
  const readLegacy = legacyReader(opts)
  const state = shallowRef<T>(parse(readInitialSection(opts.name, readLegacy)))
  registerSection({
    name: opts.name,
    typed: opts.typed,
    snapshot: () => toJson(state.value),
    normalize: (raw) => toJson(parse(raw)),
    apply: (raw) => {
      state.value = parse(raw)
    },
    readLegacy,
    writeLegacy: legacyWriter(opts, parse),
  })
  watch(state, () => notifySectionChanged(opts.name), { deep: true })
  return state
}
