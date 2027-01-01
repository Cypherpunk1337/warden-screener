package events

import (
	"encoding/json"
	"log/slog"

	"github.com/nats-io/nats.go"
)

const (
	SubjectSettingsUpdated = "settings.updated"

	KindDoc      = "doc"
	KindDrawings = "drawings"
)

type SettingsUpdated struct {
	UserID   string   `json:"user_id"`
	Kind     string   `json:"kind"`
	Schema   int      `json:"schema,omitempty"`
	Rev      int64    `json:"rev,omitempty"`
	Origin   string   `json:"origin,omitempty"`
	Sections []string `json:"sections,omitempty"`
	Markets  []string `json:"markets,omitempty"`
}

type Publisher struct {
	nc *nats.Conn
}

func NewPublisher(nc *nats.Conn) *Publisher {
	return &Publisher{nc: nc}
}

func (p *Publisher) SettingsUpdated(evt SettingsUpdated) {
	data, err := json.Marshal(evt)
	if err != nil {
		slog.Error("marshal settings event failed", "error", err)
		return
	}
	if err := p.nc.Publish(SubjectSettingsUpdated, data); err != nil {
		slog.Error("publish settings event failed", "user_id", evt.UserID, "error", err)
	}
}
