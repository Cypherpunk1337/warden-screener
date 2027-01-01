import { useInfoModal } from '@/shared/composables/useInfoModal'

export const TIGERTRADE_UNAVAILABLE_TITLE = 'TigerTrade недоступен'
export const TIGERTRADE_UNAVAILABLE_MESSAGE = 'В терминале TigerTrade откройте меню: Настройки → Локальный сервер сигналов → Включить сервер сигналов → Сохранить. Порт должен быть 7819 (по умолчанию).\n\nЕсли браузер спросит разрешение на доступ к устройству — нажмите «Разрешить».\n\nВ окне графика/стакана TigerTrade посмотрите группу линковки и выберите такую же в настройках Warden → График → TigerTrade группа линковки.'
export const TIGERTRADE_UNSUPPORTED_TITLE = 'Биржа не поддерживается'
export const TIGERTRADE_UNSUPPORTED_MESSAGE = 'TigerTrade не поддерживает выбранную биржу.'

export const openInTigerTradeOrNotify = async (exchangeId: string, marketType: string, symbol: string, linkGroup: string): Promise<void> => {
  if (!isTigerTradeSupported(exchangeId, marketType)) {
    const { showInfoModal } = useInfoModal()
    showInfoModal({
      title: TIGERTRADE_UNSUPPORTED_TITLE,
      message: TIGERTRADE_UNSUPPORTED_MESSAGE,
    })
    return
  }
  try {
    await openInTigerTrade(exchangeId, marketType, symbol, linkGroup)
  } catch {
    const { showInfoModal } = useInfoModal()
    showInfoModal({
      title: TIGERTRADE_UNAVAILABLE_TITLE,
      message: TIGERTRADE_UNAVAILABLE_MESSAGE,
    })
  }
}

const WS_URL = 'ws://127.0.0.1:7819'
const CONNECT_TIMEOUT_MS = 1500
const PING_INTERVAL_MS = 25_000

const EXCHANGE_MAP: Record<string, { e: string; m: string }> = {
  'binance:spot': { e: 'BINANCE', m: 'SPOT' },
  'binance:futures': { e: 'BINANCE-FUT', m: 'FUTURES' },
  'bybit:spot': { e: 'BYBIT', m: 'SPOT' },
  'bybit:linear': { e: 'BYBIT', m: 'FUTURES' },
  'bybit:futures': { e: 'BYBIT', m: 'FUTURES' },
  'bitget:spot': { e: 'Bitget', m: 'SPOT' },
  'bitget:futures': { e: 'Bitget', m: 'FUTURES' },
  'gate:spot': { e: 'Gate.io', m: 'SPOT' },
  'gate:futures': { e: 'Gate.io', m: 'FUTURES' },
  'okx:spot': { e: 'OKX', m: 'SPOT' },
  'okx:swap': { e: 'OKX', m: 'FUTURES' },
  'mexc:spot': { e: 'MEXC', m: 'SPOT' },
  'mexc:futures': { e: 'MEXC', m: 'FUTURES' },
}

const buildKey = (exchangeId: string, marketType: string): string =>
  `${exchangeId.toLowerCase()}:${marketType.toLowerCase()}`

export const isTigerTradeSupported = (exchangeId: string, marketType: string): boolean =>
  buildKey(exchangeId, marketType) in EXCHANGE_MAP

let activeSocket: WebSocket | null = null
let connectingPromise: Promise<WebSocket> | null = null
let pingTimer: ReturnType<typeof setInterval> | null = null

const stopPing = (): void => {
  if (pingTimer !== null) {
    clearInterval(pingTimer)
    pingTimer = null
  }
}

const startPing = (socket: WebSocket): void => {
  stopPing()
  pingTimer = setInterval(() => {
    if (socket.readyState !== WebSocket.OPEN) {
      stopPing()
      return
    }
    try { socket.send('ping') } catch { /* ignore */ }
  }, PING_INTERVAL_MS)
}

const clearActiveSocket = (socket: WebSocket): void => {
  if (activeSocket === socket) {
    activeSocket = null
    stopPing()
  }
}

const ensureSocket = (): Promise<WebSocket> => {
  if (activeSocket && activeSocket.readyState === WebSocket.OPEN) {
    return Promise.resolve(activeSocket)
  }
  if (connectingPromise) {
    return connectingPromise
  }

  connectingPromise = new Promise<WebSocket>((resolve, reject) => {
    let ws: WebSocket
    try {
      ws = new WebSocket(WS_URL)
    } catch (err) {
      connectingPromise = null
      reject(err instanceof Error ? err : new Error('TigerTrade unavailable'))
      return
    }

    let settled = false
    const timer = setTimeout(() => {
      if (settled) return
      settled = true
      connectingPromise = null
      try { ws.close() } catch { /* ignore */ }
      reject(new Error('TigerTrade timeout'))
    }, CONNECT_TIMEOUT_MS)

    ws.onopen = () => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      connectingPromise = null
      activeSocket = ws
      startPing(ws)
      resolve(ws)
    }

    ws.onerror = () => {
      if (settled) {
        clearActiveSocket(ws)
        return
      }
      settled = true
      clearTimeout(timer)
      connectingPromise = null
      try { ws.close() } catch { /* ignore */ }
      reject(new Error('TigerTrade unavailable'))
    }

    ws.onclose = () => {
      clearActiveSocket(ws)
    }
  })

  return connectingPromise
}

export async function openInTigerTrade(exchangeId: string, marketType: string, symbol: string, linkGroup: string): Promise<void> {
  const mapped = EXCHANGE_MAP[buildKey(exchangeId, marketType)]
  if (!mapped) throw new Error('Unsupported exchange')

  const ws = await ensureSocket()
  try {
    ws.send(JSON.stringify({
      type: 'setLinkSymbol',
      e: mapped.e,
      m: mapped.m,
      symbol,
      linkGroup,
    }))
  } catch (err) {
    clearActiveSocket(ws)
    try { ws.close() } catch { /* ignore */ }
    throw err instanceof Error ? err : new Error('TigerTrade send failed')
  }
}
