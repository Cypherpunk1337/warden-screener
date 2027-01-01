export type QueryPrimitive = string | number | boolean

export type QueryValue = QueryPrimitive | null | undefined | QueryPrimitive[]

export type QueryParams = Record<string, QueryValue>

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  query?: QueryParams
  body?: unknown
  signal?: AbortSignal
  headers?: HeadersInit
  dedupe?: boolean
  keepalive?: boolean
}

export class ApiClientError extends Error {
  status: number
  payload: unknown
  url: string

  constructor(message: string, options: { status: number; payload: unknown; url: string }) {
    super(message)
    this.name = 'ApiClientError'
    this.status = options.status
    this.payload = options.payload
    this.url = options.url
  }
}

const normalizePath = (path: string): string => (path.startsWith('/') ? path : `/${path}`)

const encodeQuery = (params: QueryParams): string => {
  const searchParams = new URLSearchParams()

  Object.entries(params).forEach(([key, rawValue]) => {
    if (rawValue === undefined || rawValue === null) {
      return
    }
    if (Array.isArray(rawValue)) {
      rawValue.forEach((item) => searchParams.append(key, String(item)))
      return
    }
    searchParams.set(key, String(rawValue))
  })

  const encoded = searchParams.toString()
  return encoded ? `?${encoded}` : ''
}

const parseResponsePayload = async (response: Response): Promise<unknown> => {
  if (response.status === 204) {
    return null
  }

  const contentType = response.headers.get('content-type')?.toLowerCase() ?? ''

  if (contentType.includes('application/json')) {
    return response.json()
  }

  const text = await response.text()
  if (!text) {
    return null
  }

  try {
    return JSON.parse(text)
  } catch {
    return text
  }
}

interface ApiHttpClientOptions {
  baseUrl: string
  fetchImpl?: typeof fetch
}

interface InFlightEntry {
  promise: Promise<unknown>
  controller: AbortController
  refCount: number
}

const resolveFetchImpl = (fetchImpl?: typeof fetch): typeof fetch => {
  if (fetchImpl) {
    return ((input: RequestInfo | URL, init?: RequestInit) => fetchImpl.call(globalThis, input, init)) as typeof fetch
  }
  return ((input: RequestInfo | URL, init?: RequestInit) => globalThis.fetch(input, init)) as typeof fetch
}

export class ApiHttpClient {
  private baseUrl: string
  private fetchImpl: typeof fetch
  private inFlight = new Map<string, InFlightEntry>()

  constructor(options: ApiHttpClientOptions) {
    this.baseUrl = options.baseUrl
    this.fetchImpl = resolveFetchImpl(options.fetchImpl)
  }

  async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const method = options.method ?? 'GET'
    const coalescable =
      options.headers === undefined &&
      (options.dedupe === true || (method === 'GET' && options.body === undefined))
    if (!coalescable) {
      return this.execute<T>(path, options)
    }

    const key = this.coalesceKey(method, path, options)
    let entry = this.inFlight.get(key)
    if (!entry) {
      const controller = new AbortController()
      const promise = this.execute<T>(path, { ...options, signal: controller.signal }).finally(() => {
        this.inFlight.delete(key)
      })
      void promise.catch(() => {})
      entry = { promise, controller, refCount: 0 }
      this.inFlight.set(key, entry)
    }

    return this.subscribe<T>(entry, options.signal)
  }

  private coalesceKey(method: string, path: string, options: RequestOptions): string {
    const normalizedPath = normalizePath(path)
    const query = options.query ? encodeQuery(options.query) : ''
    const body = options.body !== undefined ? ` ${JSON.stringify(options.body)}` : ''
    return `${method} ${this.baseUrl}${normalizedPath}${query}${body}`
  }

  private subscribe<T>(entry: InFlightEntry, signal?: AbortSignal): Promise<T> {
    const shared = entry.promise as Promise<T>
    if (!signal) {
      entry.refCount += 1
      return shared
    }
    if (signal.aborted) {
      return Promise.reject(new DOMException('Aborted', 'AbortError'))
    }
    entry.refCount += 1
    return new Promise<T>((resolve, reject) => {
      const cleanup = (): void => signal.removeEventListener('abort', onAbort)
      const onAbort = (): void => {
        cleanup()
        entry.refCount -= 1
        if (entry.refCount <= 0) entry.controller.abort()
        reject(new DOMException('Aborted', 'AbortError'))
      }
      signal.addEventListener('abort', onAbort)
      void shared.then(
        (value) => {
          cleanup()
          resolve(value)
        },
        (error) => {
          cleanup()
          reject(error)
        },
      )
    })
  }

  private async execute<T>(path: string, options: RequestOptions): Promise<T> {
    const result = await this.doRequest(path, options)

    if (!result.ok) {
      throw result.error!
    }
    return result.payload as T
  }

  private async doRequest(
    path: string,
    options: RequestOptions,
  ): Promise<{ ok: boolean; status: number; payload: unknown; error?: ApiClientError }> {
    const method = options.method ?? 'GET'
    const normalizedPath = normalizePath(path)
    const query = options.query ? encodeQuery(options.query) : ''
    const url = `${this.baseUrl}${normalizedPath}${query}`

    const response = await this.fetchImpl(url, {
      method,
      headers: {
        Accept: 'application/json',
        ...(options.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...options.headers,
      },
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
      keepalive: options.keepalive,
    })

    const payload = await parseResponsePayload(response)

    if (!response.ok) {
      const message =
        typeof payload === 'object' && payload !== null && 'message' in payload
          ? String((payload as { message: unknown }).message)
          : `Request failed with status ${response.status}`
      return {
        ok: false,
        status: response.status,
        payload,
        error: new ApiClientError(message, { status: response.status, payload, url }),
      }
    }

    return { ok: true, status: response.status, payload }
  }
}
