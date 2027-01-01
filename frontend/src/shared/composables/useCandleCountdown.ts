import { computed, onBeforeUnmount, ref, type ComputedRef, type Ref } from 'vue'

export type CandleCountdownTimeframe = '1s' | '5s' | '15s' | '1m' | '5m' | '15m' | '1h' | '2h' | '4h' | '1d'

const TIMEFRAME_SECONDS: Record<CandleCountdownTimeframe, number> = {
  '1s': 1,
  '5s': 5,
  '15s': 15,
  '1m': 60,
  '5m': 300,
  '15m': 900,
  '1h': 3600,
  '2h': 7200,
  '4h': 14400,
  '1d': 86400,
}

const COUNTDOWN_TICK_MS = 100

const pad2 = (value: number): string => value.toString().padStart(2, '0')

const formatCountdown = (secondsLeft: number): string => {
  const total = Math.max(0, Math.ceil(secondsLeft))
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const seconds = total % 60
  if (hours > 0) {
    return `${hours}:${pad2(minutes)}:${pad2(seconds)}`
  }
  return `${pad2(minutes)}:${pad2(seconds)}`
}

interface UseCandleCountdownParams {
  timeframe: Ref<CandleCountdownTimeframe> | ComputedRef<CandleCountdownTimeframe>
  lastCandleTime: Ref<number | null> | ComputedRef<number | null>
  serverOffsetMs: Ref<number | null> | ComputedRef<number | null>
}

export const useCandleCountdown = ({
  timeframe,
  lastCandleTime,
  serverOffsetMs,
}: UseCandleCountdownParams) => {
  const nowMs = ref(Date.now())
  const tickTimer = setInterval(() => {
    nowMs.value = Date.now()
  }, COUNTDOWN_TICK_MS)

  onBeforeUnmount(() => {
    clearInterval(tickTimer)
  })

  const text = computed<string | null>(() => {
    const offset = serverOffsetMs.value
    const candleTime = lastCandleTime.value
    if (offset === null || candleTime === null) {
      return null
    }
    const intervalSeconds = TIMEFRAME_SECONDS[timeframe.value]
    const serverNowMs = nowMs.value + offset
    const elapsedSeconds = serverNowMs / 1000 - candleTime
    const periods = Math.max(1, Math.floor(elapsedSeconds / intervalSeconds) + 1)
    const closeTimeMs = (candleTime + periods * intervalSeconds) * 1000
    const secondsLeft = (closeTimeMs - serverNowMs) / 1000
    return formatCountdown(secondsLeft)
  })

  return { text }
}
