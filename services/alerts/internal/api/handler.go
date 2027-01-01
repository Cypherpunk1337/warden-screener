package api

import (
	"net/http"

	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/custom"
	"warden/services/alerts/internal/database"
)

type Handler struct {
	alerts       *database.AlertsRepo
	trendAlerts  *database.TrendAlertsRepo
	customAlerts *database.CustomAlertsRepo
	nc           *nats.Conn

	listLimitMax       int
	telegramConfigured bool

	customLimits           *custom.Limits
	customAlertNameMaxLen  int
	customAlertSymbolsMax  int
	customAlertCooldownMin int
	customAlertMaxPerHour  int
}

type Config struct {
	ListLimitMax       int
	TelegramConfigured bool

	CustomLimits           *custom.Limits
	CustomAlertNameMaxLen  int
	CustomAlertSymbolsMax  int
	CustomAlertCooldownMin int
	CustomAlertMaxPerHour  int
}

func NewHandler(
	alerts *database.AlertsRepo,
	trendAlerts *database.TrendAlertsRepo,
	customAlerts *database.CustomAlertsRepo,
	nc *nats.Conn,
	cfg Config,
) *Handler {
	return &Handler{
		alerts:                 alerts,
		trendAlerts:            trendAlerts,
		customAlerts:           customAlerts,
		nc:                     nc,
		listLimitMax:           cfg.ListLimitMax,
		telegramConfigured:     cfg.TelegramConfigured,
		customLimits:           cfg.CustomLimits,
		customAlertNameMaxLen:  cfg.CustomAlertNameMaxLen,
		customAlertSymbolsMax:  cfg.CustomAlertSymbolsMax,
		customAlertCooldownMin: cfg.CustomAlertCooldownMin,
		customAlertMaxPerHour:  cfg.CustomAlertMaxPerHour,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/alerts", h.createAlert)
	mux.HandleFunc("GET /api/v1/alerts", h.listAlerts)
	mux.HandleFunc("DELETE /api/v1/alerts", h.clearAlerts)
	mux.HandleFunc("PATCH /api/v1/alerts/{id}", h.updateAlert)
	mux.HandleFunc("DELETE /api/v1/alerts/{id}", h.deleteAlert)

	mux.HandleFunc("POST /api/v1/trend-alerts", h.createTrendAlert)
	mux.HandleFunc("GET /api/v1/trend-alerts", h.listTrendAlerts)
	mux.HandleFunc("PATCH /api/v1/trend-alerts/{id}", h.updateTrendAlert)
	mux.HandleFunc("DELETE /api/v1/trend-alerts", h.clearTrendAlerts)
	mux.HandleFunc("DELETE /api/v1/trend-alerts/{id}", h.deleteTrendAlert)

	mux.HandleFunc("GET /api/v1/custom-alerts/catalog", h.getCustomAlertCatalog)
	mux.HandleFunc("GET /api/v1/custom-alerts", h.listCustomAlerts)
	mux.HandleFunc("POST /api/v1/custom-alerts", h.createCustomAlert)
	mux.HandleFunc("PATCH /api/v1/custom-alerts/{id}", h.updateCustomAlert)
	mux.HandleFunc("DELETE /api/v1/custom-alerts/{id}", h.deleteCustomAlert)

	mux.HandleFunc("GET /api/v1/alerts/telegram", h.telegramStatus)
}

type telegramStatusResponse struct {
	Configured bool `json:"configured"`
}

func (h *Handler) telegramStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, telegramStatusResponse{Configured: h.telegramConfigured})
}
