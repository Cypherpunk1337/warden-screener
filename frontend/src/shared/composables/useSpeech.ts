import { computed, shallowRef } from 'vue'

export interface SpeechRequest {
  parts: string[]
  voiceUri: string
  rate: number
  volume: number
}

const MAX_QUEUE = 5
const DEFAULT_LANG = 'ru-RU'
const KEEP_ALIVE_INTERVAL_MS = 10_000

const isSupported = typeof window !== 'undefined' && 'speechSynthesis' in window

const allVoices = shallowRef<SpeechSynthesisVoice[]>([])

const isRussian = (voice: SpeechSynthesisVoice): boolean => voice.lang.toLowerCase().startsWith('ru')

const voices = computed<SpeechSynthesisVoice[]>(() => {
  const russian = allVoices.value.filter(isRussian)
  return [
    ...russian.filter((voice) => !voice.localService),
    ...russian.filter((voice) => voice.localService),
  ]
})

export const voiceId = (voice: SpeechSynthesisVoice, index: number): string =>
  `${voice.voiceURI}#${index}`

const queue: SpeechRequest[] = []
let speaking = false
let keepAliveTimer: ReturnType<typeof setInterval> | null = null

const syncVoices = (): void => {
  allVoices.value = window.speechSynthesis.getVoices()
}

const pickVoice = (id: string): SpeechSynthesisVoice | undefined => {
  if (id.length === 0) return undefined
  const separator = id.lastIndexOf('#')
  const uri = separator === -1 ? id : id.slice(0, separator)
  const index = separator === -1 ? -1 : Number(id.slice(separator + 1))
  const byIndex = Number.isInteger(index) ? voices.value[index] : undefined
  if (byIndex && byIndex.voiceURI === uri) return byIndex
  return voices.value.find((item) => item.voiceURI === uri)
}

if (isSupported) {
  syncVoices()
  window.speechSynthesis.addEventListener('voiceschanged', syncVoices)
}

const stopKeepAlive = (): void => {
  if (keepAliveTimer === null) return
  clearInterval(keepAliveTimer)
  keepAliveTimer = null
}

const startKeepAlive = (): void => {
  if (keepAliveTimer !== null) return
  keepAliveTimer = setInterval(() => {
    if (!window.speechSynthesis.speaking) {
      stopKeepAlive()
      return
    }
    window.speechSynthesis.pause()
    window.speechSynthesis.resume()
  }, KEEP_ALIVE_INTERVAL_MS)
}

const playNext = (): void => {
  const request = queue.shift()
  if (request === undefined) {
    speaking = false
    stopKeepAlive()
    return
  }
  speaking = true

  const utterance = new SpeechSynthesisUtterance(request.parts.join(' '))
  const voice = pickVoice(request.voiceUri)
  if (voice) {
    utterance.voice = voice
    utterance.lang = voice.lang
  } else {
    utterance.lang = DEFAULT_LANG
  }
  utterance.rate = request.rate
  utterance.volume = request.volume
  utterance.onend = playNext
  utterance.onerror = playNext

  window.speechSynthesis.speak(utterance)
  startKeepAlive()
}

const speak = (request: SpeechRequest): void => {
  if (!isSupported) return
  const trimmed = request.parts
    .map((part) => part.trim())
    .filter((part) => part.length > 0)
  if (trimmed.length === 0) return
  if (queue.length >= MAX_QUEUE) return

  queue.push({ ...request, parts: trimmed })
  if (!speaking) playNext()
}

const cancel = (): void => {
  if (!isSupported) return
  queue.length = 0
  speaking = false
  window.speechSynthesis.cancel()
  stopKeepAlive()
}

export const useSpeech = () => ({
  isSupported,
  voices,
  speak,
  cancel,
})
