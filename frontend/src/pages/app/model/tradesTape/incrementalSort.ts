export interface IncrementalSortState<T> {
  source: T[]
  sorted: T[]
}

interface SourceChange<T> {
  removed: T[]
  appended: T[]
}

const resolveSourceChange = <T>(previous: T[], next: T[]): SourceChange<T> | null => {
  const limit = Math.min(previous.length, next.length)
  let start = 0
  while (start < limit && previous[start] === next[start]) start += 1

  let removedCount = 0
  if (start < previous.length) {
    removedCount = previous.length - start
    if (start < next.length) {
      const anchor = next[start]
      for (let index = start + 1; index < previous.length; index += 1) {
        if (previous[index] === anchor) {
          removedCount = index - start
          break
        }
      }
    }
  }

  const keptTailCount = previous.length - start - removedCount
  for (let offset = 0; offset < keptTailCount; offset += 1) {
    if (previous[start + removedCount + offset] !== next[start + offset]) return null
  }

  return {
    removed: previous.slice(start, start + removedCount),
    appended: next.slice(start + keptTailCount),
  }
}

export const sortIncrementally = <T>(
  previous: IncrementalSortState<T> | null,
  source: T[],
  compare: (left: T, right: T) => number,
): T[] => {
  if (!previous || previous.source.length === 0) {
    return source.slice().sort(compare)
  }

  const change = resolveSourceChange(previous.source, source)
  if (!change || (change.removed.length + change.appended.length) * 2 > previous.source.length) {
    return source.slice().sort(compare)
  }
  if (change.removed.length === 0 && change.appended.length === 0) {
    return previous.sorted
  }

  let kept = previous.sorted
  if (change.removed.length > 0) {
    const removedSet = new Set(change.removed)
    kept = kept.filter((item) => !removedSet.has(item))
  }
  return kept.concat(change.appended).sort(compare)
}
