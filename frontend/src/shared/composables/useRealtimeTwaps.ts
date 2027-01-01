import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import type { TwapItem, TwapSide, TwapSliceItem, TwapStatus } from '@/shared/api/types'
import {
  realtimeWsClient,
  subscriptionIdsOf,
  type RealtimeIncomingMessage,
  type TwapEventPayload,
  type WsConnectionStatus,
} from '@/shared/ws'

const TWAP_CHANNELS = [
  'twap.detected',
  'twap.started',
  'twap.slice',
  'twap.milestone',
  'twap.finished',
  'twap.terminated',
  'twap.error',
] as const

export type TwapChannel = (typeof TWAP_CHANNELS)[number]

export interface UseRealtimeTwapsOptions {
  autoConnect?: boolean
  coin?: Ref<string | null | undefined>
  subscriptionScope?: string
  channels?: readonly TwapChannel[]
  dropClosed?: boolean
}

const isTwapMessage = (
  msg: RealtimeIncomingMessage,
): msg is RealtimeIncomingMessage & { type: TwapChannel; payload: TwapEventPayload } => {
  if (typeof msg.type !== 'string') return false
  if (!TWAP_CHANNELS.includes(msg.type as TwapChannel)) return false
  return typeof (msg as Record<string, unknown>).payload === 'object'
}

const normalizeSide = (raw: string): TwapSide => (raw === 'sell' || raw === 'A' ? 'sell' : 'buy')

const buildItemFromPayload = (p: TwapEventPayload, status: TwapStatus): TwapItem => ({
  twap_id: p.twap_id,
  hash: p.hash ?? '',
  user: p.user,
  coin: p.coin,
  market_type: p.market_type,
  side: normalizeSide(p.side),
  sz: p.sz,
  minutes: p.minutes,
  randomize: p.randomize,
  reduce_only: p.reduce_only,
  started_at: p.started_at,
  executed_sz: p.executed_sz,
  executed_ntl: p.executed_ntl,
  total_ntl_at_detect: p.total_ntl,
  status,
  description: p.description,
  published_milestones: typeof p.milestone === 'number' ? [p.milestone] : [],
  detected_at: p.ts,
  last_seen_at: p.ts,
})

const mergeMilestones = (current: number[], next: number | undefined): number[] => {
  if (typeof next !== 'number') return current
  if (current.includes(next)) return current
  return [...current, next].sort((a, b) => a - b)
}

export const useRealtimeTwaps = (options?: UseRealtimeTwapsOptions) => {
  const autoConnect = options?.autoConnect ?? true
  const coinRef = options?.coin
  const scope = options?.subscriptionScope ?? 'twap-panel'
  const channels = options?.channels ?? TWAP_CHANNELS
  const dropClosed = options?.dropClosed ?? false

  const status = ref<WsConnectionStatus>(realtimeWsClient.getStatus())
  const items = shallowRef<Map<number | string, TwapItem>>(new Map())
  const slices = shallowRef<Map<number, TwapSliceItem[]>>(new Map())

  const itemKey = (p: TwapEventPayload): number | string => (p.twap_id !== 0 ? p.twap_id : p.hash ?? `${p.user}:${p.started_at}`)

  const upsertItem = (key: number | string, updater: (existing: TwapItem | undefined) => TwapItem): void => {
    const next = new Map(items.value)
    next.set(key, updater(next.get(key)))
    items.value = next
  }

  const removeItem = (key: number | string): void => {
    if (!items.value.has(key)) return
    const next = new Map(items.value)
    next.delete(key)
    items.value = next
  }

  const sliceKey = (s: TwapSliceItem): string => `${s.time}:${s.px}:${s.sz}`

  const removeSlices = (twapID: number): void => {
    if (!slices.value.has(twapID)) return
    const next = new Map(slices.value)
    next.delete(twapID)
    slices.value = next
  }

  const appendSlice = (twapID: number, slice: TwapSliceItem): void => {
    const next = new Map(slices.value)
    const list = next.get(twapID) ?? []
    const key = sliceKey(slice)
    if (list.some((s) => sliceKey(s) === key)) return
    next.set(twapID, [...list, slice])
    slices.value = next
  }

  const offMessage = realtimeWsClient.onMessage((msg) => {
    if (!isTwapMessage(msg)) return
    const ids = subscriptionIdsOf(msg)
    if (ids.length > 0 && !ids.some((id) => id.startsWith(`${scope}:`))) return
    const p = msg.payload
    const wantedCoin = coinRef?.value
    if (wantedCoin && p.coin && p.coin.toUpperCase() !== wantedCoin.toUpperCase()) return
    const key = itemKey(p)

    if (msg.type === 'twap.detected') {
      upsertItem(key, () => buildItemFromPayload(p, 'activated'))
      return
    }

    if (msg.type === 'twap.started') {
      const fromDetected = items.value.get(p.hash ?? '') ?? items.value.get(p.twap_id)
      if (fromDetected && p.hash && items.value.has(p.hash)) {
        const next = new Map(items.value)
        next.delete(p.hash)
        items.value = next
      }
      upsertItem(p.twap_id, () => ({ ...buildItemFromPayload(p, 'activated') }))
      return
    }

    if (msg.type === 'twap.slice') {
      upsertItem(p.twap_id, (existing) => ({
        ...(existing ?? buildItemFromPayload(p, 'activated')),
        executed_sz: p.executed_sz,
        executed_ntl: p.executed_ntl,
        last_seen_at: p.ts,
      }))
      if (typeof p.slice_px === 'number' && typeof p.slice_sz === 'number' && typeof p.slice_time === 'number') {
        appendSlice(p.twap_id, {
          twap_id: p.twap_id,
          time: p.slice_time,
          px: p.slice_px,
          sz: p.slice_sz,
          side: p.side,
          dir: '',
          oid: 0,
          tid: 0,
        })
      }
      return
    }

    if (msg.type === 'twap.milestone') {
      upsertItem(p.twap_id, (existing) => ({
        ...(existing ?? buildItemFromPayload(p, 'activated')),
        executed_sz: p.executed_sz,
        executed_ntl: p.executed_ntl,
        published_milestones: mergeMilestones(existing?.published_milestones ?? [], p.milestone),
      }))
      return
    }

    if (msg.type === 'twap.finished' || msg.type === 'twap.terminated' || msg.type === 'twap.error') {
      if (dropClosed) {
        removeItem(p.twap_id)
        if (p.hash) removeItem(p.hash)
        removeSlices(p.twap_id)
        return
      }
      const finalStatus: TwapStatus =
        msg.type === 'twap.finished' ? 'finished' : msg.type === 'twap.terminated' ? 'terminated' : 'error'
      upsertItem(p.twap_id, (existing) => ({
        ...(existing ?? buildItemFromPayload(p, finalStatus)),
        executed_sz: p.executed_sz,
        executed_ntl: p.executed_ntl,
        status: finalStatus,
        description: p.description ?? existing?.description,
        finalized_at: p.ts,
      }))
    }
  })

  const offStatus = realtimeWsClient.onStatus((s) => {
    status.value = s
  })

  let subscribed = false
  let lastFilterKey = ''

  const panelSubscriptionId = (coin: string | null): string => `${scope}:${coin ?? '*'}`
  let lastSubscriptionId = ''

  const syncSubscriptions = (): void => {
    if (status.value !== 'open') return

    const coin = coinRef?.value ?? null
    const key = coin ?? '*'
    if (subscribed && key === lastFilterKey) return

    if (subscribed && lastSubscriptionId !== '') {
      for (const channel of channels) {
        realtimeWsClient.send({ type: 'unsubscribe', channel, subscription_id: lastSubscriptionId })
      }
    }

    const subscriptionId = panelSubscriptionId(coin)
    for (const channel of channels) {
      realtimeWsClient.send(
        coin
          ? { type: 'subscribe', channel, subscription_id: subscriptionId, base_asset: coin }
          : { type: 'subscribe', channel, subscription_id: subscriptionId },
      )
    }
    subscribed = true
    lastFilterKey = key
    lastSubscriptionId = subscriptionId
  }

  const unsubscribeAll = (): void => {
    if (!subscribed) return
    for (const channel of channels) {
      realtimeWsClient.send({ type: 'unsubscribe', channel, subscription_id: lastSubscriptionId })
    }
    subscribed = false
    lastFilterKey = ''
    lastSubscriptionId = ''
  }

  const offOpen = realtimeWsClient.onOpen(() => {
    subscribed = false
    lastFilterKey = ''
    syncSubscriptions()
  })

  const stopWatch = coinRef
    ? watch(coinRef, () => {
        unsubscribeAll()
        items.value = new Map()
        slices.value = new Map()
        syncSubscriptions()
      })
    : null

  if (autoConnect) {
    realtimeWsClient.connect()
  }
  syncSubscriptions()

  onBeforeUnmount(() => {
    offStatus()
    offMessage()
    offOpen()
    stopWatch?.()
    unsubscribeAll()
  })

  const activeTwaps = computed<TwapItem[]>(() =>
    Array.from(items.value.values())
      .filter((t) => t.status === 'activated')
      .sort((a, b) => b.total_ntl_at_detect - a.total_ntl_at_detect),
  )

  const recentlyClosed = computed<TwapItem[]>(() =>
    Array.from(items.value.values())
      .filter((t) => t.status !== 'activated')
      .sort((a, b) => (b.finalized_at ?? b.last_seen_at) - (a.finalized_at ?? a.last_seen_at)),
  )

  const seedActiveTwaps = (list: TwapItem[]): void => {
    if (list.length === 0) return
    const next = new Map(items.value)
    for (const t of list) {
      const key = t.twap_id !== 0 ? t.twap_id : t.hash || `${t.user}:${t.started_at}`
      if (next.has(key)) continue
      next.set(key, t)
    }
    items.value = next
  }

  return {
    status,
    activeTwaps,
    recentlyClosed,
    slices,
    seedActiveTwaps,
  }
}
