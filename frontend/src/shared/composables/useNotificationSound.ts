import { notificationSoundUrlById } from '@/shared/assets/sounds'
import {
  NONE_SOUND_ID,
  useNotificationSoundSettings,
  type NotificationSoundType,
} from './useNotificationSoundSettings'

const MAX_QUEUE = 5

interface SoundRequest {
  src: Promise<string>
  volume: number
}

const soundSources = new Map<string, Promise<string>>()
const queue: SoundRequest[] = []
let playing = false
let muted = false

export const setNotificationSoundMuted = (value: boolean): void => {
  muted = value
}

const loadSoundSource = (soundId: string): Promise<string> | null => {
  if (soundId === NONE_SOUND_ID) return null
  const url = notificationSoundUrlById.get(soundId)
  if (!url) return null
  let source = soundSources.get(soundId)
  if (!source) {
    source = fetch(url)
      .then((response) => (response.ok ? response.blob() : Promise.reject(new Error(String(response.status)))))
      .then((blob) => URL.createObjectURL(blob))
      .catch(() => {
        soundSources.delete(soundId)
        return url
      })
    soundSources.set(soundId, source)
  }
  return source
}

const playNext = (): void => {
  const request = queue.shift()
  if (request === undefined) {
    playing = false
    return
  }
  playing = true
  void request.src.then((src) => {
    const audio = new Audio(src)
    audio.volume = request.volume
    let advanced = false
    const advance = (): void => {
      if (advanced) return
      advanced = true
      playNext()
    }
    audio.addEventListener('ended', advance)
    audio.addEventListener('error', advance)
    const promise = audio.play()
    if (promise && typeof promise.catch === 'function') {
      promise.catch(advance)
    }
  })
}

const enqueue = (soundId: string, volumePercent: number): void => {
  const source = loadSoundSource(soundId)
  if (!source) return
  if (queue.length >= MAX_QUEUE) return
  queue.push({ src: source, volume: Math.max(0, Math.min(1, volumePercent / 100)) })
  if (!playing) playNext()
}

export const useNotificationSound = () => {
  const { settings } = useNotificationSoundSettings()

  const play = (type: NotificationSoundType): void => {
    if (muted) return
    if (!settings.enabled) return
    enqueue(settings.sounds[type], settings.volume)
  }

  const playSound = (soundId: string, options?: { ignoreMute?: boolean }): void => {
    if (!options?.ignoreMute) {
      if (muted) return
      if (!settings.enabled) return
    }
    enqueue(soundId, settings.volume)
  }

  const preview = (soundId: string, volumePercent?: number): void => {
    queue.length = 0
    enqueue(soundId, typeof volumePercent === 'number' ? volumePercent : settings.volume)
  }

  return { play, playSound, preview }
}
