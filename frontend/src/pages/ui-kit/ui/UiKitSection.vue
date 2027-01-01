<script setup lang="ts">
import { ref } from 'vue'
import { useDemoSection } from '../model/useDemoSection'
import UiKitVarControl from './UiKitVarControl.vue'
import type { ComponentStyleGroup } from '../model/uiKitVars'

const props = defineProps<{
  title: string
  description: string
  usage: string
  code: string
  group: ComponentStyleGroup
}>()

const { values, previewStyle, setVar, resetVar } = useDemoSection(props.group)

const tab = ref<'props' | 'styles'>('props')
</script>

<template>
  <section class="ui-kit-section">
    <header class="ui-kit-section__head">
      <h2 class="ui-kit-section__title">{{ title }}</h2>
      <p class="ui-kit-section__description">{{ description }}</p>
      <p class="ui-kit-section__usage">{{ usage }}</p>
    </header>
    <div class="ui-kit-section__body">
      <div
        class="ui-kit-section__preview"
        :style="previewStyle"
      >
        <slot />
      </div>
      <div class="ui-kit-section__panel">
        <div class="ui-kit-section__tabs">
          <button
            type="button"
            class="ui-kit-section__tab"
            :class="{ 'ui-kit-section__tab_active': tab === 'props' }"
            @click="tab = 'props'"
          >props</button>
          <button
            type="button"
            class="ui-kit-section__tab"
            :class="{ 'ui-kit-section__tab_active': tab === 'styles' }"
            @click="tab = 'styles'"
          >
            стили
            <span
              v-if="Object.keys(values).length > 0"
              class="ui-kit-section__tab-dot"
            />
          </button>
        </div>
        <div
          v-show="tab === 'props'"
          class="ui-kit-section__controls"
        >
          <slot name="controls" />
        </div>
        <div
          v-show="tab === 'styles'"
          class="ui-kit-section__controls"
        >
          <UiKitVarControl
            v-for="descriptor in group.vars"
            :key="descriptor.name"
            :descriptor="descriptor"
            :value="values[descriptor.name]"
            @update="setVar(descriptor.name, $event)"
            @reset="resetVar(descriptor.name)"
          />
        </div>
      </div>
    </div>
    <pre class="ui-kit-section__code custom-scrollbar">{{ code }}</pre>
  </section>
</template>

<style scoped lang="scss">
.ui-kit-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--app-border);
  border-radius: 10px;
  background: var(--app-surface);
}

.ui-kit-section__head {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ui-kit-section__title {
  margin: 0;
  color: var(--app-text);
  font-size: 15px;
  font-weight: 600;
}

.ui-kit-section__description {
  margin: 0;
  color: var(--app-muted);
  font-size: 12px;
}

.ui-kit-section__usage {
  margin: 0;
  color: var(--app-accent);
  font-size: 11px;
}

.ui-kit-section__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: 16px;
  align-items: start;

  @media (max-width: 900px) {
    grid-template-columns: minmax(0, 1fr);
  }
}

.ui-kit-section__preview {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  min-height: 72px;
  padding: 16px;
  border: 1px dashed var(--app-border);
  border-radius: 8px;
  background: var(--app-bg);
}

.ui-kit-section__panel {
  border: 1px solid var(--app-border);
  border-radius: 8px;
  background: var(--app-bg-soft);
  overflow: hidden;
}

.ui-kit-section__tabs {
  display: flex;
  border-bottom: 1px solid var(--app-border);
}

.ui-kit-section__tab {
  position: relative;
  flex: 1;
  height: 26px;
  border: none;
  background: transparent;
  color: var(--app-muted);
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;

  &:hover {
    color: var(--app-text);
  }
}

.ui-kit-section__tab_active {
  color: var(--app-text);
  background: var(--app-surface-strong);
}

.ui-kit-section__tab-dot {
  display: inline-block;
  width: 5px;
  height: 5px;
  margin-left: 4px;
  vertical-align: middle;
  border-radius: 50%;
  background: var(--app-accent);
}

.ui-kit-section__controls {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 320px;
  padding: 10px;
  overflow-y: auto;
}

.ui-kit-section__code {
  margin: 0;
  padding: 10px 12px;
  overflow-x: auto;
  border-radius: 8px;
  background: var(--app-bg);
  color: var(--app-muted);
  font-family: var(--app-font-mono);
  font-size: 11px;
  line-height: 1.5;
  white-space: pre;
}
</style>
