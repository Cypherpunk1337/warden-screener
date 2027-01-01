export type Json = null | boolean | number | string | Json[] | JsonObject

export interface JsonObject {
  [key: string]: Json
}

export const isJsonObject = (value: unknown): value is JsonObject =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

export const toJson = (value: unknown): Json => {
  if (value === undefined) return null
  return JSON.parse(JSON.stringify(value)) as Json
}

export const cloneJson = <T extends Json | undefined>(value: T): T =>
  value === undefined ? value : (JSON.parse(JSON.stringify(value)) as T)

export const jsonEqual = (a: Json | undefined, b: Json | undefined): boolean => {
  if (a === b) return true
  if (a === undefined || b === undefined || a === null || b === null) return false
  if (Array.isArray(a)) {
    if (!Array.isArray(b) || a.length !== b.length) return false
    return a.every((item, i) => jsonEqual(item, b[i]))
  }
  if (isJsonObject(a)) {
    if (!isJsonObject(b)) return false
    const aKeys = Object.keys(a)
    if (aKeys.length !== Object.keys(b).length) return false
    return aKeys.every((key) => key in b && jsonEqual(a[key], b[key]))
  }
  return false
}

export const createMergePatch = (base: Json | undefined, next: Json): Json | undefined => {
  if (!isJsonObject(base) || !isJsonObject(next)) {
    return jsonEqual(base, next) ? undefined : cloneJson(next)
  }
  const patch: JsonObject = {}
  for (const key of Object.keys(base)) {
    if (!(key in next)) patch[key] = null
  }
  for (const [key, value] of Object.entries(next)) {
    if (!(key in base)) {
      patch[key] = cloneJson(value)
      continue
    }
    const sub = createMergePatch(base[key], value)
    if (sub !== undefined) patch[key] = sub
  }
  return Object.keys(patch).length > 0 ? patch : undefined
}

export const applyMergePatch = (target: Json | undefined, patch: Json): Json => {
  if (!isJsonObject(patch)) return cloneJson(patch)
  const result: JsonObject = isJsonObject(target) ? cloneJson(target) : {}
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) {
      delete result[key]
      continue
    }
    result[key] = applyMergePatch(result[key], value)
  }
  return result
}
