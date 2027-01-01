export const reuseUnchangedItems = <T extends { symbol: string }>(
  previous: T[],
  next: T[],
  isSame: (existing: T, candidate: T) => boolean,
  onReuse?: (existing: T, candidate: T) => void,
): T[] => {
  const previousBySymbol = new Map<string, T>()
  for (const item of previous) previousBySymbol.set(item.symbol, item)

  let isUnchanged = next.length === previous.length
  const merged = next.map((candidate, index) => {
    const existing = previousBySymbol.get(candidate.symbol)
    if (!existing || !isSame(existing, candidate)) {
      isUnchanged = false
      return candidate
    }
    onReuse?.(existing, candidate)
    if (previous[index] !== existing) isUnchanged = false
    return existing
  })
  return isUnchanged ? previous : merged
}

export const hasSameFields = <T extends object>(existing: T, candidate: T): boolean => {
  for (const key in candidate) {
    if (existing[key] !== candidate[key]) return false
  }
  return true
}
