export type Exchange = 'binance_futures' | 'bybit_futures' | 'okx_swap' | 'binance_spot' | 'bybit_spot' | 'okx_spot' | 'gate_futures' | 'gate_spot' | 'aster_futures' | 'aster_spot' | 'bitget_futures' | 'bitget_spot' | 'kucoin_futures' | 'kucoin_spot' | 'hyperliquid_futures'

export type Direction = 'long' | 'short' | 'flat'

export interface BigTradeResponse {
  base_asset: string
  symbol: string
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

export interface AlgoSeriesPrint {
  notional: number
  qty: number
  price: number
  move_pct: number
  timestamp: string
}

export interface AlgoSeriesResponse {
  id: string
  pattern: string
  base_asset: string
  symbol: string
  exchange: string
  market_type: string
  side: 'buy' | 'sell'
  interval_sec: number
  avg_notional: number
  total_notional: number
  prints_count: number
  prints?: AlgoSeriesPrint[]
  first_price: number
  last_price: number
  move_pct: number
  started_at: number
  detected_at?: number
  last_print_at: number
  active: boolean
}

export interface AlgoSeriesQuery {
  exchanges?: string
  market_types?: string
  base_assets?: string
  status?: 'active'
  since?: number
  limit?: number
}

export interface BigTradesQuery {
  exchange?: string
  market_type?: string
  symbol?: string
  min_notional?: number
  min_move_pct?: number
  since?: number
  limit?: number
}

export interface ImpulseResponse {
  id: number
  base_asset: string
  symbol: string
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

export interface KlineImpulseResponse {
  id: number
  base_asset: string
  symbol: string
  exchange: string
  market_type: string
  interval: string
  direction: Direction
  percent: number
  timestamp: number
}

export interface ChartCandle {
  time: number
  open: number
  high: number
  low: number
  close: number
  volume: number
}

export type LevelSide = 'support' | 'resistance'

export interface LevelTouch {
  candle_open_time: string
  event_type: string
  deviation_percent: number
}

export interface ChartLevel {
  id: number
  exchange: string
  market_type: string
  symbol: string
  timeframe: string
  tolerance_pct: number
  side: LevelSide
  breakout: boolean
  price: number
  level_timestamp: string
  breakout_timestamp: string | null
  touch_count: number
  touches: LevelTouch[]
}

export interface LevelSummaryItem {
  symbol: string
  side: LevelSide
  price: number
  touch_count: number
  distance_percent: number
}

export interface ChartTrendPoint {
  time: string
  price: number
}

export interface ChartTrendLine {
  id: number
  exchange: string
  market_type: string
  symbol: string
  timeframe: string
  tolerance_pct: number
  side: LevelSide
  slope: number
  start: ChartTrendPoint
  end: ChartTrendPoint
  touch_count: number
  touches: ChartTrendPoint[]
}

export type DensityMarketType = 'spot' | 'futures'

export type DensitySide = 'bid' | 'ask'

export type DensityEventType = 'appeared' | 'updated' | 'disappeared' | 'approach' | 'erosion'

export type DensitySizeClass = 'small' | 'medium' | 'large'

export type DensityMode = 'legacy' | 'v2'

export type DensityTierKey = 'base_tier' | 'tier_1' | 'tier_2'

export interface BaseAssetExchange {
  exchange: string
  market_type: string
}

export interface BaseAssetInfo {
  base_asset: string
  exchanges: BaseAssetExchange[]
}

export interface DensityBaseSizeEntry {
  base_asset: string
  base_size: number
}

export interface DensityBaseSizesResponse {
  default: number
  overrides: DensityBaseSizeEntry[]
  ignored_base_assets: string[]
}

export interface DensityClusterLevel {
  price: number
  volume_usdt: number
}

export interface DensityEventItem {
  exchange: string
  market_type: DensityMarketType
  symbol: string
  base_asset: string
  side: DensitySide
  price: number
  volume_usdt: number
  base_size: number
  size_class?: DensitySizeClass
  avg_level_usdt?: number
  ratio?: number
  crossed_1x_at: number
  crossed_2x_at?: number
  crossed_3x_at?: number
  crossed_4x_at?: number
  crossed_5x_at?: number
  crossed_6x_at?: number
  crossed_7x_at?: number
  crossed_8x_at?: number
  crossed_9x_at?: number
  crossed_10x_at?: number
  event_type?: DensityEventType
  mid_price: number
  distance_percent: number
  kind?: 'cluster'
  cluster_id?: string
  price_from?: number
  price_to?: number
  levels?: DensityClusterLevel[]
}

export interface DensityFilter {
  exchange: string
  market_type: string
}

export interface SymbolServiceItem {
  symbol: string
  status: string
  base_asset: string
  tick_size: string
}

export interface MetricsServiceItem {
  symbol: string
  exchange: string
  market_type: string
  volume24h_usdt: number
  change24h_pct: number
  natr: number | null
  natr_1m_30: number | null
  natr_5m_14: number | null
  correlation: number | null
  range_5m: number | null
  trade_count_24h: number | null
}

export interface FundingSnapshotItem {
  symbol: string
  base_asset: string
  exchange: string
  market_type: string
  rate: number
  next_funding_time: number
  updated_at: number
}

export type AlertStatus = 'active' | 'triggered'

export interface Alert {
  id: string
  exchange: string
  market: string
  symbol: string
  price: number
  status: AlertStatus
  triggered_at: string | null
  triggered_price: number | null
  created_at: string
}

export interface CreateAlertPayload {
  exchange: string
  market: string
  symbol: string
  price: number
}

export interface UpdateAlertPayload {
  price: number
}

export interface AlertsListQuery {
  limit: number
  status?: AlertStatus
  cursor?: string
}

export interface AlertsListResponse {
  items: Alert[]
  next_cursor: string | null
}

export interface ClearAlertsResponse {
  deleted: number
}

export type CustomAlertLogic = 'all' | 'any'

export type CustomAlertOp = 'gt' | 'lt' | 'ratio_gt' | 'rise_gt' | 'fall_gt' | 'move_gt'

export type CustomAlertDirection = 'any' | 'up' | 'down'

export interface CustomAlertCondition {
  metric: string
  window: string
  op: CustomAlertOp
  value: number
  direction?: CustomAlertDirection
}

export interface CustomAlert {
  id: string
  name: string
  markets: string[]
  base_assets: string[]
  excluded_base_assets: string[]
  logic: CustomAlertLogic
  conditions: CustomAlertCondition[]
  min_volume24h_usd: number
  cooldown_sec: number
  telegram_enabled: boolean
  tg_chart_enabled: boolean
  tg_chart_interval: TgChartInterval
  sound_id: string
  repeat_while_active: boolean
  open_tigertrade: boolean
  open_vataga: boolean
  tigertrade_link_group: string
  enabled: boolean
  created_at: string
}

export interface CustomAlertPayload {
  name: string
  markets: string[]
  base_assets: string[]
  excluded_base_assets: string[]
  logic: CustomAlertLogic
  conditions: CustomAlertCondition[]
  min_volume24h_usd: number
  cooldown_sec: number
  telegram_enabled: boolean
  tg_chart_enabled: boolean
  tg_chart_interval: TgChartInterval
  sound_id: string
  repeat_while_active: boolean
  open_tigertrade: boolean
  open_vataga: boolean
  tigertrade_link_group: string
  enabled: boolean
}

export interface CustomAlertsListResponse {
  items: CustomAlert[]
  count: number
}

export interface CustomAlertMetricSpec {
  metric: string
  label: string
  short_label: string
  description: string
  unit: 'usd' | 'percent' | 'count' | 'ratio'
  value_suffix: string
  min_value?: number
  max_value?: number
  ops: CustomAlertOp[]
  op_labels?: Record<string, string>
  op_descriptions?: Record<string, string>
}

export interface CustomAlertWindowSpec {
  window: string
  label: string
  seconds: number
  supports_ratio: boolean
}

export interface CustomAlertMarketSpec {
  market: string
  label: string
}

export interface CustomAlertPreset {
  key: string
  name: string
  description: string
  logic: CustomAlertLogic
  conditions: CustomAlertCondition[]
  min_volume24h_usd: number
  cooldown_sec: number
}

export interface CustomAlertDirectionSpec {
  key: CustomAlertDirection
  label: string
}

export interface CustomAlertCatalog {
  metrics: CustomAlertMetricSpec[]
  windows: CustomAlertWindowSpec[]
  markets: CustomAlertMarketSpec[]
  ops: Record<string, string>
  op_descriptions: Record<string, string>
  directions: CustomAlertDirectionSpec[]
  symbol_level_metrics: string[]
  direction_metrics: string[]
  presets: CustomAlertPreset[]
  conditions_limit: number
  cooldown_min_sec: number
  max_per_hour: number
  incomplete_windows: Record<string, string[]>
  base_assets_max: number
  name_max_len: number
}



export interface ImpulseGroupPreferences {
  tg_enabled: boolean
  binance_futures: boolean
  bybit_linear: boolean
  okx_swap: boolean
  binance_spot: boolean
  bybit_spot: boolean
  okx_spot: boolean
  gate_futures: boolean
  gate_spot: boolean
  aster_futures: boolean
  aster_spot: boolean
  bitget_futures: boolean
  bitget_spot: boolean
  kucoin_futures: boolean
  kucoin_spot: boolean
  hyperliquid_futures: boolean
}

export type TgChartInterval = '1m' | '5m' | '15m' | '1h' | '4h'

export type TgChartSection = 'price' | 'trend' | 'aggtrade' | 'kline_1m' | 'kline_5m' | 'uptick' | 'density'

export interface TgChartPreference {
  enabled: boolean
  interval: TgChartInterval
}

export interface AlertPreferences {
  tg_enabled: boolean
  trend_tg_enabled: boolean
  twap_enabled: boolean
  twap_min_ntl_usd: number
  twap_tg_enabled: boolean
  uptick_tg_enabled: boolean
  uptick_ignored_assets: string[]
  uptick_venues: string[]
  aggtrade: ImpulseGroupPreferences
  aggtrade_min_volume_usd: number
  aggtrade_min_buy_volume_usd: number
  aggtrade_min_sell_volume_usd: number
  aggtrade_min_trades: number
  aggtrade_min_percent: number
  aggtrade_assets: string[]
  aggtrade_ignored_assets: string[]
  kline_1m: ImpulseGroupPreferences
  kline_5m: ImpulseGroupPreferences
  kline_ignored_assets: string[]
  tg_charts: Record<TgChartSection, TgChartPreference>
}

export interface LegacyDensityOverride {
  base_asset: string
  visible: boolean
  min_size_spot: number
  min_size_futures: number
  exchanges: string[]
  tier_1_multiplier?: number | null
  tier_2_multiplier?: number | null
}

export interface LegacyDensityPreferences {
  tg_enabled: boolean
  base_tier_tg_enabled: boolean
  tier_1_tg_enabled: boolean
  tier_2_tg_enabled: boolean
  approach_tg_enabled: boolean
  erosion_tg_enabled: boolean
  base_tier_visible: boolean
  tier_1_visible: boolean
  tier_2_visible: boolean
  tier_1_multiplier: number
  tier_2_multiplier: number
  selected_exchanges: string[]
  min_sizes: Record<string, number>
  overrides: LegacyDensityOverride[]
  distance_limit_percent: number
  min_lifetime_seconds: number
  colors: Record<string, string>
  densities_per_side: number
}

export interface V2DensityPreferences {
  tg_enabled: boolean
  small_tg_enabled: boolean
  medium_tg_enabled: boolean
  large_tg_enabled: boolean
  approach_tg_enabled: boolean
  erosion_tg_enabled: boolean
  small_visible: boolean
  medium_visible: boolean
  large_visible: boolean
  selected_exchanges: string[]
  hidden_assets: string[]
  min_size: number
  distance_limit_percent: number
  min_lifetime_seconds: number
  colors: Record<string, string>
  densities_per_side: number
}

export interface DensitySubscriptionOverride {
  base_asset: string
  visible: boolean
  min_size_spot?: number
  min_size_futures?: number
  exchanges?: string[]
  tier_1_multiplier?: number
  tier_2_multiplier?: number
}

export interface DensitySubscriptionFilter {
  exchanges: string[]
  min_sizes?: Record<string, number>
  default_min_size?: number
  tier_1_multiplier?: number
  tier_2_multiplier?: number
  base_tier_visible?: boolean
  tier_1_visible?: boolean
  tier_2_visible?: boolean
  overrides?: DensitySubscriptionOverride[]
  classes?: string[]
  hidden_assets?: string[]
}

export interface DensityModeResponse {
  mode: DensityMode
}

export type TrendAlertDirection = 'cross_up' | 'cross_down'

export interface TrendAlert {
  id: string
  exchange: string
  market: string
  symbol: string
  t1: number
  p1: number
  t2: number
  p2: number
  direction: TrendAlertDirection
  status: AlertStatus
  triggered_at: string | null
  triggered_price: number | null
  triggered_line_value: number | null
  created_at: string
}

export interface CreateTrendAlertPayload {
  exchange: string
  market: string
  symbol: string
  t1: number
  p1: number
  t2: number
  p2: number
  direction: TrendAlertDirection
}

export interface UpdateTrendAlertPayload {
  t1: number
  p1: number
  t2: number
  p2: number
  direction: TrendAlertDirection
}

export interface TrendAlertsListQuery {
  limit: number
  status?: AlertStatus
  cursor?: string
}

export interface TrendAlertsListResponse {
  items: TrendAlert[]
  next_cursor: string | null
  active_count: number
}

export interface TelegramStatusResponse {
  configured: boolean
}

export type TwapStatus = 'activated' | 'finished' | 'terminated' | 'error'
export type TwapSide = 'buy' | 'sell'

export interface TwapItem {
  twap_id: number
  hash: string
  user: string
  coin: string
  market_type: string
  side: TwapSide
  sz: number
  minutes: number
  randomize: boolean
  reduce_only: boolean
  started_at: number
  executed_sz: number
  executed_ntl: number
  total_ntl_at_detect: number
  status: TwapStatus
  description?: string
  published_milestones: number[]
  detected_at: number
  last_seen_at: number
  finalized_at?: number
}

export interface TwapSliceItem {
  twap_id: number
  time: number
  px: number
  sz: number
  side: string
  dir: string
  oid: number
  tid: number
  hash?: string
}

export interface UserPosition {
  user: string
  coin: string
  has_open: boolean
  size: number
  entry_px?: number
  unrealized_pnl?: number
  position_value?: number
  updated_at: number
}

export interface TwapsQuery {
  coin?: string
  user?: string
  status?: string
  since?: number
  limit?: number
}

export interface SettingsDocumentResponse {
  schema: number
  rev: number
  data: Record<string, unknown>
  updated_at: string | null
}

export interface SettingsWriteResponse {
  schema: number
  rev: number
  updated_at: string | null
}

export interface SettingsDrawingItem {
  id: string
  market: string
  data: unknown
  updated_at: string
}

export interface SettingsDrawingsResponse {
  items: SettingsDrawingItem[]
}

export interface SettingsDrawingsPatchResponse {
  markets: string[]
}
