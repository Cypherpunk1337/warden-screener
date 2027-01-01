import { supportsSeconds, supportsTwoHours } from '@/shared/lib/exchange'
import { computed, type Ref } from 'vue'
import type { Exchange } from '@/shared/api'
import { useSymbolsData } from '@/shared/composables/useSymbolsData'
import type { WidgetInstance } from '../useWorkspaces'

type Timeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'

const TIMEFRAMES: Timeframe[] = ['1s', '5s', '15s', '1m', '5m', '15m', '1h', '2h', '4h', '1d']

const stripQuoteSuffix = (sym: string): string =>
  sym.replace(/[-_]?USDT-?SWAP$/i, '').replace(/[-_]?USDT$/i, '').replace(/[-_]?USDC$/i, '')

const heuristicSymbol = (ex: Exchange, ba: string): string => {
  if (ex === 'okx_swap') return `${ba}-USDT-SWAP`
  if (ex === 'okx_spot') return `${ba}-USDT`
  if (ex === 'gate_futures' || ex === 'gate_spot') return `${ba}_USDT`
  if (ex === 'kucoin_spot') return `${ba}-USDT`
  if (ex === 'kucoin_futures') return `${ba === 'BTC' ? 'XBT' : ba}USDTM`
  if (ex === 'hyperliquid_futures') return ba
  return `${ba}USDT`
}

export const useWorkspaceChartIdentity = (widget: Ref<WidgetInstance>) => {
  const { findSymbolByBaseAsset, getTickSize } = useSymbolsData()

  const exchange = computed<Exchange>(() => {
    const e = widget.value.config?.exchange
    return (typeof e === 'string' && e.length > 0 ? e : 'binance_futures') as Exchange
  })

  const timeframe = computed<Timeframe>(() => {
    const t = widget.value.config?.timeframe
    if (!supportsSeconds(exchange.value) && (t === '1s' || t === '5s' || t === '15s')) return '1m'
    if (!supportsTwoHours(exchange.value) && t === '2h') return '1h'
    return (typeof t === 'string' && (TIMEFRAMES as string[]).includes(t) ? t : '1m') as Timeframe
  })

  const baseAsset = computed<string>(() => {
    const ba = widget.value.config?.baseAsset
    if (typeof ba === 'string' && ba.length > 0) return ba
    const legacy = widget.value.config?.symbol
    if (typeof legacy === 'string' && legacy.length > 0) {
      const stripped = stripQuoteSuffix(legacy)
      return stripped || legacy
    }
    return 'BTC'
  })

  const symbol = computed<string>(() => {
    const resolved = findSymbolByBaseAsset(exchange.value, baseAsset.value)
    if (resolved) return resolved
    const hasBaseAsset = typeof widget.value.config?.baseAsset === 'string' && widget.value.config.baseAsset.length > 0
    if (!hasBaseAsset) {
      const legacy = widget.value.config?.symbol
      if (typeof legacy === 'string' && legacy.length > 0) return legacy
    }
    return heuristicSymbol(exchange.value, baseAsset.value)
  })

  const tickSize = computed<string | null>(() => getTickSize(exchange.value, symbol.value))

  return {
    exchange,
    symbol,
    baseAsset,
    timeframe,
    tickSize,
  }
}
