<script setup lang="ts">
import AppScalpingEventFeed from './AppScalpingEventFeed.vue'
import { useScalpingImpulseSettings } from '../model/scalping/useScalpingImpulseSettings'
import type { ScalpingEventRow } from '../model/scalping/mock'

defineProps<{
  rows: ScalpingEventRow[]
  isLive: boolean
}>()

const emit = defineEmits<{
  open: [row: ScalpingEventRow]
}>()

const { ignoreAsset } = useScalpingImpulseSettings()
</script>

<template>
  <AppScalpingEventFeed
    :rows="rows"
    :empty-title="isLive ? 'Ожидание импульсов…' : 'Нет связи'"
    ignorable
    terminals
    @ignore="ignoreAsset"
    @open="emit('open', $event)"
  />
</template>
