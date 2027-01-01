const CJK_PATTERN = /[\u3400-\u4DBF\u4E00-\u9FFF\uF900-\uFAFF]|[\u{20000}-\u{2FA1F}]/u

const CJK_COIN_LABEL = 'Китаец'

export const formatSpeechCoin = (symbol: string): string =>
  CJK_PATTERN.test(symbol) ? CJK_COIN_LABEL : symbol

export const buildSpeechParts = (
  template: string,
  values: Record<string, string>,
  placeholders: readonly string[],
): string[] => {
  const pattern = new RegExp(`\\{(${placeholders.join('|')})\\}`, 'g')
  const parts: string[] = []
  let cursor = 0
  let match = pattern.exec(template)

  const appendLiteral = (literal: string): void => {
    if (literal.length === 0) return
    if (parts.length > 0) {
      parts[parts.length - 1] += literal
      return
    }
    if (literal.trim().length > 0) parts.push(literal)
  }

  while (match !== null) {
    appendLiteral(template.slice(cursor, match.index))
    parts.push(values[match[1]] ?? match[0])
    cursor = match.index + match[0].length
    match = pattern.exec(template)
  }
  appendLiteral(template.slice(cursor))

  return parts
    .map((part) => part.replace(/\s+/g, ' ').trim())
    .filter((part) => part.length > 0)
}

export const formatSpeechExchange = (label: string, marketType: string): string => {
  const normalized = marketType.toLowerCase()
  const market = normalized === 'spot' || normalized === 's' ? 'спот' : 'фьючерс'
  return `${label} ${market}`
}

export const truncateToTenth = (value: number): string => {
  const rounded = Math.abs(Number(value.toFixed(2)))
  const truncated = Math.floor(rounded * 10) / 10
  return Number.isInteger(truncated) ? String(truncated) : truncated.toFixed(1)
}

export const pluralize = (value: number, forms: [string, string, string]): string => {
  if (!Number.isInteger(value)) return forms[1]
  const abs = Math.abs(value) % 100
  const tail = abs % 10
  if (abs > 10 && abs < 20) return forms[2]
  if (tail > 1 && tail < 5) return forms[1]
  if (tail === 1) return forms[0]
  return forms[2]
}

const VOLUME_UNITS: { threshold: number; forms: [string, string, string] }[] = [
  { threshold: 1_000_000_000, forms: ['миллиард', 'миллиарда', 'миллиардов'] },
  { threshold: 1_000_000, forms: ['миллион', 'миллиона', 'миллионов'] },
  { threshold: 1_000, forms: ['тысяча', 'тысячи', 'тысяч'] },
]

export const formatSpeechVolume = (value: number): string => {
  const amount = Math.abs(value)
  for (const unit of VOLUME_UNITS) {
    if (amount < unit.threshold) continue
    const scaled = Math.floor(amount / unit.threshold)
    return `${scaled} ${pluralize(scaled, unit.forms)}`
  }
  const rounded = Math.round(amount)
  return `${rounded} ${pluralize(rounded, ['доллар', 'доллара', 'долларов'])}`
}
