import { runtimeConfig } from '@/shared/config/runtime'
import { RealtimeWsClient } from './realtime-client'

export const realtimeWsClient = new RealtimeWsClient({ url: runtimeConfig.wsUrl })
