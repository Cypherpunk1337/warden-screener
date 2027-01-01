import type {
  RealtimeIncomingMessage,
  RealtimeOutgoingMessage,
  WsConnectionStatus,
} from './types'

type MessageHandler = (message: RealtimeIncomingMessage) => void
type StatusHandler = (status: WsConnectionStatus) => void
type OpenHandler = () => void

interface RealtimeWsClientOptions {
  url: string
  reconnectBaseMs?: number
  reconnectMaxMs?: number
  reconnectMultiplier?: number
  maxReconnectAttempts?: number
}

const toObjectMessage = (payload: unknown): RealtimeIncomingMessage | null => {
  if (typeof payload !== 'object' || payload === null) {
    return null
  }
  return payload as RealtimeIncomingMessage
}

export class RealtimeWsClient {
  private readonly url: string
  private readonly reconnectBaseMs: number
  private readonly reconnectMaxMs: number
  private readonly reconnectMultiplier: number
  private readonly maxReconnectAttempts: number

  private socket: WebSocket | null = null
  private connectPromise: Promise<void> | null = null
  private reconnectAttempts = 0
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private outboundQueue: string[] = []
  private shouldReconnect = true
  private wasConnectedAtLeastOnce = false

  private readonly messageHandlers = new Set<MessageHandler>()
  private readonly messageHandlersByType = new Map<string, Set<MessageHandler>>()
  private readonly statusHandlers = new Set<StatusHandler>()
  private readonly openHandlers = new Set<OpenHandler>()

  private status: WsConnectionStatus = 'idle'

  constructor(options: RealtimeWsClientOptions) {
    this.url = options.url
    this.reconnectBaseMs = Math.max(100, options.reconnectBaseMs ?? 500)
    this.reconnectMaxMs = Math.max(this.reconnectBaseMs, options.reconnectMaxMs ?? 10000)
    this.reconnectMultiplier = Math.max(1.2, options.reconnectMultiplier ?? 2)
    this.maxReconnectAttempts = Math.max(1, options.maxReconnectAttempts ?? 1000)
  }

  getStatus(): WsConnectionStatus {
    return this.status
  }

  connect(): void {
    if (typeof window === 'undefined' || typeof WebSocket === 'undefined') {
      this.updateStatus('closed')
      return
    }
    this.shouldReconnect = true
    if (this.socket && (this.socket.readyState === WebSocket.CONNECTING || this.socket.readyState === WebSocket.OPEN)) {
      return
    }
    if (this.connectPromise) {
      return
    }
    this.clearReconnectTimer()
    this.connectPromise = this.openSocket().finally(() => {
      this.connectPromise = null
    })
  }

  disconnect(): void {
    this.shouldReconnect = false
    this.clearReconnectTimer()

    if (this.socket && (this.socket.readyState === WebSocket.CONNECTING || this.socket.readyState === WebSocket.OPEN)) {
      this.socket.close(1000, 'manual_disconnect')
    }

    this.socket = null
    this.updateStatus('closed')
  }

  send(payload: RealtimeOutgoingMessage): void {
    const serialized = JSON.stringify(payload)

    if (this.socket?.readyState === WebSocket.OPEN) {
      this.socket.send(serialized)
      return
    }

    this.outboundQueue.push(serialized)
    if (this.shouldReconnect) {
      this.connect()
    }
  }

  onMessage(handler: MessageHandler, types?: readonly string[]): () => void {
    if (!types) {
      this.messageHandlers.add(handler)
      return () => {
        this.messageHandlers.delete(handler)
      }
    }

    for (const type of types) {
      const handlers = this.messageHandlersByType.get(type)
      if (handlers) {
        handlers.add(handler)
      } else {
        this.messageHandlersByType.set(type, new Set([handler]))
      }
    }
    return () => {
      for (const type of types) {
        const handlers = this.messageHandlersByType.get(type)
        if (!handlers) continue
        handlers.delete(handler)
        if (handlers.size === 0) this.messageHandlersByType.delete(type)
      }
    }
  }

  onStatus(handler: StatusHandler): () => void {
    this.statusHandlers.add(handler)
    handler(this.status)
    return () => {
      this.statusHandlers.delete(handler)
    }
  }

  onOpen(handler: OpenHandler): () => void {
    this.openHandlers.add(handler)
    return () => {
      this.openHandlers.delete(handler)
    }
  }

  private async openSocket(): Promise<void> {
    this.updateStatus(this.wasConnectedAtLeastOnce ? 'reconnecting' : 'connecting')

    try {
      if (!this.shouldReconnect) {
        this.updateStatus('closed')
        return
      }
      if (this.socket && (this.socket.readyState === WebSocket.CONNECTING || this.socket.readyState === WebSocket.OPEN)) {
        return
      }
      const socket = new WebSocket(this.url)
      this.socket = socket

      socket.addEventListener('open', () => {
        this.wasConnectedAtLeastOnce = true
        this.reconnectAttempts = 0
        this.updateStatus('open')
        this.flushQueue()
        this.openHandlers.forEach((handler) => handler())
      })

      socket.addEventListener('message', (event: MessageEvent<string>) => {
        try {
          const parsed = JSON.parse(event.data)
          const message = toObjectMessage(parsed)
          if (message === null) {
            return
          }
          this.messageHandlers.forEach((handler) => handler(message))
          if (typeof message.type === 'string') {
            this.messageHandlersByType.get(message.type)?.forEach((handler) => handler(message))
          }
        } catch {
          return
        }
      })

      socket.addEventListener('close', () => {
        this.socket = null
        if (!this.shouldReconnect) {
          this.updateStatus('closed')
          return
        }
        this.scheduleReconnect()
      })

      socket.addEventListener('error', () => {
        socket.close()
      })
    } catch {
      this.scheduleReconnect()
    }
  }

  private flushQueue(): void {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN || this.outboundQueue.length === 0) {
      return
    }

    for (const payload of this.outboundQueue) {
      this.socket.send(payload)
    }
    this.outboundQueue = []
  }

  private scheduleReconnect(): void {
    if (this.reconnectAttempts >= this.maxReconnectAttempts) {
      this.updateStatus('closed')
      return
    }

    this.reconnectAttempts += 1
    this.updateStatus('reconnecting')
    this.clearReconnectTimer()

    const exponent = Math.max(0, this.reconnectAttempts - 1)
    const delay = Math.min(this.reconnectMaxMs, this.reconnectBaseMs * this.reconnectMultiplier ** exponent)
    const jitter = Math.floor(Math.random() * Math.min(300, delay * 0.25))

    this.reconnectTimer = setTimeout(() => {
      this.connect()
    }, delay + jitter)
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
  }

  private updateStatus(status: WsConnectionStatus): void {
    if (this.status === status) {
      return
    }
    this.status = status
    this.statusHandlers.forEach((handler) => handler(status))
  }
}
