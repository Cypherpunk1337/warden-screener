export interface BookLevel {
  price: number
  qty: number
}

export interface OrderBookSnapshot {
  bids: BookLevel[]
  asks: BookLevel[]
  synced: boolean
}

export type OrderBookEmit = (snapshot: OrderBookSnapshot) => void

export interface OrderBookSource {
  start: (symbol: string) => void
  stop: () => void
}

export const EMPTY_SNAPSHOT: OrderBookSnapshot = { bids: [], asks: [], synced: false }
