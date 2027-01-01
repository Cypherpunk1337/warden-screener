import type { BookLevel, OrderBookSnapshot } from './types'

export interface OrderBookRow {
  key: string
  bucketTicks: number
  price: number
  priceText: string
  usd: number
  volumeText: string
  side: 'bid' | 'ask'
  fillPercent: number
  isBest: boolean
  tier: 0 | 1 | 2
  cumulativeText: string
  distanceText: string
}

export interface OrderBookView {
  asks: OrderBookRow[]
  bids: OrderBookRow[]
  bestBid: number | null
  bestAsk: number | null
  bestAskTicks: number | null
  bestBidTicks: number | null
  spread: number | null
  spreadPercent: number | null
  midPrice: number | null
  tick: number | null
  decimals: number
  step: number
  midTicks: number | null
  maxLevelValue: number
}

export interface BuildViewOptions {
  tickSize: string | null
  step: number
  minimizeVolume: boolean
  volumeInUsd: boolean
  fullScaleVolume: number | null
  bigVolume1: number | null
  bigVolume1Mult: number | null
  bigVolume2: number | null
  bigVolume2Mult: number | null
  maxPerSide: number
}

interface Bucket {
  bucketTicks: number
  qty: number
  usd: number
}

const priceDecimalsOf = (tickSize: string | null): number => {
  if (!tickSize) return 2
  const tick = Number(tickSize)
  if (!Number.isFinite(tick) || tick <= 0) return 2
  if (tick >= 1) return 0
  const text = tickSize.includes('.') ? tickSize : tick.toString()
  if (!text.includes('.')) return 2
  const fraction = text.split('.')[1].replace(/0+$/, '')
  return fraction.length || 1
}

export const formatVolume = (value: number, isUsd: boolean, minimize: boolean): string => {
  if (!Number.isFinite(value)) return '—'
  const suffix = isUsd ? '$' : ''
  const decimals = minimize ? 0 : 1
  const fmt = (n: number): string => {
    const s = n.toFixed(decimals)
    return decimals > 0 ? s.replace(/\.0$/, '') : s
  }
  if (value >= 1_000_000_000) return `${fmt(value / 1_000_000_000)}B${suffix}`
  if (value >= 1_000_000) return `${fmt(value / 1_000_000)}M${suffix}`
  if (value >= 1_000) return `${fmt(value / 1_000)}K${suffix}`
  if (isUsd) return `${Math.round(value)}${suffix}`
  if (value >= 1) return `${minimize ? Math.round(value) : Number(value.toFixed(2))}`
  return `${Number(value.toPrecision(3))}`
}

const bucketize = (
  levels: BookLevel[],
  tick: number,
  step: number,
  side: 'bid' | 'ask',
): Bucket[] => {
  const map = new Map<number, Bucket>()
  for (const { price, qty } of levels) {
    if (!Number.isFinite(price) || qty <= 0) continue
    const ticks = Math.round(price / tick)
    const bucketTicks = (side === 'ask' ? Math.ceil(ticks / step) : Math.floor(ticks / step)) * step
    const existing = map.get(bucketTicks)
    if (existing) {
      existing.qty += qty
      existing.usd += qty * price
    } else {
      map.set(bucketTicks, { bucketTicks, qty, usd: qty * price })
    }
  }
  const out = Array.from(map.values())
  out.sort((l, r) => r.bucketTicks - l.bucketTicks)
  return out
}

export const buildOrderBookView = (
  snapshot: OrderBookSnapshot,
  options: BuildViewOptions,
): OrderBookView => {
  const { tickSize, step, minimizeVolume, volumeInUsd, fullScaleVolume, bigVolume1, bigVolume1Mult, bigVolume2, bigVolume2Mult, maxPerSide } = options
  const valueOf = (b: Bucket): number => (volumeInUsd ? b.usd : b.qty)
  const tickNum = tickSize ? Number(tickSize) : Number.NaN
  const tick = Number.isFinite(tickNum) && tickNum > 0 ? tickNum : null
  const decimals = priceDecimalsOf(tickSize)
  const effectiveStep = Math.max(1, Math.floor(step))

  const empty: OrderBookView = {
    asks: [],
    bids: [],
    bestBid: null,
    bestAsk: null,
    bestAskTicks: null,
    bestBidTicks: null,
    spread: null,
    spreadPercent: null,
    midPrice: null,
    tick,
    decimals,
    step: effectiveStep,
    midTicks: null,
    maxLevelValue: 0,
  }

  if (!tick) return empty

  const useTick = tick ?? 1
  const askBuckets = bucketize(snapshot.asks, useTick, effectiveStep, 'ask').slice(-maxPerSide)
  const bidBuckets = bucketize(snapshot.bids, useTick, effectiveStep, 'bid').slice(0, maxPerSide)

  const bestAsk = snapshot.asks.length > 0 ? snapshot.asks[0].price : null
  const bestBid = snapshot.bids.length > 0 ? snapshot.bids[0].price : null
  const midPrice = bestAsk !== null && bestBid !== null ? (bestAsk + bestBid) / 2 : null
  const spread =
    bestAsk !== null && bestBid !== null
      ? Math.max(0, Math.round((bestAsk - bestBid) / useTick) - 1) * useTick
      : null
  const spreadPercent = spread !== null && midPrice ? (spread / midPrice) * 100 : null

  const maxLevelValue = Math.max(
    1,
    ...askBuckets.map(valueOf),
    ...bidBuckets.map(valueOf),
  )

  const scaleBase = fullScaleVolume !== null && fullScaleVolume > 0 ? fullScaleVolume : maxLevelValue
  const threshold1 = bigVolume1Mult !== null ? bigVolume1Mult * scaleBase : bigVolume1
  const threshold2 = bigVolume2Mult !== null ? bigVolume2Mult * scaleBase : bigVolume2

  const bestAskBucketTicks = askBuckets.length > 0 ? askBuckets[askBuckets.length - 1].bucketTicks : null
  const bestBidBucketTicks = bidBuckets.length > 0 ? bidBuckets[0].bucketTicks : null

  const askCumulative = new Array<number>(askBuckets.length)
  let runningAsk = 0
  for (let i = askBuckets.length - 1; i >= 0; i -= 1) {
    runningAsk += valueOf(askBuckets[i])
    askCumulative[i] = runningAsk
  }

  const bidCumulative = new Array<number>(bidBuckets.length)
  let runningBid = 0
  for (let i = 0; i < bidBuckets.length; i += 1) {
    runningBid += valueOf(bidBuckets[i])
    bidCumulative[i] = runningBid
  }

  const toRow = (
    bucket: Bucket,
    side: 'bid' | 'ask',
    cumulative: number,
    isBest: boolean,
  ): OrderBookRow => {
    const price = bucket.bucketTicks * useTick
    const value = valueOf(bucket)
    const reference = side === 'ask' ? bestAsk : bestBid
    const distancePercent =
      reference && reference > 0 ? (Math.abs(price - reference) / reference) * 100 : 0
    const denominator = fullScaleVolume !== null && fullScaleVolume > 0 ? fullScaleVolume : maxLevelValue
    const tier: 0 | 1 | 2 =
      threshold2 !== null && value >= threshold2 ? 2 : threshold1 !== null && value >= threshold1 ? 1 : 0
    return {
      key: `${side}:${bucket.bucketTicks}`,
      bucketTicks: bucket.bucketTicks,
      price,
      get priceText(): string {
        return tick ? price.toFixed(decimals) : String(price)
      },
      usd: bucket.usd,
      get volumeText(): string {
        return formatVolume(value, volumeInUsd, minimizeVolume)
      },
      side,
      fillPercent: Math.max(0, Math.min(100, (value / denominator) * 100)),
      isBest,
      tier,
      get cumulativeText(): string {
        return formatVolume(cumulative, volumeInUsd, minimizeVolume)
      },
      get distanceText(): string {
        return `${distancePercent.toFixed(2)}%`
      },
    }
  }

  const asks = askBuckets.map((bucket, i) =>
    toRow(bucket, 'ask', askCumulative[i], bucket.bucketTicks === bestAskBucketTicks),
  )
  const bids = bidBuckets.map((bucket, i) =>
    toRow(bucket, 'bid', bidCumulative[i], bucket.bucketTicks === bestBidBucketTicks),
  )

  return {
    asks,
    bids,
    bestBid,
    bestAsk,
    bestAskTicks: bestAskBucketTicks,
    bestBidTicks: bestBidBucketTicks,
    spread,
    spreadPercent,
    midPrice,
    tick: useTick,
    decimals,
    step: effectiveStep,
    midTicks: midPrice !== null ? Math.round(midPrice / useTick) : null,
    maxLevelValue,
  }
}
