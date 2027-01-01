import { computed, onBeforeUnmount, ref, shallowRef, triggerRef } from 'vue'
import type { DensityEventItem, DensityFilter, DensityMode, DensitySubscriptionFilter } from '@/shared/api/types'
import {
  matchesSubscription,
  realtimeWsClient,
  type RealtimeIncomingMessage,
  type WsConnectionStatus,
} from '@/shared/ws'

const isRdsDensityMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'density'; payload: DensityEventItem } =>
  message.type === 'density' && typeof (message as Record<string, unknown>).payload === 'object'

const isWsErrorMessage = (
  message: RealtimeIncomingMessage,
): message is RealtimeIncomingMessage & { type: 'error'; message: string } =>
  message.type === 'error' && typeof (message as Record<string, unknown>).message === 'string'

export const buildDensityKey = (item: DensityEventItem): string =>
  item.kind === 'cluster' && item.cluster_id
    ? `${item.exchange}:${item.market_type}:${item.symbol}:cluster:${item.cluster_id}`
    : `${item.exchange}:${item.market_type}:${item.symbol}:${item.side}:${item.price}`

export type DensityDelta =
  | { reset: true; items: RealtimeDensityItem[] }
  | { reset: false; upserted: RealtimeDensityItem[]; deleted: string[] }

export interface RealtimeDensityItem extends DensityEventItem {
  key: string
  source: 'api' | 'ws'
  receivedAt: number
}

export interface DensitySubscribeOptions {
  symbol?: string
  baseAsset?: string
  filters?: DensityFilter[]
  maxDistance?: number
  mode?: DensityMode
  densityFilter?: DensitySubscriptionFilter
}

const generateSubscriptionId = (): string => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `sub-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

const REACTIVITY_TRIGGER_INTERVAL_MS = 500

export const useRealtimeDensities = (options?: { autoConnect?: boolean }) => {
  const autoConnect = options?.autoConnect ?? true
  const subscriptionId = generateSubscriptionId()

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const error = ref<string | null>(null)
  const densities = shallowRef<RealtimeDensityItem[]>([])
  const isSubscribed = ref(false)
  const currentOptions = ref<DensitySubscribeOptions | null>(null)

  let densitiesByKey: Record<string, RealtimeDensityItem> = {}
  let pendingUpserts: Record<string, RealtimeDensityItem> = {}
  let pendingDeletes = new Set<string>()
  let rafId = 0
  let reactivityTimer: ReturnType<typeof setTimeout> | null = null
  let arrayDirty = false

  const flushListeners: Array<() => void> = []
  const deltaListeners: Array<(delta: DensityDelta) => void> = []

  const onDelta = (handler: (delta: DensityDelta) => void): (() => void) => {
    deltaListeners.push(handler)
    return () => {
      const idx = deltaListeners.indexOf(handler)
      if (idx >= 0) deltaListeners.splice(idx, 1)
    }
  }

  const onFlush = (handler: () => void): (() => void) => {
    flushListeners.push(handler)
    return () => {
      const idx = flushListeners.indexOf(handler)
      if (idx >= 0) flushListeners.splice(idx, 1)
    }
  }

  const rebuildArrayInPlace = (): void => {
    const arr = densities.value
    arr.length = 0
    for (const key in densitiesByKey) {
      arr.push(densitiesByKey[key]!)
    }
  }

  const flushUpdates = (): void => {
    rafId = 0
    if (Object.keys(pendingUpserts).length === 0 && pendingDeletes.size === 0) return

    const upserted: RealtimeDensityItem[] = []
    const deleted: string[] = []

    for (const key of pendingDeletes) {
      if (densitiesByKey[key] === undefined) continue
      delete densitiesByKey[key]
      deleted.push(key)
    }
    for (const key in pendingUpserts) {
      const item = pendingUpserts[key]!
      densitiesByKey[key] = item
      upserted.push(item)
    }
    pendingUpserts = {}
    pendingDeletes = new Set<string>()

    for (const listener of deltaListeners) listener({ reset: false, upserted, deleted })

    arrayDirty = true

    for (const listener of flushListeners) listener()

    if (!reactivityTimer) {
      reactivityTimer = setTimeout(() => {
        reactivityTimer = null
        snapshot()
        triggerRef(densities)
      }, REACTIVITY_TRIGGER_INTERVAL_MS)
    }
  }

  const snapshot = (): RealtimeDensityItem[] => {
    if (arrayDirty) {
      rebuildArrayInPlace()
      arrayDirty = false
    }
    return densities.value
  }

  const scheduleFlush = (): void => {
    if (rafId === 0) {
      rafId = requestAnimationFrame(flushUpdates)
    }
  }

  const offStatus = realtimeWsClient.onStatus((nextStatus) => {
    status.value = nextStatus
  })

  const offMessage = realtimeWsClient.onMessage((message) => {
    if (isWsErrorMessage(message)) {
      error.value = message.message
      return
    }

    if (!isSubscribed.value) {
      return
    }

    if (isRdsDensityMessage(message)) {
      if (!matchesSubscription(message, subscriptionId)) return
      const event = message.payload
      if (event.event_type === 'approach' || event.event_type === 'erosion') {
        return
      }
      const key = buildDensityKey(event)

      if (event.event_type === 'disappeared') {
        delete pendingUpserts[key]
        pendingDeletes.add(key)
        scheduleFlush()
        return
      }

      pendingDeletes.delete(key)
      pendingUpserts[key] = {
        ...event,
        key,
        source: 'ws',
        receivedAt: Date.now(),
      }
      scheduleFlush()
    }
  }, ['density', 'error'])

  const offOpen = realtimeWsClient.onOpen(() => {
    if (!isSubscribed.value) {
      return
    }
    realtimeWsClient.send({
      type: 'subscribe',
      channel: 'density',
      subscription_id: subscriptionId,
      symbol: currentOptions.value?.symbol,
      base_asset: currentOptions.value?.baseAsset,
      filters: currentOptions.value?.filters,
      max_distance: currentOptions.value?.maxDistance,
      mode: currentOptions.value?.mode,
      density_filter: currentOptions.value?.densityFilter,
    })
  })

  if (autoConnect) {
    realtimeWsClient.connect()
  }

  onBeforeUnmount(() => {
    if (rafId !== 0) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    if (reactivityTimer) {
      clearTimeout(reactivityTimer)
      reactivityTimer = null
    }
    offStatus()
    offMessage()
    offOpen()
  })

  const densityCount = computed(() => densities.value.length)

  const replaceFromApi = (items: DensityEventItem[]): void => {
    if (rafId !== 0) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    pendingUpserts = {}
    pendingDeletes = new Set<string>()

    const now = Date.now()
    arrayDirty = false
    densitiesByKey = {}
    for (const item of items) {
      const key = buildDensityKey(item)
      densitiesByKey[key] = {
        ...item,
        key,
        source: 'api',
        receivedAt: now,
      }
    }
    rebuildArrayInPlace()
    triggerRef(densities)

    for (const listener of deltaListeners) listener({ reset: true, items: densities.value })
    for (const listener of flushListeners) listener()
  }

  const buildSubscriptionKey = (opts: DensitySubscribeOptions | null): string => {
    if (!opts) {
      return '*'
    }
    return `${buildTargetKey(opts)}|d:${opts.maxDistance ?? 0}|m:${opts.mode ?? ''}|f:${opts.densityFilter ? JSON.stringify(opts.densityFilter) : ''}`
  }

  const buildTargetKey = (opts: DensitySubscribeOptions): string => {
    if (opts.symbol) {
      return `symbol:${opts.symbol}`
    }
    if (opts.baseAsset) {
      return `base:${opts.baseAsset}`
    }
    if (opts.filters && opts.filters.length > 0) {
      return opts.filters.map((f) => `${f.exchange}:${f.market_type}`).join('|')
    }
    return '*'
  }

  const subscribe = (opts?: DensitySubscribeOptions): void => {
    const nextOpts = opts ?? null
    const nextKey = buildSubscriptionKey(nextOpts)
    const currentKey = buildSubscriptionKey(currentOptions.value)
    if (isSubscribed.value && nextKey === currentKey) {
      return
    }
    isSubscribed.value = true
    currentOptions.value = nextOpts
    error.value = null
    if (status.value === 'open') {
      realtimeWsClient.send({
        type: 'subscribe',
        channel: 'density',
        subscription_id: subscriptionId,
        symbol: nextOpts?.symbol,
        base_asset: nextOpts?.baseAsset,
        filters: nextOpts?.filters,
        max_distance: nextOpts?.maxDistance,
        mode: nextOpts?.mode,
        density_filter: nextOpts?.densityFilter,
      })
      return
    }
    realtimeWsClient.connect()
  }

  const unsubscribe = (): void => {
    isSubscribed.value = false
    currentOptions.value = null
    if (rafId !== 0) {
      cancelAnimationFrame(rafId)
      rafId = 0
    }
    pendingUpserts = {}
    pendingDeletes = new Set<string>()
    densitiesByKey = {}
    densities.value.length = 0
    triggerRef(densities)
    if (status.value === 'open' || status.value === 'connecting' || status.value === 'reconnecting') {
      realtimeWsClient.send({ type: 'unsubscribe', channel: 'density', subscription_id: subscriptionId })
    }
  }

  return {
    status,
    error,
    densities,
    snapshot,
    densityCount,
    isSubscribed,
    onFlush,
    onDelta,
    replaceFromApi,
    subscribe,
    unsubscribe,
  }
}
