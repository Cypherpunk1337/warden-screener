import asterExchangeLogo from '@/shared/assets/exchanges/aster-icon.svg'
import binanceExchangeLogo from '@/shared/assets/exchanges/binance-icon.svg'
import bitgetExchangeLogo from '@/shared/assets/exchanges/bitget-icon.svg'
import bybitExchangeLogo from '@/shared/assets/exchanges/bybit-icon.svg'
import gateExchangeLogo from '@/shared/assets/exchanges/gate-icon.svg'
import kucoinExchangeLogo from '@/shared/assets/exchanges/kucoin-icon.svg'
import okxExchangeLogo from '@/shared/assets/exchanges/okx-icon.svg'

const exchangeLogoMap: Record<string, string> = {
  aster: asterExchangeLogo,
  binance: binanceExchangeLogo,
  bitget: bitgetExchangeLogo,
  bybit: bybitExchangeLogo,
  gate: gateExchangeLogo,
  kucoin: kucoinExchangeLogo,
  okx: okxExchangeLogo,
}

export const getDensityExchangeLogo = (exchange: string): string => exchangeLogoMap[exchange] ?? ''

export const getDensityMarketTypeLabel = (marketType: string): string =>
  marketType === 'spot' ? 'S' : 'F'

export const formatDensityNotional = (value: number | null): string => {
  if (value === null || !Number.isFinite(value)) {
    return '-'
  }
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(1).replace(/\.0$/, '')}B$`
  }
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, '')}M$`
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(0)}K$`
  }
  return `${Math.round(value)}$`
}
