<script setup lang="ts">
import { computed } from 'vue'
import { WORKSPACE_GRID_COLUMNS, type WidgetInstance } from '../model/useWorkspaces'
import { WORKSPACE_TEMPLATES, type WorkspaceTemplate } from '../model/workspace/workspaceTemplates'

const props = withDefaults(defineProps<{
  includeEmpty?: boolean
}>(), {
  includeEmpty: true,
})

const emit = defineEmits<{
  select: [template: WorkspaceTemplate]
}>()

const TIMEFRAME_LABELS: Record<string, string> = {
  '1m': '1м',
  '5m': '5м',
  '15m': '15м',
  '1h': '1ч',
  '4h': '4ч',
  '1d': '1д',
}

interface PreviewBlock {
  key: string
  label: string
  type: string
  style: Record<string, string>
}

const blockLabel = (widget: WidgetInstance): string => {
  if (widget.type === 'symbol_list') return 'Список'
  if (widget.type === 'order_book') return 'Стакан'
  if (widget.type === 'chart') {
    const tf = widget.config?.timeframe
    return typeof tf === 'string' ? TIMEFRAME_LABELS[tf] ?? tf : 'График'
  }
  return ''
}

const buildPreview = (template: WorkspaceTemplate): PreviewBlock[] => {
  const layout = template.build()
  if (layout.length === 0) return []
  const rows = layout.reduce((max, w) => Math.max(max, w.y + w.h), 0)
  return layout.map((widget) => ({
    key: widget.id,
    label: blockLabel(widget),
    type: widget.type,
    style: {
      left: `${(widget.x / WORKSPACE_GRID_COLUMNS) * 100}%`,
      top: `${(widget.y / rows) * 100}%`,
      width: `${(widget.w / WORKSPACE_GRID_COLUMNS) * 100}%`,
      height: `${(widget.h / rows) * 100}%`,
    },
  }))
}

const previews = computed<Array<{ template: WorkspaceTemplate; blocks: PreviewBlock[] }>>(() =>
  WORKSPACE_TEMPLATES
    .filter((template) => props.includeEmpty || template.id !== 'empty')
    .map((template) => ({ template, blocks: buildPreview(template) })),
)
</script>

<template>
  <div class="ws-template-picker">
    <button
      v-for="item in previews"
      :key="item.template.id"
      type="button"
      class="ws-template-picker__card"
      @click="emit('select', item.template)"
    >
      <div class="ws-template-picker__preview">
        <div
          v-if="item.blocks.length === 0"
          class="ws-template-picker__preview-empty"
        >Пусто</div>
        <div
          v-for="block in item.blocks"
          :key="block.key"
          class="ws-template-picker__block"
          :class="`ws-template-picker__block_${block.type}`"
          :style="block.style"
        >{{ block.label }}</div>
      </div>
      <div class="ws-template-picker__label">{{ item.template.label }}</div>
      <div class="ws-template-picker__desc">{{ item.template.description }}</div>
    </button>
  </div>
</template>

<style scoped lang="scss">
.ws-template-picker {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 10px;
}

.ws-template-picker__card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px;
  border: 1px solid var(--grid-separator-color);
  border-radius: 8px;
  background: var(--app-surface-strong);
  color: var(--app-text);
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s, background-color 0.15s;

  &:hover {
    border-color: var(--app-accent);
    background: color-mix(in srgb, var(--app-accent), transparent 92%);
  }
}

.ws-template-picker__preview {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  border: 1px solid var(--grid-separator-color);
  border-radius: 6px;
  background: var(--app-bg);
  overflow: hidden;
}

.ws-template-picker__preview-empty {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--app-muted);
  font-size: 11px;
}

.ws-template-picker__block {
  position: absolute;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid color-mix(in srgb, var(--app-text), transparent 78%);
  border-radius: 3px;
  background: color-mix(in srgb, var(--app-text), transparent 92%);
  color: var(--app-muted);
  font-size: 10px;
  line-height: 1;
  overflow: hidden;
  box-sizing: border-box;
}

.ws-template-picker__block_chart {
  border-color: color-mix(in srgb, var(--app-accent), transparent 60%);
  background: color-mix(in srgb, var(--app-accent), transparent 88%);
  color: var(--app-accent);
}

.ws-template-picker__label {
  font-size: 13px;
  font-weight: 600;
}

.ws-template-picker__desc {
  color: var(--app-muted);
  font-size: 11px;
  line-height: 1.4;
}
</style>
