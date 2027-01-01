import { computed, onBeforeUnmount, reactive, watch } from 'vue'
import { COMPONENT_GROUPS, TOKEN_GROUPS } from './uiKitVars'
import type { ComponentStyleGroup } from './uiKitVars'

type VarMap = Record<string, string>

const NO_STYLE: VarMap = {}

const applyToRoot = (overrides: VarMap, previous: readonly string[]): void => {
  previous.forEach((name) => document.documentElement.style.removeProperty(name))
  Object.entries(overrides).forEach(([name, value]) => {
    document.documentElement.style.setProperty(name, value)
  })
}

const formatBlock = (selector: string, entries: [string, string][]): string => {
  const body = entries.map(([name, value]) => `  ${name}: ${value};`).join('\n')
  return `${selector} {\n${body}\n}`
}

export const useUiKitTheme = () => {
  const tokens = reactive<VarMap>({})
  const styles = reactive<Record<string, VarMap>>(
    Object.fromEntries(COMPONENT_GROUPS.map((group) => [group.key, {}])),
  )

  let appliedRootVars: string[] = []

  const rootOverrides = computed<VarMap>(() => {
    const merged: VarMap = { ...tokens }
    COMPONENT_GROUPS.filter((group) => group.teleported).forEach((group) => {
      Object.assign(merged, styles[group.key])
    })
    return merged
  })

  watch(rootOverrides, (value) => {
    applyToRoot(value, appliedRootVars)
    appliedRootVars = Object.keys(value)
  }, { deep: true, immediate: true })

  onBeforeUnmount(() => {
    applyToRoot({}, appliedRootVars)
    appliedRootVars = []
  })

  const styleOf = (group: ComponentStyleGroup): VarMap =>
    group.teleported ? NO_STYLE : styles[group.key]

  const setToken = (name: string, value: string): void => {
    tokens[name] = value
  }

  const setStyle = (groupKey: string, name: string, value: string): void => {
    styles[groupKey][name] = value
  }

  const resetToken = (name: string): void => {
    delete tokens[name]
  }

  const resetStyle = (groupKey: string, name: string): void => {
    delete styles[groupKey][name]
  }

  const resetAll = (): void => {
    Object.keys(tokens).forEach((name) => delete tokens[name])
    COMPONENT_GROUPS.forEach((group) => {
      Object.keys(styles[group.key]).forEach((name) => delete styles[group.key][name])
    })
  }

  const changedCount = computed<number>(() =>
    Object.keys(tokens).length
    + COMPONENT_GROUPS.reduce((total, group) => total + Object.keys(styles[group.key]).length, 0))

  const orderedTokenEntries = computed<[string, string][]>(() =>
    TOKEN_GROUPS.flatMap((group) => group.vars)
      .filter((descriptor) => descriptor.name in tokens)
      .map((descriptor) => [descriptor.name, tokens[descriptor.name]]))

  const css = computed<string>(() => {
    const blocks: string[] = []

    if (orderedTokenEntries.value.length > 0) {
      blocks.push(formatBlock(':root', orderedTokenEntries.value))
    }

    COMPONENT_GROUPS.forEach((group) => {
      const entries = group.vars
        .filter((descriptor) => descriptor.name in styles[group.key])
        .map((descriptor): [string, string] => [descriptor.name, styles[group.key][descriptor.name]])
      if (entries.length > 0) blocks.push(formatBlock(group.selector, entries))
    })

    return blocks.join('\n\n')
  })

  return {
    tokens,
    styles,
    styleOf,
    setToken,
    setStyle,
    resetToken,
    resetStyle,
    resetAll,
    changedCount,
    css,
  }
}
