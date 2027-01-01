export const stableStringify = (value: unknown): string => {
  if (Array.isArray(value)) return `[${value.map((item) => stableStringify(item ?? null)).join(',')}]`
  if (typeof value === 'object' && value !== null) {
    const record = value as Record<string, unknown>
    const keys = Object.keys(record).filter((key) => record[key] !== undefined).sort()
    return `{${keys.map((key) => `${JSON.stringify(key)}:${stableStringify(record[key])}`).join(',')}}`
  }
  return JSON.stringify(value ?? null)
}

export const mergeMarketDrawings = <T extends { id: string }>(
  base: ReadonlyMap<string, string>,
  local: readonly T[],
  server: readonly T[],
  preferServer = false,
): T[] => {
  const localById = new Map(local.map((d) => [d.id, d]))
  const result: T[] = []
  const taken = new Set<string>()
  for (const remote of server) {
    const mine = localById.get(remote.id)
    const baseJson = base.get(remote.id)
    const changedRemotely = baseJson === undefined || stableStringify(remote) !== baseJson
    if (mine) {
      const changedLocally = baseJson === undefined || stableStringify(mine) !== baseJson
      result.push(changedLocally && !(preferServer && changedRemotely) ? mine : remote)
      taken.add(remote.id)
      continue
    }
    if (baseJson === undefined || (preferServer && changedRemotely)) result.push(remote)
  }
  for (const mine of local) {
    if (taken.has(mine.id)) continue
    const baseJson = base.get(mine.id)
    if (baseJson === undefined || (!preferServer && stableStringify(mine) !== baseJson)) result.push(mine)
  }
  return result
}
