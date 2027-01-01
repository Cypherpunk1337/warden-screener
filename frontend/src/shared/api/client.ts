import { runtimeConfig } from '@/shared/config/runtime'
import { ApiHttpClient } from './http-client'
import type {
  AlgoSeriesQuery,
  AlgoSeriesResponse,
  KlineImpulseResponse,
  BigTradeResponse,
  BigTradesQuery,
  Alert,
  AlertsListQuery,
  AlertsListResponse,
  ChartLevel,
  ChartTrendLine,
  ClearAlertsResponse,
  CreateAlertPayload,
  CreateTrendAlertPayload,
  CustomAlert,
  CustomAlertCatalog,
  CustomAlertPayload,
  CustomAlertsListResponse,
  DensityEventItem,
  DensityFilter,
  BaseAssetInfo,
  DensityBaseSizesResponse,
  DensityMode,
  FundingSnapshotItem,
  ImpulseResponse,
  LevelSummaryItem,
  MetricsServiceItem,
  SettingsDocumentResponse,
  SettingsDrawingsPatchResponse,
  SettingsDrawingsResponse,
  SettingsWriteResponse,
  SymbolServiceItem,
  TelegramStatusResponse,
  TrendAlert,
  TrendAlertsListQuery,
  TrendAlertsListResponse,
  UpdateAlertPayload,
  UpdateTrendAlertPayload,
  TwapItem,
  TwapSliceItem,
  TwapsQuery,
  UserPosition,
} from './types'

const apiHttpClient = new ApiHttpClient({
  baseUrl: runtimeConfig.apiBaseUrl,
})

interface ImpulsesQuery {
  exchange?: string
  symbol?: string
  direction?: string
  net_volume?: number
  since?: number
}

interface LevelsQuery {
  symbol: string
  limit?: number
  timeframe?: string
}

interface DensityQuery {
  filters?: DensityFilter[]
  maxDistancePercent?: number
}

export const apiClient = {
  getImpulses(query: ImpulsesQuery): Promise<ImpulseResponse[]> {
    return apiHttpClient.request<ImpulseResponse[]>('/v1/impulses', {
      query: {
        exchange: query.exchange,
        symbol: query.symbol,
        direction: query.direction,
        net_volume: query.net_volume,
        since: query.since,
      },
    })
  },

  getKlineImpulses(query: { since?: number; interval?: string }): Promise<KlineImpulseResponse[]> {
    return apiHttpClient.request<KlineImpulseResponse[]>('/v1/impulses/kline', {
      query: {
        since: query.since,
        interval: query.interval,
      },
    })
  },

  getBigTrades(query: BigTradesQuery): Promise<BigTradeResponse[]> {
    return apiHttpClient.request<BigTradeResponse[]>('/v1/bigtrades', {
      query: {
        exchange: query.exchange,
        market_type: query.market_type,
        symbol: query.symbol,
        min_notional: query.min_notional,
        min_move_pct: query.min_move_pct,
        since: query.since,
        limit: query.limit,
      },
    })
  },

  getBigTradeIgnoredAssets(): Promise<string[]> {
    return apiHttpClient.request<string[]>('/v1/bigtrades/ignored')
  },

  getAlgoSeries(query: AlgoSeriesQuery): Promise<AlgoSeriesResponse[]> {
    return apiHttpClient.request<AlgoSeriesResponse[]>('/v1/algo/series', {
      query: {
        exchanges: query.exchanges,
        market_types: query.market_types,
        base_assets: query.base_assets,
        status: query.status,
        since: query.since,
        limit: query.limit,
      },
    })
  },

  getTwaps(query: TwapsQuery): Promise<TwapItem[]> {
    return apiHttpClient.request<TwapItem[]>('/v1/twaps', {
      query: {
        coin: query.coin,
        user: query.user,
        status: query.status,
        since: query.since,
        limit: query.limit,
      },
    })
  },

  getTwapSlices(twapID: number): Promise<TwapSliceItem[]> {
    return apiHttpClient.request<TwapSliceItem[]>(`/v1/twaps/${twapID}/slices`)
  },

  getUserPosition(user: string, coin: string): Promise<UserPosition> {
    return apiHttpClient.request<UserPosition>(
      `/v1/twaps/users/${encodeURIComponent(user)}/positions/${encodeURIComponent(coin)}`,
    )
  },

  getLevels(exchange: string, marketType: string, query: LevelsQuery): Promise<ChartLevel[]> {
    return apiHttpClient.request<ChartLevel[]>(
      `/v1/levels/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}`,
      {
        query: {
          symbol: query.symbol,
          limit: query.limit,
          timeframe: query.timeframe,
        },
      },
    )
  },

  getLevelsSummary(
    exchange: string,
    marketType: string,
    query: { minTouches: number },
  ): Promise<LevelSummaryItem[]> {
    return apiHttpClient.request<LevelSummaryItem[]>(
      `/v1/levels/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}/summary`,
      {
        query: { min_touches: query.minTouches },
      },
    )
  },

  getTrendLines(
    exchange: string,
    marketType: string,
    query: { symbol: string; timeframe?: string },
  ): Promise<ChartTrendLine[]> {
    return apiHttpClient.request<ChartTrendLine[]>(
      `/v1/trend-lines/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}`,
      {
        query: {
          symbol: query.symbol,
          timeframe: query.timeframe,
        },
      },
    )
  },

  getAllSymbolsLists(markets: string[]): Promise<Record<string, SymbolServiceItem[]>> {
    return apiHttpClient.request<Record<string, SymbolServiceItem[]>>('/v1/symbols', {
      query: { markets: markets.join(',') },
    })
  },

  getSymbolsList(exchange: string, marketType: string): Promise<SymbolServiceItem[]> {
    return apiHttpClient.request<SymbolServiceItem[]>(
      `/v1/symbols/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}`,
    )
  },

  getMetrics(exchange: string, marketType: string, symbols?: string[]): Promise<MetricsServiceItem[]> {
    return apiHttpClient.request<MetricsServiceItem[]>(
      `/v1/metrics/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}`,
      symbols && symbols.length > 0 ? { query: { symbols: symbols.join(',') } } : undefined,
    )
  },

  getFundingSnapshot(exchange: string, marketType: string): Promise<FundingSnapshotItem[]> {
    return apiHttpClient.request<FundingSnapshotItem[]>(
      `/v1/funding/${encodeURIComponent(exchange)}/${encodeURIComponent(marketType)}/snapshot`,
    )
  },

  getBaseAssets(hasFutures?: boolean): Promise<BaseAssetInfo[]> {
    return apiHttpClient.request<BaseAssetInfo[]>('/v1/base-assets', {
      query: {
        has_futures: hasFutures ? 'true' : undefined,
      },
    })
  },

  getDensityBaseSizes(): Promise<DensityBaseSizesResponse> {
    return apiHttpClient.request<DensityBaseSizesResponse>('/v1/densities/legacy/base-sizes')
  },

  getActiveDensities(mode: DensityMode, query: DensityQuery = {}): Promise<DensityEventItem[]> {
    return apiHttpClient.request<DensityEventItem[]>(`/v1/densities/${mode}`, {
      method: 'POST',
      body: { filters: query.filters ?? [], max_distance_percent: query.maxDistancePercent ?? 0 },
      dedupe: true,
    })
  },

  createAlert(payload: CreateAlertPayload): Promise<Alert> {
    return apiHttpClient.request<Alert>('/v1/alerts', {
      method: 'POST',
      body: payload,
    })
  },

  listAlerts(query: AlertsListQuery): Promise<AlertsListResponse> {
    return apiHttpClient.request<AlertsListResponse>('/v1/alerts', {
      query: {
        limit: query.limit,
        status: query.status,
        cursor: query.cursor,
      },
    })
  },

  updateAlert(id: string, payload: UpdateAlertPayload): Promise<Alert> {
    return apiHttpClient.request<Alert>(`/v1/alerts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: payload,
    })
  },

  deleteAlert(id: string): Promise<void> {
    return apiHttpClient.request<void>(`/v1/alerts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  },

  clearAlerts(): Promise<ClearAlertsResponse> {
    return apiHttpClient.request<ClearAlertsResponse>('/v1/alerts', {
      method: 'DELETE',
    })
  },

  getTelegramStatus(): Promise<TelegramStatusResponse> {
    return apiHttpClient.request<TelegramStatusResponse>('/v1/alerts/telegram')
  },

  getSettings(schema: number): Promise<SettingsDocumentResponse> {
    return apiHttpClient.request<SettingsDocumentResponse>('/v1/settings', { query: { schema } })
  },

  patchSettings(schema: number, patch: Record<string, unknown>, clientId: string, keepalive = false): Promise<SettingsWriteResponse> {
    return apiHttpClient.request<SettingsWriteResponse>('/v1/settings', {
      method: 'PATCH',
      body: { schema, patch },
      headers: { 'X-Client-Id': clientId },
      keepalive,
    })
  },

  putSettings(schema: number, baseRev: number, data: Record<string, unknown>, clientId: string): Promise<SettingsWriteResponse> {
    return apiHttpClient.request<SettingsWriteResponse>('/v1/settings', {
      method: 'PUT',
      body: { schema, base_rev: baseRev, data },
      headers: { 'X-Client-Id': clientId },
    })
  },

  getSettingsDrawings(markets: string[] = []): Promise<SettingsDrawingsResponse> {
    return apiHttpClient.request<SettingsDrawingsResponse>('/v1/settings/drawings', {
      query: markets.length > 0 ? { market: markets } : undefined,
    })
  },

  patchSettingsDrawings(
    items: Record<string, { market: string; data: unknown } | null>,
    clientId: string,
    keepalive = false,
  ): Promise<SettingsDrawingsPatchResponse> {
    return apiHttpClient.request<SettingsDrawingsPatchResponse>('/v1/settings/drawings', {
      method: 'PATCH',
      body: { items },
      headers: { 'X-Client-Id': clientId },
      keepalive,
    })
  },









  createTrendAlert(payload: CreateTrendAlertPayload): Promise<TrendAlert> {
    return apiHttpClient.request<TrendAlert>('/v1/trend-alerts', {
      method: 'POST',
      body: payload,
    })
  },

  updateTrendAlert(id: string, payload: UpdateTrendAlertPayload): Promise<TrendAlert> {
    return apiHttpClient.request<TrendAlert>(`/v1/trend-alerts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: payload,
    })
  },

  deleteTrendAlert(id: string): Promise<void> {
    return apiHttpClient.request<void>(`/v1/trend-alerts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  },

  listTrendAlerts(query: TrendAlertsListQuery): Promise<TrendAlertsListResponse> {
    return apiHttpClient.request<TrendAlertsListResponse>('/v1/trend-alerts', {
      query: {
        limit: query.limit,
        status: query.status,
        cursor: query.cursor,
      },
    })
  },

  clearTrendAlerts(): Promise<ClearAlertsResponse> {
    return apiHttpClient.request<ClearAlertsResponse>('/v1/trend-alerts', {
      method: 'DELETE',
    })
  },

  getCustomAlertCatalog(): Promise<CustomAlertCatalog> {
    return apiHttpClient.request<CustomAlertCatalog>('/v1/custom-alerts/catalog')
  },

  listCustomAlerts(): Promise<CustomAlertsListResponse> {
    return apiHttpClient.request<CustomAlertsListResponse>('/v1/custom-alerts')
  },

  createCustomAlert(payload: CustomAlertPayload): Promise<CustomAlert> {
    return apiHttpClient.request<CustomAlert>('/v1/custom-alerts', {
      method: 'POST',
      body: payload,
    })
  },

  updateCustomAlert(id: string, payload: CustomAlertPayload): Promise<CustomAlert> {
    return apiHttpClient.request<CustomAlert>(`/v1/custom-alerts/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: payload,
    })
  },

  deleteCustomAlert(id: string): Promise<void> {
    return apiHttpClient.request<void>(`/v1/custom-alerts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    })
  },


}
