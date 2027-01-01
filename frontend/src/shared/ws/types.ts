import type { ChartTrendLine, DensityEventItem, DensityFilter, DensitySubscriptionFilter, Direction, Exchange } from '@/shared/api/types'

export interface MetricsStreamItem {
  exchange: Exchange
  symbol: string
  volume_usd: number
  change_24h_percent: number
  natr: number | null
  natr_1m_30: number | null
  natr_5m_14: number | null
  range_5m: number | null
  correlation: number | null
  trade_count_24h: number | null
  updated_at: number
}

export interface RdsMetricsTickerPayload {
  symbol: string
  exchange: string
  market_type: string
  volume24h_usdt: number
  change24h_pct: number
  trade_count_24h: number | null
  updated_at: number
}

export interface RdsMetricsTickerMessage {
  type: 'metrics.ticker'
  subscription_id?: string
  subscription_ids?: string[]
  payload: RdsMetricsTickerPayload
}

export interface RdsMetricsCandlePayload {
  symbol: string
  exchange: string
  market_type: string
  natr: number | null
  natr_1m_30: number | null
  natr_5m_14: number | null
  correlation: number | null
  range_5m: number | null
  updated_at: number
}

export interface RdsMetricsCandleMessage {
  type: 'metrics.candle'
  subscription_id?: string
  subscription_ids?: string[]
  payload: RdsMetricsCandlePayload
}

export interface RdsDensityMessage {
  type: 'density'
  subscription_id?: string
  subscription_ids?: string[]
  payload: DensityEventItem
}

export interface DensityNotificationPayload {
  user_id: string
  mode?: 'legacy' | 'v2'
  kind: 'appeared' | 'approach' | 'erosion'
  exchange: string
  market_type: string
  symbol: string
  base_asset: string
  side: 'bid' | 'ask'
  price: number
  volume_usdt: number
  distance_percent: number
  tier?: 'base_tier' | 'tier_1' | 'tier_2'
  multiplier?: number
  telegram: boolean
  cluster?: boolean
  price_from?: number
  price_to?: number
  levels_count?: number
}

export interface RdsDensityNotificationMessage {
  type: 'density.notification'
  payload: DensityNotificationPayload
}

export interface AggtadeImpulsePayload {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  direction: Direction
  base_price: number
  price: number
  distance: number
  timestamp: number
  total_buy_volume: number
  total_sell_volume: number
  net_volume: number
  trades_count: number
}

export interface KlineImpulsePayload {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  direction: Direction
  percent: number
  interval: string
  timestamp: number
}

export interface RdsAggtadeImpulseMessage {
  type: 'impulse.aggtrade'
  subscription_id?: string
  subscription_ids?: string[]
  payload: AggtadeImpulsePayload
}

export interface RdsKlineImpulseMessage {
  type: 'impulse.kline'
  subscription_id?: string
  subscription_ids?: string[]
  payload: KlineImpulsePayload
}

export interface BigTradePayload {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  side: 'buy' | 'sell'
  notional: number
  qty: number
  first_price: number
  last_price: number
  move_pct: number
  levels: number
  trades: number
  timestamp: number
}

export interface RdsBigTradeMessage {
  type: 'bigtrade.detected'
  subscription_id?: string
  subscription_ids?: string[]
  payload: BigTradePayload
}

export interface RdsLevelConfirmedPayload {
  symbol: string
  exchange: string
  market_type: string
  side: 'support' | 'resistance'
  price: number
  level_timestamp: number
}

export interface RdsLevelTouchPayload {
  symbol: string
  exchange: string
  market_type: string
  side: 'support' | 'resistance'
  level_price: number
  deviation_percent: number
  candle_open_time: number
}

export interface RdsLevelBrokenPayload {
  symbol: string
  exchange: string
  market_type: string
  side: 'support' | 'resistance'
  price: number
  breakout_timestamp: number
}

export interface RdsLevelConfirmedMessage {
  type: 'level.confirmed'
  payload: RdsLevelConfirmedPayload
}

export interface RdsLevelTouchMessage {
  type: 'level.touch'
  payload: RdsLevelTouchPayload
}

export interface RdsLevelBrokenMessage {
  type: 'level.broken'
  payload: RdsLevelBrokenPayload
}

export interface RdsTrendlinePayload {
  symbol: string
  exchange: string
  market_type: string
  timeframe: string
  lines: ChartTrendLine[]
}

export interface RdsTrendlineMessage {
  type: 'trendline'
  subscription_id?: string
  subscription_ids?: string[]
  payload: RdsTrendlinePayload
}

export interface RdsAlertTriggeredPayload {
  alert_id: string
  user_id: string
  exchange: string
  market: string
  symbol: string
  level: number
  price: number
  triggered_at: string
}

export interface RdsAlertTriggeredMessage {
  type: 'alert.triggered'
  payload: RdsAlertTriggeredPayload
}

export interface RdsTrendAlertTriggeredPayload {
  alert_id: string
  user_id: string
  exchange: string
  market: string
  symbol: string
  t1: number
  p1: number
  t2: number
  p2: number
  direction: 'cross_up' | 'cross_down'
  line_value: number
  price: number
  triggered_at: string
}

export interface RdsTrendAlertTriggeredMessage {
  type: 'trend_alert.triggered'
  payload: RdsTrendAlertTriggeredPayload
}

export interface RdsCustomAlertDetail {
  metric: string
  label: string
  window?: string
  window_label?: string
  suffix: string
  unit: string
  value: number
  ratio?: number
  side?: string
}

export interface RdsCustomAlertTriggeredPayload {
  alert_id: string
  event_id: string
  user_id: string
  name: string
  exchange: string
  market: string
  symbol: string
  base_asset: string
  price: number
  values: Record<string, number>
  ratios?: Record<string, number>
  sides?: Record<string, string>
  sound_id?: string
  open_tigertrade?: boolean
  open_vataga?: boolean
  tigertrade_link_group?: string
  details?: RdsCustomAlertDetail[]
  triggered_at: string
}

export interface RdsCustomAlertMutedPayload {
  alert_id: string
  user_id: string
  name: string
  kind: string
  limit: number
}

export interface RdsCustomAlertMutedMessage {
  type: 'custom_alert.muted'
  payload: RdsCustomAlertMutedPayload
}

export interface RdsCustomAlertTriggeredMessage {
  type: 'custom_alert.triggered'
  payload: RdsCustomAlertTriggeredPayload
}

export interface FundingUpdatePayload {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  rate: number
  next_funding_time: number
  timestamp: number
}

export interface RdsFundingUpdateMessage {
  type: 'funding.updated'
  payload: FundingUpdatePayload
}

export interface TwapEventPayload {
  exchange: string
  market_type: string
  twap_id: number
  hash?: string
  user: string
  coin: string
  side: string
  sz: number
  executed_sz: number
  executed_ntl: number
  total_ntl: number
  minutes: number
  randomize: boolean
  reduce_only: boolean
  started_at: number
  milestone?: number
  reason?: string
  description?: string
  slice_px?: number
  slice_sz?: number
  slice_time?: number
  ts: number
}

export interface RdsTwapDetectedMessage {
  type: 'twap.detected'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapStartedMessage {
  type: 'twap.started'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapSliceMessage {
  type: 'twap.slice'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapMilestoneMessage {
  type: 'twap.milestone'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapFinishedMessage {
  type: 'twap.finished'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapTerminatedMessage {
  type: 'twap.terminated'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export interface RdsTwapErrorMessage {
  type: 'twap.error'
  subscription_id?: string
  subscription_ids?: string[]
  payload: TwapEventPayload
}

export type UptickDirection = 'up' | 'down'

export interface UptickEventPayload {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  direction: UptickDirection
  price: number
  limit: number
  gap_ticks: number
  wall_usd: number
  imb: number
  duration_s?: number
  touches?: number
  wall_max_usd?: number
  imb_max?: number
  timestamp: number
}

export interface UptickVenue {
  key: string
  exchange: string
  market_type: string
}

export const UPTICK_VENUES: UptickVenue[] = [
  { key: 'okx_swap', exchange: 'okx', market_type: 'swap' },
  { key: 'bybit_linear', exchange: 'bybit', market_type: 'linear' },
]

export const UPTICK_EXCHANGE_FILTERS = UPTICK_VENUES.map(
  ({ exchange, market_type }) => ({ exchange, market_type }),
)

export interface RdsUptickPinnedMessage {
  type: 'uptick.pinned'
  subscription_id?: string
  subscription_ids?: string[]
  payload: UptickEventPayload
}

export interface RdsUptickWallGoneMessage {
  type: 'uptick.wall_gone'
  subscription_id?: string
  subscription_ids?: string[]
  payload: UptickEventPayload
}

export interface RdsUptickReleasedMessage {
  type: 'uptick.released'
  subscription_id?: string
  subscription_ids?: string[]
  payload: UptickEventPayload
}

export interface AlgoSeriesPrintPayload {
  notional: number
  qty: number
  price: number
  move_pct: number
  timestamp: string
}

export interface AlgoSeriesPayload {
  id: string
  event: 'detected' | 'updated' | 'finished'
  pattern: string
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  side: 'buy' | 'sell'
  interval_sec: number
  avg_notional: number
  total_notional: number
  amount: number
  prints_count: number
  prints?: AlgoSeriesPrintPayload[]
  last_print?: AlgoSeriesPrintPayload
  first_price: number
  last_price: number
  move_pct: number
  started_at: number
  detected_at?: number
  last_print_at: number
  active: boolean
}

export interface RdsAlgoSeriesMessage {
  type: 'algo'
  subscription_id?: string
  subscription_ids?: string[]
  payload: AlgoSeriesPayload
}

export interface WsErrorMessage {
  type: 'error'
  error: string
  message: string
}

export interface WsUnknownMessage {
  type?: string
  [key: string]: unknown
}

export interface RdsSettingsUpdatedPayload {
  user_id: string
  kind: 'doc' | 'drawings'
  schema?: number
  rev?: number
  origin?: string
  sections?: string[]
  markets?: string[]
}

export interface RdsSettingsUpdatedMessage {
  type: 'settings.updated'
  payload: RdsSettingsUpdatedPayload
}

export type RealtimeIncomingMessage =
  | RdsMetricsTickerMessage
  | RdsMetricsCandleMessage
  | RdsDensityMessage
  | RdsDensityNotificationMessage
  | RdsAggtadeImpulseMessage
  | RdsKlineImpulseMessage
  | RdsBigTradeMessage
  | RdsLevelConfirmedMessage
  | RdsLevelTouchMessage
  | RdsLevelBrokenMessage
  | RdsTrendlineMessage
  | RdsAlertTriggeredMessage
  | RdsTrendAlertTriggeredMessage
  | RdsCustomAlertTriggeredMessage
  | RdsCustomAlertMutedMessage
  | RdsSettingsUpdatedMessage
  | RdsFundingUpdateMessage
  | RdsTwapDetectedMessage
  | RdsTwapStartedMessage
  | RdsTwapSliceMessage
  | RdsTwapMilestoneMessage
  | RdsTwapFinishedMessage
  | RdsTwapTerminatedMessage
  | RdsTwapErrorMessage
  | RdsUptickPinnedMessage
  | RdsUptickWallGoneMessage
  | RdsUptickReleasedMessage
  | RdsAlgoSeriesMessage
  | WsErrorMessage
  | WsUnknownMessage


export interface RdsSubscribeMessage {
  type: 'subscribe'
  channel: string
  subscription_id?: string
  subscription_ids?: string[]
  symbol?: string
  base_asset?: string
  base_assets?: string[]
  filters?: DensityFilter[]
  event_types?: string[]
  timeframes?: string[]
  min_amount?: number
  min_move?: number
  max_distance?: number
  mode?: 'legacy' | 'v2'
  density_filter?: DensitySubscriptionFilter
}

export interface RdsUnsubscribeMessage {
  type: 'unsubscribe'
  channel: string
  subscription_id?: string
  subscription_ids?: string[]
}

export type RealtimeOutgoingMessage =
  | RdsSubscribeMessage
  | RdsUnsubscribeMessage

export type WsConnectionStatus = 'idle' | 'connecting' | 'open' | 'reconnecting' | 'closed'

export const subscriptionIdsOf = (message: object): string[] => {
  const { subscription_id: id, subscription_ids: ids } = message as { subscription_id?: unknown; subscription_ids?: unknown }
  if (Array.isArray(ids)) return ids.filter((value): value is string => typeof value === 'string')
  return typeof id === 'string' ? [id] : []
}

export const matchesSubscription = (message: object, subscriptionId: string): boolean =>
  subscriptionIdsOf(message).includes(subscriptionId)

export const enteredSubscription = (message: object, subscriptionId: string): boolean => {
  const ids = (message as { entered_subscription_ids?: unknown }).entered_subscription_ids
  return Array.isArray(ids) && ids.includes(subscriptionId)
}
