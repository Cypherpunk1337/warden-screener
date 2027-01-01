import binanceLogo from '@/shared/assets/exchanges/binance-icon.svg'
import bybitLogo from '@/shared/assets/exchanges/bybit-icon.svg'
import okxLogo from '@/shared/assets/exchanges/okx-icon.svg'
import gateLogo from '@/shared/assets/exchanges/gate-icon.svg'
import asterLogo from '@/shared/assets/exchanges/aster-icon.svg'
import bitgetLogo from '@/shared/assets/exchanges/bitget-icon.svg'
import kucoinLogo from '@/shared/assets/exchanges/kucoin-icon.svg'
import hyperliquidLogo from '@/shared/assets/exchanges/hyperliquid-icon.svg'
import type { Exchange } from '@/shared/api'

export interface ExchangeFilter {
  exchange: string
  market_type: string
}

export const EXCHANGE_FILTER_MAP: Record<Exchange, ExchangeFilter> = {
  binance_futures: { exchange: 'binance', market_type: 'futures' },
  bybit_futures: { exchange: 'bybit', market_type: 'linear' },
  okx_swap: { exchange: 'okx', market_type: 'swap' },
  binance_spot: { exchange: 'binance', market_type: 'spot' },
  bybit_spot: { exchange: 'bybit', market_type: 'spot' },
  okx_spot: { exchange: 'okx', market_type: 'spot' },
  gate_futures: { exchange: 'gate', market_type: 'futures' },
  gate_spot: { exchange: 'gate', market_type: 'spot' },
  aster_futures: { exchange: 'aster', market_type: 'futures' },
  aster_spot: { exchange: 'aster', market_type: 'spot' },
  bitget_futures: { exchange: 'bitget', market_type: 'futures' },
  bitget_spot: { exchange: 'bitget', market_type: 'spot' },
  kucoin_futures: { exchange: 'kucoin', market_type: 'futures' },
  kucoin_spot: { exchange: 'kucoin', market_type: 'spot' },
  hyperliquid_futures: { exchange: 'hyperliquid', market_type: 'futures' },
}

export const toExchangeParams = (exchange: Exchange): [string, string] => {
  const filter = EXCHANGE_FILTER_MAP[exchange]
  return [filter.exchange, filter.market_type]
}

export const EXCHANGE_LABELS: Record<Exchange, string> = {
  binance_futures: 'Binance Futures',
  bybit_futures: 'Bybit Futures',
  okx_swap: 'OKX Swap',
  binance_spot: 'Binance Spot',
  bybit_spot: 'Bybit Spot',
  okx_spot: 'OKX Spot',
  gate_futures: 'Gate Futures',
  gate_spot: 'Gate Spot',
  aster_futures: 'Aster Futures',
  aster_spot: 'Aster Spot',
  bitget_futures: 'Bitget Futures',
  bitget_spot: 'Bitget Spot',
  kucoin_futures: 'KuCoin Futures',
  kucoin_spot: 'KuCoin Spot',
  hyperliquid_futures: 'Hyperliquid',
}

export const EXCHANGE_VENUE_LABELS: Record<Exchange, string> = {
  binance_futures: 'Binance',
  bybit_futures: 'Bybit',
  okx_swap: 'OKX',
  binance_spot: 'Binance',
  bybit_spot: 'Bybit',
  okx_spot: 'OKX',
  gate_futures: 'Gate',
  gate_spot: 'Gate',
  aster_futures: 'Aster',
  aster_spot: 'Aster',
  bitget_futures: 'Bitget',
  bitget_spot: 'Bitget',
  kucoin_futures: 'KuCoin',
  kucoin_spot: 'KuCoin',
  hyperliquid_futures: 'Hyperliquid',
}

export const toExchangeKey = (exchange: string, marketType: string): Exchange | null => {
  if (exchange === 'binance' && marketType === 'futures') return 'binance_futures'
  if (exchange === 'bybit' && marketType === 'linear') return 'bybit_futures'
  if (exchange === 'okx' && marketType === 'swap') return 'okx_swap'
  if (exchange === 'binance' && marketType === 'spot') return 'binance_spot'
  if (exchange === 'bybit' && marketType === 'spot') return 'bybit_spot'
  if (exchange === 'okx' && marketType === 'spot') return 'okx_spot'
  if (exchange === 'gate' && marketType === 'futures') return 'gate_futures'
  if (exchange === 'gate' && marketType === 'spot') return 'gate_spot'
  if (exchange === 'aster' && marketType === 'futures') return 'aster_futures'
  if (exchange === 'aster' && marketType === 'spot') return 'aster_spot'
  if (exchange === 'bitget' && marketType === 'futures') return 'bitget_futures'
  if (exchange === 'bitget' && marketType === 'spot') return 'bitget_spot'
  if (exchange === 'kucoin' && marketType === 'futures') return 'kucoin_futures'
  if (exchange === 'kucoin' && marketType === 'spot') return 'kucoin_spot'
  if (exchange === 'hyperliquid' && marketType === 'futures') return 'hyperliquid_futures'
  return null
}

export const toMarketKey = (exchangeKey: Exchange | string, symbol: string): string =>
  `${exchangeKey}:${symbol.toUpperCase()}`

const isExchangeKey = (value: string): value is Exchange => Object.prototype.hasOwnProperty.call(EXCHANGE_FILTER_MAP, value)

export const fromMarketKey = (key: string): { exchange: Exchange; symbol: string } | null => {
  const idx = key.indexOf(':')
  if (idx <= 0) return null
  const exchange = key.slice(0, idx)
  const symbol = key.slice(idx + 1)
  if (!symbol || !isExchangeKey(exchange)) return null
  return { exchange, symbol }
}

export const EXCHANGE_LOGOS: Record<Exchange, string> = {
  binance_futures: binanceLogo,
  bybit_futures: bybitLogo,
  okx_swap: okxLogo,
  binance_spot: binanceLogo,
  bybit_spot: bybitLogo,
  okx_spot: okxLogo,
  gate_futures: gateLogo,
  gate_spot: gateLogo,
  aster_futures: asterLogo,
  aster_spot: asterLogo,
  bitget_futures: bitgetLogo,
  bitget_spot: bitgetLogo,
  kucoin_futures: kucoinLogo,
  kucoin_spot: kucoinLogo,
  hyperliquid_futures: hyperliquidLogo,
}

export const isSpotExchange = (exchange: Exchange): boolean => exchange.endsWith('_spot')

export const supportsSeconds = (exchange: Exchange): boolean =>
  exchange === 'binance_futures' || exchange === 'binance_spot' || exchange === 'bybit_futures' || exchange === 'okx_swap' || exchange === 'okx_spot' || exchange === 'gate_futures'

export const supportsTwoHours = (exchange: Exchange): boolean =>
  exchange !== 'gate_futures' && exchange !== 'gate_spot' && exchange !== 'bitget_futures' && exchange !== 'bitget_spot'
