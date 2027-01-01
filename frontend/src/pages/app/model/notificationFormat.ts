import type { RdsCustomAlertDetail } from '@/shared/ws'

export const formatNotificationVolume = (value: number): string => {
  const abs = Math.abs(value)
  if (abs >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(1)}B$`
  if (abs >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M$`
  if (abs >= 1_000) return `${(value / 1_000).toFixed(0)}K$`
  return `${Math.round(value)}$`
}

const formatDetailValue = (detail: RdsCustomAlertDetail): string => {
  if (detail.unit === 'percent') return `${detail.value > 0 ? '+' : ''}${detail.value.toFixed(2)}%`
  if (detail.unit === 'count') return `${Math.round(detail.value)}`
  if (detail.unit === 'ratio') return detail.value.toFixed(2)
  return formatNotificationVolume(detail.value)
}

export const formatCustomAlertDetails = (details: RdsCustomAlertDetail[]): string[] =>
  details.map((detail) => {
    const parts = [detail.label]
    if (detail.window_label) parts.push(detail.window_label)
    parts.push(formatDetailValue(detail))

    let line = parts.join(' ')
    if (detail.ratio !== undefined && detail.ratio > 0) line += ` ×${detail.ratio.toFixed(1)}`
    if (detail.side === 'buy') line += ' покупка'
    else if (detail.side === 'sell') line += ' продажа'
    return line
  })
