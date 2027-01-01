package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/symbols/internal/database"
)

type SymbolResponse struct {
	Symbol           string `json:"symbol"`
	Status           string `json:"status"`
	BaseAsset        string `json:"base_asset"`
	TickSize         string `json:"tick_size"`
	QuantoMultiplier string `json:"quanto_multiplier,omitempty"`
	Multiplier       string `json:"multiplier,omitempty"`
}

type SymbolProvider interface {
	GetActive(ctx context.Context) ([]SymbolResponse, error)
}

type Handler struct {
	providers map[string]SymbolProvider
	pool      *pgxpool.Pool
}

func NewHandler(providers map[string]SymbolProvider, pool *pgxpool.Pool) *Handler {
	return &Handler{providers: providers, pool: pool}
}

type baseAssetExchangeResponse struct {
	Exchange   string `json:"exchange"`
	MarketType string `json:"market_type"`
}

type baseAssetResponse struct {
	BaseAsset string                      `json:"base_asset"`
	Exchanges []baseAssetExchangeResponse `json:"exchanges"`
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/symbols", h.getAllActiveSymbols)
	mux.HandleFunc("GET /api/v1/symbols/{exchange}/{market_type}", h.getActiveSymbols)
	mux.HandleFunc("GET /api/v1/base-assets", h.getBaseAssets)
}

func parseMarketsParam(raw string) map[string]struct{} {
	if raw == "" {
		return nil
	}
	out := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out[trimmed] = struct{}{}
		}
	}
	return out
}

func (h *Handler) getAllActiveSymbols(w http.ResponseWriter, r *http.Request) {
	requested := parseMarketsParam(r.URL.Query().Get("markets"))
	result := make(map[string][]SymbolResponse, len(h.providers))
	for key, provider := range h.providers {
		if len(requested) > 0 {
			if _, ok := requested[key]; !ok {
				continue
			}
		}
		symbols, err := provider.GetActive(r.Context())
		if err != nil {
			slog.Error("failed to get active symbols", "market", key, "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		result[key] = symbols
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		slog.Error("encode response failed", "error", err)
	}
}

func (h *Handler) getActiveSymbols(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")

	key := exchange + ":" + marketType
	provider, ok := h.providers[key]
	if !ok {
		http.NotFound(w, r)
		return
	}

	symbols, err := provider.GetActive(r.Context())
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	hasFutures := r.URL.Query().Get("has_futures") == "true"
	if hasFutures {
		futuresAssets, err := database.GetFuturesBaseAssets(r.Context(), h.pool)
		if err != nil {
			slog.Error("failed to get futures base assets", "error", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		filtered := make([]SymbolResponse, 0, len(symbols))
		for _, s := range symbols {
			if futuresAssets[s.BaseAsset] {
				filtered = append(filtered, s)
			}
		}
		symbols = filtered
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(symbols); err != nil {
		slog.Error("encode response failed", "error", err)
	}
}

func (h *Handler) getBaseAssets(w http.ResponseWriter, r *http.Request) {
	items, err := database.GetBaseAssetsWithExchanges(r.Context(), h.pool)
	if err != nil {
		slog.Error("failed to get base assets", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	hasFutures := r.URL.Query().Get("has_futures") == "true"
	if hasFutures {
		filtered := make([]database.BaseAssetInfo, 0, len(items))
		for _, item := range items {
			has := false
			for _, em := range item.Exchanges {
				if em.MarketType == "futures" || em.MarketType == "linear" {
					has = true
					break
				}
			}
			if has {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}

	result := make([]baseAssetResponse, len(items))
	for i, item := range items {
		exchanges := make([]baseAssetExchangeResponse, len(item.Exchanges))
		for j, em := range item.Exchanges {
			exchanges[j] = baseAssetExchangeResponse{
				Exchange:   em.Exchange,
				MarketType: em.MarketType,
			}
		}
		result[i] = baseAssetResponse{
			BaseAsset: item.BaseAsset,
			Exchanges: exchanges,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		slog.Error("encode base assets response failed", "error", err)
	}
}
