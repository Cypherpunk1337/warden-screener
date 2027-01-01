<script setup lang="ts">
import { computed } from 'vue'
import type { DensityMode } from '@/shared/api/types'
import { UiTermSegmented, type UiTermSegment } from '@/shared/ui/terminal'
import { DENSITY_MODE_OPTIONS } from '../model/density/view'

const props = defineProps<{
  mode: DensityMode
}>()

const emit = defineEmits<{
  'update:mode': [mode: DensityMode]
}>()

const OPTIONS: readonly UiTermSegment[] = DENSITY_MODE_OPTIONS

const HINTS: Record<DensityMode, string> = {
  legacy: 'Плотности по объёму: базовый порог по биржам и монетам, средняя и большая — множители к нему.',
  v2: 'Плотности относительно среднего уровня стакана монеты: малые, средние, крупные и завалы.',
}

const hint = computed<string>(() => HINTS[props.mode])

const onChange = (value: string): void => {
  const next: DensityMode = value === 'v2' ? 'v2' : 'legacy'
  if (next !== props.mode) emit('update:mode', next)
}
</script>

<template>
  <section
    class="density-mode-switch"
    data-testid="density-mode-switch"
  >
    <div class="density-mode-switch__head">
      <span class="density-mode-switch__title">Режим плотностей</span>
      <UiTermSegmented
        :model-value="props.mode"
        :options="OPTIONS"
        variant="toggle"
        @update:model-value="onChange"
      />
    </div>
    <p class="density-mode-switch__hint">{{ hint }}</p>
  </section>
</template>

<style lang="scss">
.density-mode-switch {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-bottom: 12px;
  margin-bottom: 12px;
  border-bottom: 1px solid var(--app-border);
}

.density-mode-switch__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.density-mode-switch__title {
  font-size: 0.82rem;
  font-weight: 600;
  color: var(--app-text);
}

.density-mode-switch__hint {
  margin: 0;
  font-size: 0.72rem;
  color: var(--app-muted);
}
</style>
