const DEFAULT_API_BASE_URL = '/api'
const DEFAULT_WS_PATH = '/ws'

const trimTrailingSlashes = (value: string): string => value.replace(/\/+$/, '')

const ensureLeadingSlash = (value: string): string => {
  if (!value) {
    return '/'
  }
  return value.startsWith('/') ? value : `/${value}`
}

const resolveApiBaseUrl = (): string => {
  const raw = import.meta.env.VITE_API_BASE_URL?.trim()
  if (!raw) {
    return DEFAULT_API_BASE_URL
  }
  if (/^https?:\/\//i.test(raw)) {
    return trimTrailingSlashes(raw)
  }
  return ensureLeadingSlash(trimTrailingSlashes(raw))
}

const toWebSocketUrl = (raw: string): string => {
  if (/^wss?:\/\//i.test(raw)) {
    return raw
  }

  if (/^https?:\/\//i.test(raw)) {
    return raw.replace(/^http/i, 'ws')
  }

  if (typeof window === 'undefined') {
    return ensureLeadingSlash(raw || DEFAULT_WS_PATH)
  }

  const path = ensureLeadingSlash(raw || DEFAULT_WS_PATH)
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}${path}`
}

const resolveWsUrl = (): string => {
  const raw = import.meta.env.VITE_WS_URL?.trim()
  if (raw) {
    return toWebSocketUrl(raw)
  }
  const path = import.meta.env.VITE_WS_PATH?.trim() || DEFAULT_WS_PATH
  return toWebSocketUrl(path)
}

export const runtimeConfig = {
  apiBaseUrl: resolveApiBaseUrl(),
  wsUrl: resolveWsUrl(),
}
