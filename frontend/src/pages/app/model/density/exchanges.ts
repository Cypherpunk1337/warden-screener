import asterLogo from '@/shared/assets/exchanges/aster-icon.svg'
import binanceLogo from '@/shared/assets/exchanges/binance-icon.svg'
import bitgetLogo from '@/shared/assets/exchanges/bitget-icon.svg'
import bybitLogo from '@/shared/assets/exchanges/bybit-icon.svg'
import gateLogo from '@/shared/assets/exchanges/gate-icon.svg'
import kucoinLogo from '@/shared/assets/exchanges/kucoin-icon.svg'
import okxLogo from '@/shared/assets/exchanges/okx-icon.svg'

export interface ExchangeMarketConfig {
  type: string
  label: string
}

export interface ExchangeConfig {
  id: string
  label: string
  logo: string
  markets: ExchangeMarketConfig[]
}

export const DENSITY_EXCHANGES: ExchangeConfig[] = [
  {
    id: 'binance',
    label: 'Binance',
    logo: binanceLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'futures', label: 'F' },
    ],
  },
  {
    id: 'bybit',
    label: 'Bybit',
    logo: bybitLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'linear', label: 'F' },
    ],
  },
  {
    id: 'bitget',
    label: 'Bitget',
    logo: bitgetLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'futures', label: 'F' },
    ],
  },
  {
    id: 'gate',
    label: 'Gate',
    logo: gateLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'futures', label: 'F' },
    ],
  },
  {
    id: 'kucoin',
    label: 'KuCoin',
    logo: kucoinLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'futures', label: 'F' },
    ],
  },
  {
    id: 'aster',
    label: 'Aster',
    logo: asterLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'futures', label: 'F' },
    ],
  },
  {
    id: 'okx',
    label: 'OKX',
    logo: okxLogo,
    markets: [
      { type: 'spot', label: 'S' },
      { type: 'swap', label: 'F' },
    ],
  },
]

export const DENSITY_EXCHANGE_OPTIONS: { value: string; label: string; icon: string }[] = DENSITY_EXCHANGES.flatMap(
  (exchange) => exchange.markets.map((market) => ({
    value: `${exchange.id}:${market.type}`,
    label: `${exchange.label} ${market.type === 'spot' ? 'Spot' : 'Futures'}`,
    icon: exchange.logo,
  })),
)

export const ALL_DENSITY_EXCHANGE_KEYS: string[] = DENSITY_EXCHANGES.flatMap(
  (exchange) => exchange.markets.map((market) => `${exchange.id}:${market.type}`),
)
