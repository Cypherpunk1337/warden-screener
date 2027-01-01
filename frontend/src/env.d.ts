/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BINANCE_SPOT_REST_URL: string
  readonly VITE_BINANCE_SPOT_WS_URL: string
  readonly VITE_BYBIT_SPOT_WS_URL: string
  readonly VITE_GATE_REST_URL: string
  readonly VITE_GATE_SPOT_WS_URL: string
  readonly VITE_GATE_FUTURES_WS_URL: string
  readonly VITE_ASTER_FUTURES_REST_URL: string
  readonly VITE_ASTER_SPOT_REST_URL: string
  readonly VITE_ASTER_FUTURES_WS_URL: string
  readonly VITE_ASTER_SPOT_WS_URL: string
  readonly VITE_BITGET_REST_URL: string
  readonly VITE_BITGET_WS_URL: string
  readonly VITE_HYPERLIQUID_REST_URL: string
  readonly VITE_HYPERLIQUID_WS_URL: string
  readonly VITE_KUCOIN_SPOT_WS_URL: string
  readonly VITE_KUCOIN_FUTURES_WS_URL: string

  readonly VITE_API_BASE_URL?: string
  readonly VITE_WS_URL?: string
  readonly VITE_WS_PATH?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
