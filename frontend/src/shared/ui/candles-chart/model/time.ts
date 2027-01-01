import type { SeriesAttachedParameter, Time } from 'lightweight-charts'

export type TimeScaleHandle = ReturnType<SeriesAttachedParameter<Time>['chart']['timeScale']>

export const isFiniteCoordinate = (value: number | null): value is number => value !== null && Number.isFinite(value)

export const normalizeCandleTimes = (items: Array<{ time: number }>): number[] => {
  const set = new Set<number>()
  items.forEach((item) => {
    if (Number.isFinite(item.time)) {
      set.add(item.time)
    }
  })
  return Array.from(set).sort((left, right) => left - right)
}

export const upsertCandleTime = (times: number[], time: number): void => {
  if (!Number.isFinite(time)) {
    return
  }
  if (times.length === 0) {
    times.push(time)
    return
  }
  let left = 0
  let right = times.length - 1
  while (left <= right) {
    const middle = Math.floor((left + right) / 2)
    const value = times[middle]
    if (value === undefined) {
      return
    }
    if (value === time) {
      return
    }
    if (value < time) {
      left = middle + 1
    } else {
      right = middle - 1
    }
  }
  times.splice(left, 0, time)
}

export const findNearestCandleTime = (times: number[], target: number): number | null => {
  if (times.length === 0 || !Number.isFinite(target)) {
    return null
  }
  let left = 0
  let right = times.length - 1
  while (left <= right) {
    const middle = Math.floor((left + right) / 2)
    const value = times[middle]
    if (value === undefined) {
      return null
    }
    if (value === target) {
      return value
    }
    if (value < target) {
      left = middle + 1
    } else {
      right = middle - 1
    }
  }

  const prev = right >= 0 ? (times[right] ?? null) : null
  const next = left < times.length ? (times[left] ?? null) : null
  if (prev === null) {
    return next
  }
  if (next === null) {
    return prev
  }
  return target - prev <= next - target ? prev : next
}

export const findCandleTimeInsertionIndex = (times: number[], target: number): number => {
  let left = 0
  let right = times.length - 1

  while (left <= right) {
    const middle = Math.floor((left + right) / 2)
    const value = times[middle]
    if (value === undefined) {
      break
    }
    if (value < target) {
      left = middle + 1
    } else {
      right = middle - 1
    }
  }

  return left
}

export const findCandleIndexAtOrBefore = (times: number[], target: number): number | null => {
  if (times.length === 0 || !Number.isFinite(target)) {
    return null
  }

  const insertionIndex = findCandleTimeInsertionIndex(times, target)
  const exactTime = insertionIndex < times.length ? times[insertionIndex] : undefined
  if (exactTime === target) {
    return insertionIndex
  }
  const previousIndex = insertionIndex - 1
  if (previousIndex < 0) {
    return null
  }
  return previousIndex
}

export const timeToCoordinate = (timeScale: TimeScaleHandle, time: number): number | null => {
  const coordinate = timeScale.timeToCoordinate(time as Time)
  if (!isFiniteCoordinate(coordinate)) {
    return null
  }
  return Number(coordinate)
}

export const resolveTimeCoordinate = (timeScale: TimeScaleHandle, candleTimes: number[], target: number): number | null => {
  if (!Number.isFinite(target)) {
    return null
  }

  const exact = timeToCoordinate(timeScale, target)
  if (exact !== null) {
    return exact
  }

  if (candleTimes.length === 0) {
    return null
  }

  const insertionIndex = findCandleTimeInsertionIndex(candleTimes, target)
  const previous = insertionIndex > 0 ? (candleTimes[insertionIndex - 1] ?? null) : null
  const next = insertionIndex < candleTimes.length ? (candleTimes[insertionIndex] ?? null) : null

  if (previous !== null && next !== null && previous !== next) {
    const previousX = timeToCoordinate(timeScale, previous)
    const nextX = timeToCoordinate(timeScale, next)
    if (previousX !== null && nextX !== null) {
      const ratio = (target - previous) / (next - previous)
      return previousX + (nextX - previousX) * ratio
    }
  }

  const nearest = findNearestCandleTime(candleTimes, target)
  if (nearest === null) {
    return null
  }

  return timeToCoordinate(timeScale, nearest)
}
