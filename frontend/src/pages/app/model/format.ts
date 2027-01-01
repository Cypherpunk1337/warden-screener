export const formatTime = (value: string | number): string => {
  const date = typeof value === 'number' ? new Date(value * 1000) : new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '—'
  }
  return date.toLocaleTimeString('ru-RU', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
}

export const formatVolumeShort = (value: number): string => {
  if (!Number.isFinite(value)) {
    return '0'
  }
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  }
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toFixed(2)
}

export const formatSignedPercent = (value: number): string => {
  if (!Number.isFinite(value)) {
    return '0.00%'
  }
  const prefix = value > 0 ? '+' : ''
  return `${prefix}${value.toFixed(2)}%`
}

export const formatNatr = (value: number | null): string => {
  if (value === null || !Number.isFinite(value)) {
    return '—'
  }
  return `${value.toFixed(2)}%`
}

export const formatRange5m = (value: number | null): string => {
  if (value === null || !Number.isFinite(value)) {
    return '—'
  }
  return `${value.toFixed(2)}%`
}

export const formatCorrelation = (value: number | null): string => {
  if (value === null || !Number.isFinite(value)) {
    return '—'
  }
  return value.toFixed(2)
}

export const formatTradesCount = (value: number | null): string => {
  if (value === null || !Number.isFinite(value)) {
    return '—'
  }
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return String(Math.round(value))
}
