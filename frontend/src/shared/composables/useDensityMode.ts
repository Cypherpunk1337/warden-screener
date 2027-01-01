import { toRef } from 'vue'
import type { DensityMode } from '@/shared/api/types'
import { densitiesSettings } from './densitiesSettings'

const densityMode = toRef(densitiesSettings, 'mode')

const setDensityMode = (mode: DensityMode): void => {
  densitiesSettings.mode = mode
}

export const useDensityMode = () => ({ densityMode, setDensityMode })
