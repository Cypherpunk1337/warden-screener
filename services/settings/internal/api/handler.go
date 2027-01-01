package api

import (
	"context"
	"net/http"
	"time"

	"warden/services/settings/internal/database"
	"warden/services/settings/internal/events"
)

type Options struct {
	DrawingMaxBytes    int
	DrawingsMaxPerUser int
	InternalPageLimit  int
	WriteRatePerMinute int
	WriteBurst         int
	RateLimiterTTL     time.Duration
}

type Handler struct {
	settings     *database.SettingsRepo
	drawings     *database.DrawingsRepo
	events       *events.Publisher
	writeLimiter *rateLimiter
	opts         Options
}

func NewHandler(settings *database.SettingsRepo, drawings *database.DrawingsRepo, publisher *events.Publisher, opts Options) *Handler {
	return &Handler{
		settings:     settings,
		drawings:     drawings,
		events:       publisher,
		writeLimiter: newRateLimiter(opts.WriteRatePerMinute, opts.WriteBurst, opts.RateLimiterTTL),
		opts:         opts,
	}
}

func (h *Handler) Run(ctx context.Context) {
	h.writeLimiter.Run(ctx)
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/settings", h.getSettings)
	mux.HandleFunc("PATCH /api/v1/settings", h.rateLimitByUser(h.patchSettings))
	mux.HandleFunc("PUT /api/v1/settings", h.rateLimitByUser(h.putSettings))
	mux.HandleFunc("GET /api/v1/settings/drawings", h.listDrawings)
	mux.HandleFunc("PATCH /api/v1/settings/drawings", h.rateLimitByUser(h.patchDrawings))

	mux.HandleFunc("GET /internal/v1/settings/sections", h.listSections)
	mux.HandleFunc("POST /internal/v1/settings/restore", h.restoreAll)
	mux.HandleFunc("GET /internal/v1/users/{id}/settings", h.userSettings)
	mux.HandleFunc("GET /internal/v1/users/{id}/settings/history", h.userHistory)
	mux.HandleFunc("POST /internal/v1/users/{id}/settings/restore", h.restoreUser)
}
