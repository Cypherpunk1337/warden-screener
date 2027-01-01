import { useInfoModal } from '@/shared/composables/useInfoModal'

const PARTNER_ID = 'Warden'
const BASE_URL = 'http://localhost:5005'
const REQUEST_TIMEOUT_MS = 1500

export const VATAGA_UNAVAILABLE_TITLE = 'Vataga Terminal недоступен'
export const VATAGA_UNAVAILABLE_MESSAGE = 'Убедитесь, что приложение Vataga.Terminal запущено.\n\nЕсли браузер спросит разрешение на доступ к устройству — нажмите «Разрешить».'
export const VATAGA_UNSUPPORTED_TITLE = 'Биржа не поддерживается'
export const VATAGA_UNSUPPORTED_MESSAGE = 'Vataga не поддерживает выбранную биржу.'

const EXCHANGE_MAP: Record<string, { exchange: string; type: string }> = {
  'binance:spot': { exchange: 'Binance', type: 'S' },
  'binance:futures': { exchange: 'Binance', type: 'F' },
  'bybit:spot': { exchange: 'Bybit', type: 'S' },
  'bybit:linear': { exchange: 'Bybit', type: 'F' },
  'bybit:futures': { exchange: 'Bybit', type: 'F' },
  'bitget:spot': { exchange: 'Bitget', type: 'S' },
  'bitget:futures': { exchange: 'Bitget', type: 'F' },
  'gate:spot': { exchange: 'Gate', type: 'S' },
  'gate:futures': { exchange: 'Gate', type: 'F' },
  'kucoin:spot': { exchange: 'KuCoin', type: 'S' },
  'kucoin:futures': { exchange: 'KuCoin', type: 'F' },
  'aster:spot': { exchange: 'Aster', type: 'S' },
  'aster:futures': { exchange: 'Aster', type: 'F' },
  'okx:spot': { exchange: 'OKX', type: 'S' },
  'okx:swap': { exchange: 'OKX', type: 'F' },
  'hyperliquid:futures': { exchange: 'Hyperliquid', type: 'F' },
}

const buildKey = (exchangeId: string, marketType: string): string =>
  `${exchangeId.toLowerCase()}:${marketType.toLowerCase()}`

export const isVatagaSupported = (exchangeId: string, marketType: string): boolean =>
  buildKey(exchangeId, marketType) in EXCHANGE_MAP

export async function openInVataga(exchangeId: string, marketType: string, symbol: string): Promise<void> {
  const mapped = EXCHANGE_MAP[buildKey(exchangeId, marketType)]
  if (!mapped) throw new Error('Unsupported exchange')
  const url = `${BASE_URL}/api/open/${PARTNER_ID}/${mapped.exchange}/${mapped.type}/${symbol}`
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS)
  try {
    await fetch(url, { method: 'POST', signal: controller.signal })
  } finally {
    clearTimeout(timer)
  }
}

export const openInVatagaOrNotify = async (exchangeId: string, marketType: string, symbol: string): Promise<void> => {
  if (!isVatagaSupported(exchangeId, marketType)) {
    const { showInfoModal } = useInfoModal()
    showInfoModal({
      title: VATAGA_UNSUPPORTED_TITLE,
      message: VATAGA_UNSUPPORTED_MESSAGE,
    })
    return
  }
  try {
    await openInVataga(exchangeId, marketType, symbol)
  } catch {
    const { showInfoModal } = useInfoModal()
    showInfoModal({
      title: VATAGA_UNAVAILABLE_TITLE,
      message: VATAGA_UNAVAILABLE_MESSAGE,
    })
  }
}
