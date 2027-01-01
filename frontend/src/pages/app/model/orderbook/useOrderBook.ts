import { createGateBook } from './gateBook'
import { createAsterBook } from './asterBook'
import { createBitgetBook } from './bitgetBook'
import { createHyperliquidBook } from './hyperliquidBook'
import { createKucoinBook } from './kucoinBook'
import { computed, onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { createBinanceBook } from './binanceBook'
import { createBinanceSpotBook } from './binanceSpotBook'
import { createBybitBook, BYBIT_LINEAR_WS, BYBIT_SPOT_WS, BYBIT_LINEAR_DEPTH, BYBIT_SPOT_DEPTH } from './bybitBook'
import { createOkxBook } from './okxBook'
import type { ObMarketKey } from './markets'
import { EMPTY_SNAPSHOT, type OrderBookEmit, type OrderBookSnapshot, type OrderBookSource } from './types'

interface Options {
  exchange: Ref<ObMarketKey | ''>
  symbol: Ref<string>
}

const createSource = (key: ObMarketKey, emit: OrderBookEmit): OrderBookSource | null => {
  switch (key) {
    case 'binance_futures': return createBinanceBook(emit)
    case 'binance_spot': return createBinanceSpotBook(emit)
    case 'bybit_futures': return createBybitBook(emit, { wsUrl: BYBIT_LINEAR_WS, depth: BYBIT_LINEAR_DEPTH })
    case 'bybit_spot': return createBybitBook(emit, { wsUrl: BYBIT_SPOT_WS, depth: BYBIT_SPOT_DEPTH })
    case 'okx_swap': return createOkxBook(emit, { convertContracts: true })
    case 'gate_futures': return createGateBook(emit, 'futures')
    case 'gate_spot': return createGateBook(emit, 'spot')
    case 'aster_futures': return createAsterBook(emit, 'futures')
    case 'aster_spot': return createAsterBook(emit, 'spot')
    case 'bitget_futures': return createBitgetBook(emit, 'futures')
    case 'bitget_spot': return createBitgetBook(emit, 'spot')
    case 'kucoin_futures': return createKucoinBook(emit, 'futures')
    case 'kucoin_spot': return createKucoinBook(emit, 'spot')
    case 'hyperliquid_futures': return createHyperliquidBook(emit)
    case 'okx_spot': return createOkxBook(emit, { convertContracts: false })
    default: return null
  }
}

export const useOrderBook = ({ exchange, symbol }: Options) => {
  const book = shallowRef<OrderBookSnapshot>(EMPTY_SNAPSHOT)

  let source: OrderBookSource | null = null
  let pending: OrderBookSnapshot | null = null
  let frame: number | null = null

  const flush = (): void => {
    frame = null
    if (pending) {
      book.value = pending
      pending = null
    }
  }

  const onEmit: OrderBookEmit = (snapshot) => {
    pending = snapshot
    if (frame === null) frame = requestAnimationFrame(flush)
  }

  const teardown = (): void => {
    if (source) {
      source.stop()
      source = null
    }
    if (frame !== null) {
      cancelAnimationFrame(frame)
      frame = null
    }
    pending = null
  }

  watch(
    [() => exchange.value, () => symbol.value],
    ([ex, sym]) => {
      teardown()
      book.value = EMPTY_SNAPSHOT
      if (!ex || !sym) return
      source = createSource(ex, onEmit)
      source?.start(sym)
    },
    { immediate: true },
  )

  onBeforeUnmount(teardown)

  const synced = computed<boolean>(() => book.value.synced)

  return { book, synced }
}
