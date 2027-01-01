import type { Exchange } from './types'

export const ASTER_FUTURES_REST_URL: string = import.meta.env.VITE_ASTER_FUTURES_REST_URL
export const ASTER_SPOT_REST_URL: string = import.meta.env.VITE_ASTER_SPOT_REST_URL
export const ASTER_FUTURES_WS_URL: string = import.meta.env.VITE_ASTER_FUTURES_WS_URL
export const ASTER_SPOT_WS_URL: string = import.meta.env.VITE_ASTER_SPOT_WS_URL

export const ASTER_MAX_KLINES_LIMIT = 1500

export const isAsterExchange = (exchange: Exchange): boolean =>
  exchange === 'aster_futures' || exchange === 'aster_spot'

export const asterKlinesUrl = (exchange: Exchange): string =>
  exchange === 'aster_spot' ? `${ASTER_SPOT_REST_URL}/api/v1/klines` : `${ASTER_FUTURES_REST_URL}/fapi/v1/klines`

export const asterTimeUrl = (exchange: Exchange): string =>
  exchange === 'aster_spot' ? `${ASTER_SPOT_REST_URL}/api/v1/time` : `${ASTER_FUTURES_REST_URL}/fapi/v1/time`

export const asterWsUrl = (exchange: Exchange): string =>
  exchange === 'aster_spot' ? ASTER_SPOT_WS_URL : ASTER_FUTURES_WS_URL
