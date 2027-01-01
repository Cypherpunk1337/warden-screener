<script setup lang="ts">
import { computed } from 'vue'
import { useFundingClock } from '@/shared/composables'

const props = defineProps<{ nextFundingTime: number }>()

const { nowMs } = useFundingClock()

const text = computed<string>(() => {
  const total = Math.floor(Math.max(0, props.nextFundingTime - nowMs.value) / 1000)
  const pad = (value: number): string => value.toString().padStart(2, '0')
  return `${pad(Math.floor(total / 3600))}:${pad(Math.floor((total % 3600) / 60))}:${pad(total % 60)}`
})
</script>

<template>
  <span class="app-funding-countdown">{{ text }}</span>
</template>

<style scoped lang="scss">
.app-funding-countdown {
  font-variant-numeric: tabular-nums;
}
</style>
